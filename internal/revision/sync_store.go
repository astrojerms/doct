//go:build linux || darwin

package revision

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/astrojerms/doct/internal/boundfs"
	"golang.org/x/sys/unix"
)

type syncState int

const (
	planned syncState = iota
	prepared
	published
	cancelled
)

// openLedger validates ownership, privacy and inventory even for read-only
// callers. Sync also needs to create files in that exact ledger, or create
// its missing directories starting at the nearest existing ancestor. Don't
// require write access to a config parent that won't be modified.
func (l *ledger) checkWritable() error {
	root, err := boundfs.Open("/")
	if err != nil {
		return err
	}
	defer root.Close()
	rel := l.directory[1:]
	for name := rel; ; name = filepath.Dir(name) {
		dir, home, err := root.OpenDir(name)
		if l.index.Home == "" && name != "." && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		defer dir.Close()
		if name == rel && home != l.index.Home {
			return errLedger
		}
		if err := boundfs.CheckWritableDir(dir); err != nil {
			return err
		}
		if runtime.GOOS == "linux" && l.index.Home == "" {
			// mkdir(0700) inherits setgid through all missing parents.
			// The revisions directory must be exactly private on creation.
			info, err := dir.Stat()
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSetgid != 0 {
				return errors.New("use a configuration location where new revision directories can be mode 0700 without inheriting setgid")
			}
		}
		return nil
	}
}

// Reconstruct the inventory addressed by PlanSync. On a first save the
// private directory is created only after the journal is durable.
func (h SyncHistory) original(idx ledgerIndex) ledgerIndex {
	idx.Records = idx.Records[:h.Count:h.Count]
	idx.Next = h.IDs
	return idx
}

func (h SyncHistory) inspect() (*ledger, syncState, error) {
	l, err := openLedger(binding{Path: h.Path, ParentID: h.ParentID, DocumentID: h.DocumentID})
	if err != nil {
		return nil, planned, err
	}
	if h.Count < 0 || h.Count > len(l.index.Records) || h.Initial && h.Count != 0 || h.IDs == h.Next {
		return nil, planned, errLedger
	}
	if l.index.Home == "" {
		if !h.Initial {
			return nil, planned, errLedger
		}
		l.index.Next = h.IDs
		if err := l.index.validate(l.binding, ""); err != nil {
			return nil, planned, err
		}
	}
	old := h.original(l.index)
	if h.Initial {
		old.Home = ""
	}
	digest, err := syncDigest(l.directory, old)
	if err != nil || digest != h.Inventory {
		return nil, planned, errLedger
	}
	added := l.index.Records[h.Count:]
	if len(added) == 0 && l.index.Next == h.IDs && !l.interrupted {
		return l, planned, nil
	}
	if l.dirty || l.index.Next != h.Next {
		return nil, planned, errLedger
	}
	// A cancelled sync keeps an unrecorded outgoing version as an ordinary
	// checkpoint, never as a successful replacement.
	result := 1
	if h.Reuse {
		result = 0
	}
	state := published
	switch {
	case len(added) == result && !l.interrupted:
		state = cancelled
	case len(added) == result+1:
		if l.interrupted {
			state = prepared
		}
	default:
		return nil, planned, errLedger
	}
	if h.Reuse && (h.Count == 0 || old.Records[h.Count-1].Revision != h.Before || len(old.Records[h.Count-1].Images) != 0) {
		return nil, planned, errLedger
	}
	for i, r := range added {
		kind, rev := "before", h.Before
		if i == result {
			kind, rev = "sync", h.After
		} else if state == cancelled {
			kind = "checkpoint"
		}
		if r.ID != h.IDs[i] || r.CreatedAt != h.Created || r.Kind != kind || r.Revision != rev || len(r.Images) != 0 {
			return nil, planned, errLedger
		}
	}
	return l, state, nil
}

// A previous rename can be visible even when syncing its parent failed.
// Re-establish durability before advancing the exchange on a retry.
func (h SyncHistory) resync(l *ledger) error {
	d, err := accessLedger(l.directory, false)
	if err != nil {
		return err
	}
	defer d.close()
	if d.home != l.index.Home {
		return errLedger
	}
	if err := d.file.Sync(); err != nil {
		return err
	}
	if h.Initial {
		parent, _, err := d.root.OpenDir(filepath.Dir(d.rel))
		if err != nil {
			return err
		}
		defer parent.Close()
		return parent.Sync()
	}
	return nil
}

