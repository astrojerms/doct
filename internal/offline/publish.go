package offline

import (
	"bytes"
	"errors"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

// Tests can terminate a process at a durable boundary. No command option
// or environment variable controls publication.
var publicationHook func(string) error

func boundary(step string) error {
	if publicationHook != nil {
		return publicationHook(step)
	}
	return nil
}

type publication struct {
	work, hub                     *pair
	state                         *checkoutState
	j                             journal
	record, workMarker, hubMarker *boundfs.File
}

type endpoint struct {
	*endpointRecord
	p      *pair
	side   string
	saved  *bool
	marker **boundfs.File
}

func (t *publication) ends() [2]endpoint {
	return [2]endpoint{
		{&t.j.Operation.Hub, t.hub, "hub", &t.j.HubSaved, &t.hubMarker},
		{&t.j.Operation.Work, t.work, "work", &t.j.WorkSaved, &t.workMarker},
	}
}

func (t *publication) check() error {
	if err := t.state.Check(); err != nil {
		return err
	}
	if t.record != nil {
		if err := t.record.Check(); err != nil {
			return err
		}
	}
	for _, e := range t.ends() {
		if err := e.p.check(); err != nil {
			return err
		}
		// Probe the replacements before journaling and on resume. Once
		// sealed, cleanup may already have removed unused stages.
		if !t.j.Complete {
			for _, r := range []*retained{&e.Markdown, &e.Sidecar} {
				if r.file != nil && r.file.CheckWritable() != nil {
					return errEvidence
				}
			}
		}
		if m := *e.marker; m != nil {
			if err := m.Check(); err != nil {
				return err
			}
		} else if err := e.p.uninterrupted(); err != nil {
			return err
		}
	}
	return nil
}

func publish(work, hub *pair, s *checkoutState, source, workReview, hubReview []byte) error {
	if len(source) > review.MaxSharedBytes || len(workReview) > review.MaxSharedBytes || len(hubReview) > review.MaxSharedBytes {
		return errors.New("sync result exceeds 16 MiB")
	}
	next, err := s.Next(source, hubReview)
	if err != nil {
		return err
	}
	t := &publication{work: work, hub: hub, state: s}
	o := &t.j.Operation
	o.Version, o.Seal, o.StateDir, o.Base = 1, fileID(s.marker), s.StateDir, fileID(s.File)
	ends := t.ends()
	for _, e := range ends {
		p := e.p
		e.Path, e.ParentID, e.DocumentID = p.Path, p.ParentID, p.DocumentID
		e.Source, e.Review = fileID(p.Source), fileID(p.Review)
		e.History, err = revision.PlanSync(p.Path, p.ParentID, p.DocumentID, p.Source.Data, source)
		if err != nil {
			return err
		}
	}
	if err := boundary("before-journal"); err != nil {
		return err
	}
	if err := t.check(); err != nil {
		return err
	}
	// Until the journal rename, no marker, ledger or destination has been
	// touched. Never discard the stages if the rename might have committed.
	if err := t.stage(ends, source, hubReview, workReview, next); err != nil {
		if t.record == nil && !errors.Is(err, boundfs.ErrRenameUncertain) {
			return errors.Join(err, t.stages((*retained).remove))
		}
		return errors.Join(ErrPending, err)
	}
	if err := boundary("journal"); err != nil {
		return errors.Join(ErrPending, err)
	}
	if err := t.run(); err != nil {
		return errors.Join(ErrPending, err)
	}
	return nil
}

func (t *publication) stage(ends [2]endpoint, source, hubReview, workReview, next []byte) error {
	for i, e := range ends {
		p := e.p
		if e.History != (revision.SyncHistory{}) {
			// A concurrent save may land before history preparation. Retain
			// the exact outgoing bytes only on their own endpoint.
			if err := e.Outgoing.stage(p, p.Source.Data, 0600); err != nil {
				return err
			}
			if err := e.Markdown.replacement(p, p.Source, source); err != nil {
				return err
			}
			birth, err := e.Markdown.file.BirthTime()
			if err != nil {
				return err
			}
			e.MarkdownBirth = birth
		}
		sidecar := [2][]byte{hubReview, workReview}[i]
		if !bytes.Equal(p.Review.Data, sidecar) {
			if err := e.Sidecar.replacement(p, p.Review, sidecar); err != nil {
				return err
			}
		}
	}
	if !bytes.Equal(next, t.state.File.Data) {
		if err := t.j.Operation.Next.stage(t.work, next, 0600); err != nil {
			return err
		}
	}
	return t.saveJournal()
}

// Both interlocks must be durable before even the first history mutation.
// Work is locked first and released last so another checkout cannot adopt
// this journal. An interrupted marker install resumes before preparation.
func (t *publication) arm() error {
	ends := t.ends()
	for i := len(ends) - 1; i >= 0; i-- {
		e := ends[i]
		if *e.marker != nil {
			continue
		}
		id, err := t.j.markerID(e.side)
		if err != nil {
			return err
		}
		if err := t.check(); err != nil {
			return err
		}
		*e.marker, err = createMarker(e.p, id)
		if err != nil {
			return err
		}
		if err := boundary(e.side + "-marker"); err != nil {
			return err
		}
	}
	t.j.Armed = true
	return t.saveJournal()
}

func (t *publication) prepare() error {
	for _, e := range t.ends() {
		if !e.Markdown.present() {
			continue
		}
		if err := t.check(); err != nil {
			return err
		}
		if err := e.History.Prepare(e.Outgoing.file.Data, e.Markdown.file.Data); err != nil {
			return err
		}
		if err := boundary(e.side + "-prepare"); err != nil {
			return err
		}
	}
	t.j.Prepared = true
	return t.saveJournal()
}

func (t *publication) replace(r *retained, dst *boundfs.File) error {
	f, err := r.file.ReplaceChecked(*dst, func() error {
		for _, e := range t.ends() {
			if e.Markdown.present() {
				if err := e.History.Check(); err != nil {
					return err
				}
			}
		}
		return t.check()
	})
	if err != nil {
		return err
	}
	*dst = f
	r.file = nil
	return nil
}

func (t *publication) commit(e endpoint) error {
	if e.Markdown.present() {
		if !t.j.Interrupted && !*e.saved {
			if err := t.replace(&e.Markdown, &e.p.Source); err != nil {
				return err
			}
			if err := boundary(e.side + "-rename"); err != nil {
				return err
			}
			e.p.Revision = e.Markdown.ID.Digest
			*e.saved = true
			if err := t.saveJournal(); err != nil {
				return err
			}
			if err := boundary(e.side + "-source"); err != nil {
				return err
			}
		}
		if err := t.check(); err != nil {
			return err
		}
		if err := e.History.Finish(*e.saved); err != nil {
			return err
		}
		if err := boundary(e.side + "-finish"); err != nil {
			return err
		}
	}
	if !t.j.Interrupted && e.Sidecar.file != nil {
		if err := t.replace(&e.Sidecar, &e.p.Review); err != nil {
			return err
		}
		return boundary(e.side + "-review")
	}
	return nil
}

func (t *publication) run() error {
	if t.j.Complete {
		return t.release()
	}
	if !t.j.Armed {
		if err := t.arm(); err != nil {
			return err
		}
	}
	if !t.j.Prepared {
		if err := t.prepare(); err != nil {
			return err
		}
	}
	for _, e := range t.ends() {
		if err := t.commit(e); err != nil {
			return err
		}
	}
	if err := t.advance(); err != nil {
		return err
	}
	if err := t.seal(); err != nil {
		return err
	}
	return t.release()
}

func (t *publication) seal() error {
	t.j.Complete = true
	t.j.FinalHub = fileID(t.hub.Review)
	t.j.FinalWork = fileID(t.work.Review)
	t.j.FinalBase = fileID(t.state.File)
	if err := t.saveJournal(); err != nil {
		return err
	}
	return boundary("complete")
}

func (t *publication) release() error {
	if err := t.check(); err != nil {
		return err
	}
	if err := t.stages((*retained).remove); err != nil {
		return err
	}
	for _, e := range t.ends() {
		if m := *e.marker; m != nil {
			if err := t.check(); err != nil {
				return err
			}
			if err := m.Remove(); err != nil {
				return err
			}
			*e.marker = nil
			if err := boundary(e.side + "-release"); err != nil {
				return err
			}
		}
	}
	if err := t.check(); err != nil {
		return err
	}
	if err := t.record.Remove(); err != nil {
		return err
	}
	if err := boundary("released"); err != nil {
		return err
	}
	return t.checkReleased()
}

func (t *publication) checkReleased() error {
	t.record = nil
	if err := t.work.Root.Absent(journalPath); err != nil {
		return err
	}
	return t.check()
}
