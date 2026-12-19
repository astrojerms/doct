//go:build linux || darwin

package revision

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func syncPlan(t *testing.T, opts Options, after string) SyncHistory {
	t.Helper()
	var plan SyncHistory
	liveMust(t, withLive(opts, func(l *live) error {
		var err error
		plan, err = PlanSync(l.Path, l.ParentID, l.DocumentID, l.doc.Markdown, []byte(after))
		return err
	}))
	raw, err := json.Marshal(plan)
	liveMust(t, err)
	var recovered SyncHistory
	liveMust(t, json.Unmarshal(raw, &recovered))
	return recovered
}

func syncShown(t *testing.T, opts Options, id, text string) {
	t.Helper()
	s, err := Show(Options{Path: opts.Path}, id)
	if err != nil || s.Version.Markdown != text {
		t.Fatalf("show %s: %+v, %v", id, s, err)
	}
}

func TestSyncHistoryUnarmedJournal(t *testing.T) {
	opts := actionFile(t, "same source")
	for range 2 {
		h := syncPlan(t, opts, "new")
		liveMust(t, h.Planned())
		actionCheckpoint(t, opts)
		if err := h.Planned(); err == nil {
			t.Fatal("unarmed journal survived an independent checkpoint")
		}
	}
	h := syncPlan(t, opts, "new")
	actionWrite(t, filepath.Join(actionHistory(t, opts, "checkpoint", "checkpoint").Directory, "preparing"), []byte("partial"))
	if err := h.Planned(); err == nil {
		t.Fatal("unarmed journal claimed unrelated staging")
	}
}

func TestSyncHistoryRestart(t *testing.T) {
	const before, after = "external\r\n猫", "merged\n"
	for _, test := range []struct {
		name                      string
		reused, replace, external bool
	}{
		{"first save", false, true, false},
		{"reuse previous", true, true, false},
		{"intervening save", false, false, true},
		{"save after rename", false, true, true},
		{"cancel with checkpoint", true, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := actionFile(t, before)
			kinds := []string{"before"}
			if test.reused {
				actionCheckpoint(t, opts)
				kinds[0] = "checkpoint"
			}
			h := syncPlan(t, opts, after)
			if err := h.Check(); err == nil {
				t.Fatal("unprepared history accepted")
			}
			if err := h.Finish(true); err == nil {
				t.Fatal("recorded an unstaged result")
			}
			liveMust(t, h.Finish(false))
			prepare := func() { t.Helper(); liveMust(t, h.Prepare([]byte(before), []byte(after))) }
			prepare()
			pending := actionHistory(t, opts, kinds...)
			if !pending.Interrupted || !strings.Contains(pending.Recovery, "sync recover") {
				t.Fatalf("no sync recovery guidance: %+v", pending)
			}
			syncShown(t, opts, pending.Entries[0].ID, before)
			candidate := h.IDs[1]
			if test.reused {
				candidate = h.IDs[0]
			}
			if _, err := Show(opts, candidate); err == nil {
				t.Fatal("unpublished result was selectable")
			}
			if test.replace {
				actionReplace(t, opts.Path, []byte(after))
				kinds = append(kinds, "sync")
			} else {
				kinds[0] = "checkpoint"
			}
			current := after
			if test.external {
				current = "later save"
				actionReplace(t, opts.Path, []byte(current))
			}
			prepare()
			liveMust(t, h.Check())
			liveMust(t, h.Finish(test.replace))
			first := actionHistory(t, opts, kinds...)
			if first.Interrupted || first.IncompleteStaging || first.Entries[0].ID != pending.Entries[0].ID {
				t.Fatalf("lost original: %+v", first)
			}
			prepare()
			liveMust(t, h.Check())
			liveMust(t, h.Finish(test.replace))
			if err := h.Finish(!test.replace); err == nil {
				t.Fatal("reversed a recorded outcome")
			}
			if got := actionHistory(t, opts, kinds...); !reflect.DeepEqual(got, first) {
				t.Fatalf("replayed history: %+v", got)
			}
			syncShown(t, opts, "current", current)
			syncShown(t, opts, first.Entries[0].ID, before)
			if test.replace {
				syncShown(t, opts, candidate, after)
			} else if _, err := Show(opts, candidate); err == nil {
				t.Fatal("abandoned result became selectable")
			}
			actionCheckpoint(t, opts)
			if err := h.Check(); err == nil {
				t.Fatal("accepted an unrelated newer inventory")
			}
		})
	}
}

