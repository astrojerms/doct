package offline

import (
	"bytes"
	"errors"
	"strings"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/revision"
)

func recoverPublication(work, hub *pair, s *checkoutState) (string, error) {
	if work.Root.Absent(journalPath) == nil {
		if err := work.uninterrupted(); err != nil {
			return "", err
		}
		if err := hub.uninterrupted(); err != nil {
			return "", err
		}
		return "", errors.New("no interrupted sync; use doct sync preview WORK HUB to check the current result")
	}
	t := &publication{work: work, hub: hub, state: s}
	if err := t.resume(); err != nil {
		return "", errors.Join(ErrPending, err)
	}
	if t.j.Interrupted {
		return "needs-new-preview", nil
	}
	return "recovered", nil
}

func (t *publication) resume() error {
	f, err := checkoutFile(t.work.Root, journalPath, maxHeader)
	if err != nil || t.j.decode(f.Data) != nil || f.Sync() != nil {
		return errEvidence
	}
	t.record = &f
	o := &t.j.Operation
	if !sameCheckoutFile(fileID(t.state.marker), o.Seal) || t.state.StateDir != o.StateDir {
		return errEvidence
	}
	for _, e := range t.ends() {
		if !e.bound() {
			return errEvidence
		}
		id, err := t.j.markerID(e.side)
		if err != nil {
			return err
		}
		*e.marker, err = readMarker(e.p, id)
		if err != nil {
			return err
		}
	}
	if t.hubMarker != nil && t.workMarker == nil || t.j.Armed && !t.j.Complete && t.hubMarker == nil {
		return errEvidence
	}
	if err := t.stages(func(r *retained, root *boundfs.Root) error { return r.open(root, t.j.Complete) }); err != nil {
		return err
	}
	if err := t.check(); err != nil {
		return err
	}
	if t.j.Complete {
		return t.resumeRelease()
	}
	if err := t.inspect(); err != nil {
		return err
	}
	return t.run()
}

// Validate all paths before any ledger method: a saved path is evidence to
// compare, never an instruction to open another document's private history.
func (e endpoint) bound() bool {
	if e.Path != e.p.Path || e.ParentID != e.p.ParentID || e.DocumentID != e.p.DocumentID || e.Source.Mode != uint32(e.p.Source.Info.Mode()) {
		return false
	}
	if !e.Source.permits(e.Markdown, e.p.Source) || !e.Review.permits(e.Sidecar, e.p.Review) {
		return false
	}
	h := e.History
	if !e.Markdown.present() {
		return h == (revision.SyncHistory{}) && !e.Outgoing.present() && !*e.saved
	}
	return h.Path == e.Path && h.ParentID == e.ParentID && h.DocumentID == e.DocumentID &&
		h.Before == e.Source.Digest && h.Before == e.Outgoing.ID.Digest && h.After == e.Markdown.ID.Digest && e.Outgoing.present()
}

// Bind both the original and the staged permissions. A different editor
// inode is handled by the normal interrupted-save checks, not overwritten.
func (id fileIdentity) permits(r retained, current boundfs.File) bool {
	if r.present() && (r.ID.Mode != id.Mode || r.ID.Group != id.Group) {
		return false
	}
	if current.AccessGroup() == id.Group {
		return true
	}
	object := current.ObjectID()
	return object != id.ObjectID && object != r.ID.ObjectID
}

// A completed journal has no remaining content writes. A marker may
// already have been removed; never reinstall one or rerun history here.
func (t *publication) resumeRelease() error {
	if !sameCheckoutFile(fileID(t.state.File), t.j.FinalBase) {
		return errEvidence
	}
	for i, e := range t.ends() {
		want := [2]fileIdentity{t.j.FinalHub, t.j.FinalWork}[i]
		if want != fileID(e.p.Review) {
			if *e.marker != nil {
				return errEvidence
			}
			t.j.Interrupted = true
		}
		if e.sourceChanged() {
			t.j.Interrupted = true
		}
		if *e.marker != nil && t.j.Prepared {
			if err := e.History.Check(); err != nil {
				return err
			}
		}
	}
	return t.release()
}

func (e endpoint) sourceChanged() bool {
	want := e.Source
	if *e.saved {
		want = e.Markdown.ID
	}
	return e.sourceID() != want
}

func (e endpoint) sourceID() fileIdentity {
	return identify(e.p.Source, e.p.Revision)
}

// The empty, bound stage must correspond to the file now at the destination.
// An in-place save changes mtime and bytes. Accept that as rename evidence
// only with the original device, inode and creation time; sourceChanged still
// compares the full snapshot to stop further publication.
func (e endpoint) renamed() bool {
	got := e.sourceID()
	if e.MarkdownBirth == 0 {
		return got == e.Markdown.ID && boundfs.CheckOwner(e.p.Source.Info) == nil
	}
	return sameInodeAndMode(got, e.Markdown.ID) && e.sameStage(e.p.Source)
}

