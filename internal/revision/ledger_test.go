//go:build linux || darwin

package revision

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLedgerInitialShortWrite(t *testing.T) {
	// Limit only a child process, after its source and review exist. The first
	// index cannot fit, just as on a filesystem with a few bytes remaining.
	if os.Getenv("DOCT_TEST_SHORT_INDEX") == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLedgerInitialShortWrite$")
		cmd.Env = append(os.Environ(), "DOCT_TEST_SHORT_INDEX=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	opts := actionFile(t, "original")
	var original unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	signal.Ignore(unix.SIGXFSZ)
	limit := original
	limit.Cur = 8
	if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	_, writeErr := Checkpoint(opts)
	if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &original); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(writeErr, unix.EFBIG) && !errors.Is(writeErr, io.ErrShortWrite) {
		t.Fatalf("expected short index write, got %v", writeErr)
	}
	actionHistory(t, opts)
	actionCheckpoint(t, opts)
	actionHistory(t, opts, "checkpoint")
}

func TestLedgerInitialInterruption(t *testing.T) {
	for _, window := range []string{"before index", "partial index", "published index"} {
		t.Run(window, func(t *testing.T) {
			opts := actionFile(t, "original")
			dir := actionHistory(t, opts).Directory
			d, err := accessLedger(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			switch window {
			case "partial index":
				_, err = d.write("index", []byte("partial"))
			case "published index":
				err = withLive(opts, func(l *live) error {
					store, err := openLedger(l.binding)
					if err != nil {
						return err
					}
					idx := store.index
					idx.Home = d.home
					data, err := idx.encode()
					if err != nil {
						return err
					}
					return d.publishInitial(dir, idx, data)
				})
			}
			// Simulate process exit without running staging cleanup.
			d.close()
			if err != nil {
				t.Fatal(err)
			}
			_, err = os.Lstat(dir)
			if window == "published index" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("incomplete history visible: %v", err)
			}
			actionHistory(t, opts)
			actionCheckpoint(t, opts)
			actionHistory(t, opts, "checkpoint")
		})
	}
}