func TestSyncHistoryReadOnlyAndNoGrants(t *testing.T) {
	const text = "![drawing](map.svg)"
	opts := actionFile(t, text)
	dir := actionHistory(t, opts).Directory
	unchanged := syncPlan(t, opts, text)
	liveMust(t, unchanged.Prepare([]byte(text), []byte(text)))
	liveMust(t, unchanged.Check())
	liveMust(t, unchanged.Finish(true))
	syncPlan(t, opts, "different")
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preflight or no-op created history: %v", err)
	}
	asset := filepath.Join(filepath.Dir(opts.Path), "map.svg")
	actionWrite(t, asset, []byte(mediaDrawing))
	opts.Assets = []string{"map.svg"}
	actionCheckpoint(t, opts)
	liveMust(t, os.Remove(asset))
	const result = text + "\nnew"
	h := syncPlan(t, opts, result)
	liveMust(t, h.Prepare([]byte(text), []byte(result)))
	actionReplace(t, opts.Path, []byte(result))
	liveMust(t, h.Finish(true))
	entries := actionHistory(t, opts, "checkpoint", "before", "sync").Entries
	if len(entries[0].Images) != 1 || len(entries[1].Images) != 0 || len(entries[2].Images) != 0 {
		t.Fatalf("inherited image grant: %+v", entries)
	}
	syncShown(t, opts, entries[1].ID, text)
}

func TestSyncHistoryPreflightLastSlot(t *testing.T) {
	opts := actionFile(t, "saved")
	actionCheckpoint(t, opts)
	// Fill all but one slot with independent, selectable copies without
	// paying for hundreds of serialized checkpoints in this boundary test.
	liveMust(t, withLive(opts, func(l *live) error {
		store, err := openLedger(l.binding)
		if err != nil {
			return err
		}
		d, err := accessLedger(store.directory, false)
		if err != nil {
			return err
		}
		defer d.close()
		idx := store.index
		for len(idx.Records) < maxEntries-1 {
			r := idx.Records[0]
			r.ID = reserveIDs()[0]
			actionWrite(t, filepath.Join(store.directory, r.ID), l.doc.Markdown)
			st, err := d.stat(r.ID)
			if err != nil {
				return err
			}
			r.Stamp = stamp(&st)
			idx.Records = append(idx.Records, r)
		}
		data, err := idx.encode()
		if err != nil {
			return err
		}
		actionWrite(t, filepath.Join(store.directory, "index"), data)
		return nil
	}))
	h := syncPlan(t, opts, "new")
	actionReplace(t, opts.Path, []byte("unsaved"))
	liveMust(t, withLive(opts, func(l *live) error {
		_, err := PlanSync(l.Path, l.ParentID, l.DocumentID, l.doc.Markdown, []byte("new"))
		if !errors.Is(err, errCapacity) {
			t.Fatalf("allowed two observations in one slot: %v", err)
		}
		return nil
	}))
	actionReplace(t, opts.Path, []byte("saved"))
	liveMust(t, h.Prepare([]byte("saved"), []byte("new")))
	actionReplace(t, opts.Path, []byte("new"))
	liveMust(t, h.Finish(true))
	list, err := History(opts)
	if err != nil || len(list.Entries) != maxEntries || list.Entries[maxEntries-1].Kind != "sync" {
		t.Fatalf("last slot not used for result: %d entries, %v", len(list.Entries), err)
	}
}

func TestSyncHistoryStagingRecovery(t *testing.T) {
	before, after := []byte("old"), []byte("proposed")
	for _, window := range []string{"payload", "index", "cancel", "corrupt staging", "corrupt pending"} {
		t.Run(window, func(t *testing.T) {
			opts := actionFile(t, "earlier")
			actionCheckpoint(t, opts)
			actionReplace(t, opts.Path, before)
			h := syncPlan(t, opts, string(after))
			liveMust(t, h.Prepare(before, after))
			dir := actionHistory(t, opts, "checkpoint", "before").Directory
			pending := filepath.Join(dir, "pending")
			result := filepath.Join(dir, h.IDs[1])
			switch window {
			case "payload", "corrupt staging":
				liveMust(t, os.Remove(pending))
				actionWrite(t, result, after[:3])
				if window == "corrupt staging" {
					actionWrite(t, result, []byte("bad"))
				}
			case "index":
				liveMust(t, os.Truncate(pending, 75))
				liveMust(t, os.Rename(pending, filepath.Join(dir, "preparing")))
			case "cancel":
				liveMust(t, os.Remove(pending))
				liveMust(t, os.Remove(result))
			case "corrupt pending":
				actionReplace(t, result, []byte("impostor"))
			}
			if err := h.Check(); err == nil {
				t.Fatal("lost or damaged evidence accepted as ready")
			}
			err := h.Prepare(before, after)
			if strings.HasPrefix(window, "corrupt") {
				if err == nil || h.Finish(true) == nil {
					t.Fatal("published damaged evidence")
				}
				liveExpect(t, opts.Path, string(before))
				return
			}
			liveMust(t, err)
			liveMust(t, h.Check())
			liveMust(t, h.Finish(false))
			entries := actionHistory(t, opts, "checkpoint", "checkpoint").Entries
			syncShown(t, opts, entries[0].ID, "earlier")
			syncShown(t, opts, entries[1].ID, string(before))
		})
	}
}