// Prepare makes the outgoing version selectable before either endpoint's
// source changes. Interrupted staging is recoverable from journaled bytes.
func (h SyncHistory) Prepare(before, after []byte) error {
	if h == (SyncHistory{}) && bytes.Equal(before, after) {
		return nil
	}
	if sourceRevision(before) != h.Before || sourceRevision(after) != h.After || h.Before == h.After {
		return errLedger
	}
	l, state, err := h.inspect()
	if err != nil {
		return err
	}
	if state != planned {
		return h.resync(l)
	}
	if h.Initial && l.index.Home != "" {
		if err := h.resync(l); err != nil {
			return err
		}
	}
	dirty := l.dirty
	l.dirty = false // only this journal may reclaim the reserved staging names below
	added, sources, err := l.plan(&snapshot{Markdown: before}, snapshot{Markdown: after}, "")
	if err != nil {
		return err
	}
	if (len(added) == 1) != h.Reuse {
		return errLedger
	}
	for i := range added {
		added[i].CreatedAt = h.Created
	}
	added[len(added)-1].Kind = "sync"
	if dirty {
		if err := h.reclaim(l, added, sources); err != nil {
			return err
		}
	}
	_, err = l.stage(added, sources, h.Next, nil)
	return err
}

// Planned validates an unarmed journal. Before both markers were installed
// another writer could have checkpointed without changing either live file.
func (h SyncHistory) Planned() error {
	if h == (SyncHistory{}) {
		return nil
	}
	l, state, err := h.inspect()
	if err != nil {
		return err
	}
	if state != planned || l.dirty {
		return errLedger
	}
	return l.checkWritable()
}

// Check verifies that this operation, not another save with the same bytes,
// has prepared or finalized the history.
func (h SyncHistory) Check() error {
	if h == (SyncHistory{}) {
		return nil
	}
	_, state, err := h.inspect()
	if err != nil {
		return err
	}
	if state == planned {
		return errLedger
	}
	return nil
}

// Finish promotes only a verified replacement. The exchange supplies the
// rename evidence even if a subsequent external save has changed the file.
func (h SyncHistory) Finish(replaced bool) error {
	if h == (SyncHistory{}) {
		return nil
	}
	l, state, err := h.inspect()
	if err != nil {
		return err
	}
	if state != prepared {
		if !replaced && state == planned && !l.dirty {
			return nil
		}
		if replaced && state == published || !replaced && state == cancelled {
			return h.resync(l)
		}
		return errLedger
	}
	d, err := accessLedger(l.directory, false)
	if err != nil {
		return err
	}
	defer d.close()
	idx := l.index
	old, err := h.original(idx).encode()
	if err != nil {
		return err
	}
	check, err := d.pin("index", old)
	if err != nil || d.home != idx.Home {
		return errLedger
	}
	pending, err := idx.encode()
	if err != nil {
		return err
	}
	checkNext, err := d.pin("pending", pending)
	if err != nil || d.inventory(idx, "pending") != nil || check() != nil || checkNext() != nil {
		return errLedger
	}
	if replaced {
		_, err = d.move("pending", "index")
		return err
	}
	last := len(idx.Records) - 1
	if err := d.abort("pending", pending, idx.Records[last:]); err != nil {
		return err
	}
	idx.Records = idx.Records[:last]
	if !h.Reuse {
		idx.Records[last-1].Kind = "checkpoint"
	}
	data, err := idx.encode()
	if err != nil {
		return err
	}
	if _, err := d.write("preparing", data); err != nil {
		return err
	}
	if _, err := d.pin("preparing", data); err != nil || d.inventory(idx, "preparing") != nil || check() != nil {
		return errLedger
	}
	_, err = d.move("preparing", "index")
	return err
}

// Death while writing a reserved payload or the preparing index can leave
// a prefix. Verify all such files against this plan before removing any.
// Never reclaim a published pending index or an unrelated partial write.
func (h SyncHistory) reclaim(l *ledger, added []record, sources []snapshot) error {
	d, err := accessLedger(l.directory, false)
	if err != nil {
		return err
	}
	defer d.close()
	if d.home != l.index.Home {
		return errLedger
	}
	var written []record
	for i, r := range added {
		st, err := d.stat(r.ID)
		if err == unix.ENOENT {
			continue
		}
		if err != nil {
			return errLedger
		}
		f, err := d.read(r.ID, int64(r.Size))
		if err != nil || !bytes.HasPrefix(sources[i].Markdown, f.Data) {
			return errLedger
		}
		added[i].Stamp = stamp(&st)
		written = append(written, added[i])
	}
	extra := ""
	var data []byte
	if _, err := d.stat("preparing"); err != unix.ENOENT {
		idx := l.index
		idx.Next = h.Next
		idx.Records = append(slices.Clip(idx.Records), written...)
		if len(written) != len(added) {
			// Cancellation removes the unpublished result before staging
			// the outgoing-only inventory.
			if len(written) != len(added)-1 {
				return errLedger
			}
			if !h.Reuse {
				idx.Records[h.Count].Kind = "checkpoint"
			}
		}
		want, err := idx.encode()
		if err != nil {
			return err
		}
		f, err := d.read("preparing", int64(len(want)))
		if err != nil || !bytes.HasPrefix(want, f.Data) {
			return errLedger
		}
		extra, data = "preparing", f.Data
	}
	var extras []string
	for _, r := range written {
		extras = append(extras, r.ID)
	}
	if extra != "" {
		extras = append(extras, extra)
	}
	if d.inventory(l.index, extras...) != nil {
		return errLedger
	}
	return d.abort(extra, data, written)
}