func (e endpoint) sameStage(f boundfs.File) bool {
	if boundfs.CheckOwner(f.Info) != nil {
		return false
	}
	if e.MarkdownBirth == 0 {
		return true
	}
	birth, err := f.BirthTime()
	return err == nil && birth == e.MarkdownBirth
}

func (t *publication) inspect() error {
	changed := false
	stale := false
	for _, e := range t.ends() {
		// Before its marker exists, even a checkpoint without any
		// content change can invalidate this endpoint's reservation.
		if !t.j.Armed && *e.marker == nil && e.History.Planned() != nil {
			stale = true
		}
		if e.Markdown.present() {
			if e.Outgoing.file == nil {
				return errEvidence
			}
			if e.Markdown.file == nil {
				if !t.j.Prepared {
					return errEvidence
				}
				// Death after rename but before the receipt: prove the
				// actual staged inode arrived, not just matching prose.
				if !*e.saved {
					if !e.renamed() || e.p.Source.Sync() != nil {
						return errEvidence
					}
					*e.saved = true
					changed = true
				}
			} else if *e.saved || !e.sameStage(*e.Markdown.file) {
				return errEvidence
			}
		}
		if e.sourceChanged() && !t.j.Interrupted {
			t.j.Interrupted = true
			changed = true
		}
		if e.Sidecar.present() && e.Sidecar.file == nil {
			if !t.j.Prepared || fileID(e.p.Review) != e.Sidecar.ID || e.p.Review.Sync() != nil {
				return errEvidence
			}
		} else if fileID(e.p.Review) != e.Review {
			// Before the interlocks are armed a normal writer can still
			// succeed. No publication has begun: discard only our stages.
			if t.j.Armed || *e.marker != nil {
				return errEvidence
			}
			stale = true
		}
	}
	if err := t.checkBase(); err != nil {
		return err
	}
	if stale {
		t.j.Interrupted = true
		return t.seal()
	}
	if changed {
		if err := t.saveJournal(); err != nil {
			return err
		}
	}
	if t.j.Prepared {
		for _, e := range t.ends() {
			// A stopped cancellation may need to reconstruct only its
			// own pending inventory before Finish(false) can run again.
			if t.j.Interrupted && e.Markdown.file != nil {
				if err := e.History.Prepare(e.Outgoing.file.Data, e.Markdown.file.Data); err != nil {
					return err
				}
			}
			if err := e.History.Check(); err != nil {
				return err
			}
		}
	}
	return nil
}

// ObjectID ends in mtime, which changes on an in-place write.
func sameInodeAndMode(a, b fileIdentity) bool {
	i, j := strings.LastIndexByte(a.ObjectID, ':'), strings.LastIndexByte(b.ObjectID, ':')
	return i > 0 && j > 0 && a.ObjectID[:i] == b.ObjectID[:j] && a.Mode == b.Mode && a.Group == b.Group
}

// The seal and common state can be repaired in place. Require the same
// device and inode, permissions and complete bytes, but not the repair mtime.
func sameCheckoutFile(a, b fileIdentity) bool {
	return a == b || a.Digest == b.Digest && sameInodeAndMode(a, b)
}

func (t *publication) checkBase() error {
	o := &t.j.Operation
	for _, r := range []*retained{&o.Next, &t.j.DiscussionBase} {
		if r.present() && r.file == nil {
			if !t.j.Prepared || !sameCheckoutFile(fileID(t.state.File), r.ID) || t.state.File.Sync() != nil {
				return errEvidence
			}
			return nil
		}
	}
	if !sameCheckoutFile(fileID(t.state.File), o.Base) {
		return errEvidence
	}
	return nil
}

// If an editor intervened, do not advance the source ancestor. Only when
// both reviews were delivered do we need to remember their common lineage:
// otherwise a delivered hub correction looks like offline moderation on
// the next preview. Never roll back an already committed common state.
func (t *publication) advance() error {
	o := &t.j.Operation
	r := &o.Next
	if t.j.Interrupted {
		if r.present() && r.file == nil || o.Work.Sidecar.file != nil || o.Hub.Sidecar.file != nil || !o.Work.Sidecar.present() {
			return nil
		}
		r = &t.j.DiscussionBase
		if !r.present() {
			next, err := t.state.Next(t.state.Source, t.hub.Review.Data)
			if err != nil {
				return err
			}
			if bytes.Equal(next, t.state.File.Data) {
				return nil
			}
			if err := r.stage(t.work, next, 0600); err != nil {
				return err
			}
			previous := t.record
			if err := t.saveJournal(); err != nil {
				// Only a committed or uncertain journal rename can have
				// registered this new stage for the next recovery.
				if t.record == previous && !errors.Is(err, boundfs.ErrRenameUncertain) {
					return errors.Join(err, r.remove(t.work.Root))
				}
				return err
			}
		}
	}
	if r.file == nil {
		return nil
	}
	if err := t.replace(r, &t.state.File); err != nil {
		return err
	}
	return boundary("state")
}