func TestLedgerInitialCollision(t *testing.T) {
	opts := actionFile(t, "original")
	err := withLive(opts, func(l *live) error {
		store, err := openLedger(l.binding)
		if err != nil {
			return err
		}
		// Even an empty directory appearing after the initial read is
		// potentially damaged history, not ours to replace.
		if err := os.MkdirAll(store.directory, 0700); err != nil {
			return err
		}
		_, err = store.commit(nil, snapshot{Markdown: l.Source}, "", func(func() error) (bool, error) {
			t.Fatal("replaced another history")
			return false, nil
		})
		if !errors.Is(err, unix.EEXIST) {
			t.Fatalf("expected exclusive publication failure, got %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := History(opts); !errors.Is(err, errLedger) {
		t.Fatalf("missing index no longer rejected: %v", err)
	}
}

func TestLedgerIsolation(t *testing.T) {
	opts := actionFile(t, "private version")
	first := actionCheckpoint(t, opts)
	original := actionHistory(t, opts, "checkpoint").Directory
	actionReplace(t, opts.Path, []byte("current"))
	sidecar := opts.Path + ".doct.json"
	old, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	actionReplace(t, sidecar, []byte(`{"version":1,"document_id":"another","threads":[]}`))
	other := actionHistory(t, opts).Directory
	if err := os.Rename(original, other); err != nil {
		t.Fatal(err)
	}
	if shown, err := Show(opts, first.ID); err == nil || shown.Version.Markdown != "" {
		t.Fatalf("foreign history disclosed: %+v, %v", shown, err)
	}
	if _, err := Checkpoint(opts); err == nil {
		t.Fatal("appended to moved history")
	}
	if err := os.Rename(other, original); err != nil {
		t.Fatal(err)
	}
	actionCheckpoint(t, opts)
	actionReplace(t, sidecar, old)
	shown, err := Show(opts, first.ID)
	if err != nil || shown.Version.Markdown != "private version" {
		t.Fatalf("original binding: %+v, %v", shown, err)
	}
}

func TestLedgerRefusesDamage(t *testing.T) {
	for _, damage := range []string{"index", "missing index", "missing payload", "hard link", "symbolic link", "payload", "unexpected file", "public payload", "public directory", "writable parent"} {
		t.Run(damage, func(t *testing.T) {
			opts := actionFile(t, "original")
			e := actionCheckpoint(t, opts)
			dir := actionHistory(t, opts, "checkpoint").Directory
			index, path := filepath.Join(dir, "index"), filepath.Join(dir, e.ID)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			switch damage {
			case "index":
				raw, err := os.ReadFile(index)
				check(err)
				actionWrite(t, index, bytes.Replace(raw, []byte(e.Revision), []byte(sourceRevision([]byte("impostor"))), 1))
			case "missing index":
				check(os.Remove(index))
			case "missing payload":
				check(os.Remove(path))
			case "hard link":
				check(os.Link(path, opts.Path+".copy"))
			case "symbolic link":
				check(os.Remove(path))
				check(os.Symlink(opts.Path, path))
			case "payload":
				actionReplace(t, path, []byte("impostor"))
			case "unexpected file":
				actionWrite(t, path+".extra", []byte("unknown"))
			case "public payload":
				check(os.Chmod(path, 0644))
			case "public directory":
				check(os.Chmod(dir, 0755))
			case "writable parent":
				check(os.Chmod(filepath.Dir(filepath.Dir(dir)), 0777))
			}
			if h, err := History(opts); err == nil || len(h.Entries) != 0 {
				t.Fatal("listed damaged inventory")
			}
			if _, err := Checkpoint(opts); err == nil {
				t.Fatal("replaced damaged history")
			}
			current, err := Show(opts, "current")
			if err != nil || current.Version.Markdown != "original" {
				t.Fatalf("live source affected: %+v %v", current, err)
			}
		})
	}
}

func TestLedgerImageOnlyPreimage(t *testing.T) {
	const text = "![drawing](map.svg)"
	opts := actionFile(t, text)
	opts.Assets = []string{"map.svg"}
	path := filepath.Join(filepath.Dir(opts.Path), "map.svg")
	actionWrite(t, path, []byte(mediaDrawing))
	first := actionCheckpoint(t, opts)
	next := strings.Replace(mediaDrawing, `width="20"`, `width="25"`, 1)
	actionWrite(t, path, []byte(next))
	ed, err := OpenEditor(opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ed.Save([]byte("removed image")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	h := actionHistory(t, opts, "checkpoint", "before", "edit")
	before := h.Entries[1]
	if first.Revision != before.Revision || len(first.Images) != 1 || len(before.Images) != 1 ||
		first.Images[0] != mediaEvidence("map.svg", mediaDrawing) || before.Images[0] != mediaEvidence("map.svg", next) ||
		first.Images[0] == before.Images[0] || len(h.Entries[2].Images) != 0 {
		t.Fatalf("image evidence: %+v", h.Entries)
	}
	if _, err := Show(Options{Path: opts.Path}, before.ID); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerPublication(t *testing.T) {
	for _, mode := range []string{"rejected", "unknown", "renamed", "reused"} {
		t.Run(mode, func(t *testing.T) {
			opts := actionFile(t, "previous")
			if mode == "reused" {
				actionCheckpoint(t, opts)
			}
			stop := errors.New("interrupted")
			var candidate string
			err := withLive(opts, func(l *live) error {
				store, err := openLedger(l.binding)
				if err != nil {
					return err
				}
				before, after := snapshot{Markdown: l.Source}, snapshot{Markdown: []byte("proposed")}
				_, err = store.commit(&before, after, "", func(check func() error) (bool, error) {
					if err := check(); err != nil {
						return false, err
					}
					// A fresh opener must be able to recover the complete old
					// version even before any source replacement is attempted.
					pending, err := openLedger(l.binding)
					if err != nil || !pending.interrupted || len(pending.entries) != 1 {
						t.Fatalf("missing durable preimage: %v", err)
					}
					candidate = pending.index.Records[1].ID
					if mode == "renamed" {
						if _, err := l.replace(after.Markdown, check); err != nil {
							return false, err
						}
					}
					return mode != "rejected", stop
				})
				return err
			})
			if !errors.Is(err, stop) {
				t.Fatalf("publication result %v", err)
			}
			if mode == "rejected" {
				h := actionHistory(t, opts)
				if h.Interrupted {
					t.Fatal("ordinary conflict left pending publication")
				}
				actionCheckpoint(t, opts)
				return
			}
			kind := "before"
			if mode == "reused" {
				kind = "checkpoint"
			}
			h := actionHistory(t, opts, kind)
			if !h.Interrupted {
				t.Fatal("interruption not reported")
			}
			old, err := Show(opts, h.Entries[0].ID)
			if err != nil || old.Version.Markdown != "previous" {
				t.Fatalf("recovery: %+v %v", old, err)
			}
			current, err := Show(opts, "current")
			want := "previous"
			if mode == "renamed" {
				want = "proposed"
			}
			if err != nil || current.Version.Markdown != want {
				t.Fatalf("incorrect disk state: %+v, %v", current, err)
			}
			if _, err := Show(opts, candidate); err == nil {
				t.Fatal("uncommitted result selectable")
			}
			if _, err := Checkpoint(opts); !errors.Is(err, errInterrupted) {
				t.Fatalf("pending history not protected: %v", err)
			}
		})
	}
}

func TestLedgerAbandonedPreparation(t *testing.T) {
	opts := actionFile(t, "kept")
	first := actionCheckpoint(t, opts)
	h := actionHistory(t, opts, "checkpoint")
	actionWrite(t, filepath.Join(h.Directory, "preparing"), []byte("partial"))
	shown, err := Show(opts, first.ID)
	if err != nil || shown.Version.Markdown != "kept" {
		t.Fatalf("lost earlier entry: %+v %v", shown, err)
	}
	if _, err := Checkpoint(opts); err == nil {
		t.Fatal("overwrote incomplete staging")
	}
}

func TestLedgerCapacity(t *testing.T) {
	// Exercise the same preflight used by real saves without writing 256 MiB.
	for _, byBytes := range []bool{false, true} {
		t.Run(fmt.Sprintf("bytes=%t", byBytes), func(t *testing.T) {
			l := ledger{}
			count := 255
			if byBytes {
				count = 16
			}
			for i := range count {
				r := observation(fmt.Sprintf("%032x", i), "checkpoint", "", snapshot{})
				if byBytes {
					r.Size = 16 << 20
					if i == 0 {
						r.Size--
					}
				}
				l.entries = append(l.entries, r.Entry)
				l.index.Records = append(l.index.Records, r)
			}
			before, after := snapshot{Markdown: []byte("a")}, snapshot{Markdown: []byte("b")}
			if _, _, err := l.plan(nil, after, ""); err != nil {
				t.Fatalf("last checkpoint would fit: %v", err)
			}
			_, err := l.commit(&before, after, l.entries[0].ID, func(func() error) (bool, error) {
				t.Fatal("replaced source without room for both observations")
				return false, nil
			})
			if !errors.Is(err, errCapacity) {
				t.Fatalf("quota not enforced: %v", err)
			}
		})
	}
}
