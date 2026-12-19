//go:build darwin || linux

package revision

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"golang.org/x/sys/unix"
)

const (
	liveMarkdown = "\tCafé  \r\n\x00last"
	liveReview   = "{\n  \"version\":1, \"document_id\":\"original\", \"threads\":[]\n}\n"
)

func liveMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func livePair(t *testing.T) Options {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	liveMust(t, err)
	path := filepath.Join(dir, "plan.Markdown")
	liveMust(t, os.WriteFile(path, []byte(liveMarkdown), 0600))
	liveMust(t, os.WriteFile(path+".doct.json", []byte(liveReview), 0600))
	return Options{Path: path}
}

func liveExpect(t *testing.T, name, want string) {
	t.Helper()
	got, err := os.ReadFile(name)
	liveMust(t, err)
	if string(got) != want {
		t.Fatalf("%s contains %q, want %q", name, got, want)
	}
}

func TestLivePublication(t *testing.T) {
	for _, mode := range []os.FileMode{0600, 0640} {
		t.Run(mode.String(), func(t *testing.T) {
			opts := livePair(t)
			liveMust(t, os.Chmod(opts.Path, mode))
			const draft = "é  \r\n\t\x00末"
			var saved string
			liveMust(t, withLive(opts, func(l *live) error {
				if string(l.doc.Markdown) != liveMarkdown {
					t.Fatalf("opened %q", l.doc.Markdown)
				}
				old := l.Identity
				published, err := l.replace([]byte(draft), func() error {
					// An independent writer can't acquire the review lock
					// even during the final grant and history verification.
					dir, err := os.Open(filepath.Dir(opts.Path))
					liveMust(t, err)
					defer dir.Close()
					if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != unix.EWOULDBLOCK {
						t.Fatalf("competing directory lock: %v", err)
					}
					liveExpect(t, opts.Path, liveMarkdown)
					return nil
				})
				liveMust(t, err)
				if !published || l.Identity == old || string(l.doc.Markdown) != draft {
					t.Fatal("published bytes and identity not returned")
				}
				saved = l.Identity
				return nil
			}))
			liveExpect(t, opts.Path+".doct.json", liveReview)
			liveMust(t, withLive(opts, func(l *live) error {
				if saved != l.Identity || string(l.doc.Markdown) != draft || l.source.Info.Mode().Perm() != mode {
					t.Fatal("reopened a different file, content or mode")
				}
				return nil
			}))
		})
	}
}

func TestLiveConflictAfterStaging(t *testing.T) {
	for _, race := range []string{"same bytes", "same size and mtime", "mode", "review", "acceptance", "grant"} {
		t.Run(race, func(t *testing.T) {
			opts := livePair(t)
			path := opts.Path
			want, sidecar := liveMarkdown, liveReview
			checked := false
			err := withLive(opts, func(l *live) error {
				ok, err := l.replace([]byte("pending edit"), func() error {
					checked = true
					switch race {
					case "same bytes":
						liveMust(t, os.WriteFile(path+".new", []byte(want), 0600))
						liveMust(t, os.Rename(path+".new", path))
					case "same size and mtime":
						want = strings.Replace(want, "last", "next", 1)
						liveMust(t, os.WriteFile(path, []byte(want), 0600))
						stamp := l.source.Info.ModTime()
						liveMust(t, os.Chtimes(path, stamp, stamp))
					case "mode":
						liveMust(t, os.Chmod(path, 0400))
					case "review":
						sidecar = strings.Replace(liveReview, "original", "new-pair", 1)
						liveMust(t, os.WriteFile(path+".doct.json", []byte(sidecar), 0600))
					case "acceptance":
						liveMust(t, os.WriteFile(path+".doct.txn", []byte("keep recovery"), 0600))
					case "grant":
						return errors.New("image changed")
					}
					return nil
				})
				if ok || err == nil {
					t.Fatalf("stale publication: committed=%t, err=%v", ok, err)
				}
				return err
			})
			if !checked || err == nil {
				t.Fatalf("missed race: %v", err)
			}
			liveExpect(t, path, want)
			liveExpect(t, path+".doct.json", sidecar)
			if race == "acceptance" {
				liveExpect(t, path+".doct.txn", "keep recovery")
				liveMust(t, withLive(opts, func(l *live) error {
					if err := l.checkpoint(); err == nil || !strings.Contains(err.Error(), "retry accept") {
						t.Fatalf("checkpoint pending recovery: %v", err)
					}
					return nil
				}))
			}
		})
	}
}

func TestLiveReadOnly(t *testing.T) {
	opts := livePair(t)
	liveMust(t, os.Chmod(opts.Path, 0444))
	liveMust(t, withLive(opts, func(l *live) error {
		liveMust(t, l.checkpoint())
		if err := l.check(true); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("write check on read-only source: %v", err)
		}
		return nil
	}))
	liveExpect(t, opts.Path, liveMarkdown)
}

func TestLiveRechecksBeforeDisclosure(t *testing.T) {
	opts := livePair(t)
	dir := filepath.Dir(opts.Path)
	// Replace the directory with an identical pair after loading the
	// result but before it can be returned to the caller.
	got, err := observe(opts, func(l *live) (string, error) {
		liveMust(t, os.Rename(dir, dir+".old"))
		t.Cleanup(func() { os.RemoveAll(dir + ".old") })
		liveMust(t, os.Mkdir(dir, 0700))
		liveMust(t, os.WriteFile(opts.Path, l.doc.Markdown, 0600))
		liveMust(t, os.WriteFile(opts.Path+".doct.json", []byte(liveReview), 0600))
		return string(l.doc.Markdown), nil
	})
	if err == nil || got != "" {
		t.Fatalf("revealed %q after directory substitution: %v", got, err)
	}
}

func TestLiveRejectsUnsafePair(t *testing.T) {
	for _, kind := range []string{"symlink before dotdot", "hard link", "linked review", "fifo", "invalid UTF-8", "oversize source", "managed", "history"} {
		t.Run(kind, func(t *testing.T) {
			opts := livePair(t)
			path, dir := opts.Path, filepath.Dir(opts.Path)
			switch kind {
			case "symlink before dotdot":
				liveMust(t, os.Mkdir(dir+"/other", 0700))
				liveMust(t, os.Symlink(dir+"/other", dir+"/alias"))
				opts.Path = dir + "/alias/../" + filepath.Base(path)
			case "hard link":
				liveMust(t, os.Link(path, path+".link"))
			case "linked review":
				liveMust(t, os.Rename(path+".doct.json", path+".other"))
				liveMust(t, os.Symlink(path+".other", path+".doct.json"))
			case "fifo":
				liveMust(t, os.Remove(path))
				liveMust(t, unix.Mkfifo(path, 0600))
			case "invalid UTF-8":
				liveMust(t, os.WriteFile(path, []byte{0xff}, 0600))
			case "oversize source":
				liveMust(t, os.Truncate(path, review.MaxSharedBytes+1))
			case "managed", "history":
				tree := "doct/sessions/ABCDEFGHIJKLMNOPQRSTUVWXYZ"
				if kind == "history" {
					tree = "DOCT/Revisions/other"
				}
				opts.Path = filepath.Join(dir, tree, "review.md")
				liveMust(t, os.MkdirAll(filepath.Dir(opts.Path), 0700))
				liveMust(t, os.Rename(path, opts.Path))
				liveMust(t, os.Rename(path+".doct.json", opts.Path+".doct.json"))
			}
			if err := withLive(opts, func(*live) error { return nil }); err == nil {
				t.Fatal("admitted unsafe review")
			}
		})
	}
}
