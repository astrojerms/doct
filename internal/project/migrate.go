package project

import (
	"bytes"
	"errors"
	"os"
	"path"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

// Migrate moves one initialized review to the configured store. Unlike an
// ordinary write it can start with a missing destination or two equal copies.
func (p *Project) Migrate(id, to string) error {
	if to != p.Storage() {
		return errors.New("migration destination must match workspace storage")
	}
	m, err := p.prepareMigration(id)
	if err != nil {
		return err
	}

	// Never create a project directory for an adjacent-only review. A new
	// project copy appearing meanwhile will fail the absence check below.
	dirs := []string{path.Dir(m.doc.Path)}
	err = p.root.Dir(review.ProjectReviewDir, to == Shared)
	if err == nil {
		dirs = append(dirs, review.ProjectReviewDir)
	} else if to == Shared || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	unlock, err := p.root.Lock(dirs...)
	if err != nil {
		return err
	}
	defer unlock()

	if err := m.install(); err != nil {
		return err
	}
	return m.finish()
}

type migration struct {
	project *Project
	doc     Document
	source  boundfs.File
	from    string
	to      string
	old     boundfs.File
	chosen  boundfs.File
}

// Inspect before creating directories. File.Check compares identity and exact
// bytes under lock, so a concurrent writer can't invalidate this validation.
func (p *Project) prepareMigration(id string) (*migration, error) {
	doc, err := p.document(id)
	if err != nil {
		return nil, err
	}
	if err := p.Check(); err != nil {
		return nil, err
	}
	shared := p.Storage() == Shared
	m := &migration{
		project: p,
		doc:     doc,
		from:    review.ReviewPath(doc.Path, id, !shared),
		to:      review.ReviewPath(doc.Path, id, shared),
	}
	if err := m.noJournals(); err != nil {
		return nil, err
	}
	m.source, err = p.root.Read(doc.Path, review.MaxSharedBytes)
	if err != nil || !utf8.Valid(m.source.Data) {
		return nil, errors.New("migration requires a safe, readable UTF-8 source within workspace limits")
	}
	m.old, err = p.root.Read(m.from, review.MaxSharedBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("cannot safely read the original review within workspace limits")
	}
	m.chosen, err = p.root.Read(m.to, review.MaxSharedBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("cannot safely read the destination review within workspace limits")
	}
	data := m.old.Data
	switch {
	case m.old.Info == nil && m.chosen.Info == nil:
		return nil, errors.New("no initialized review in either store; restore a backup before migrating")
	case m.old.Info == nil:
		data = m.chosen.Data
	case m.chosen.Info != nil && !bytes.Equal(data, m.chosen.Data):
		return nil, errors.New("review copies differ; reconcile them privately before migrating")
	}
	file, err := review.DecodeShared(data)
	if err != nil || file.DocumentID != id || file.ValidateSource(doc.Path, m.source.Data) != nil {
		return nil, errors.New("migration requires a valid review with the configured document ID")
	}
	return m, nil
}

func (m *migration) noJournals() error {
	if err := review.CheckPending(m.project.root, m.doc.Path); err != nil {
		return err
	}
	if err := m.project.root.Absent(review.JournalPath(m.doc.Path, m.doc.DocumentID, true)); err != nil {
		return errors.New("cannot rule out pending acceptance; check both stores and finish recovery before migrating")
	}
	return nil
}

func (m *migration) checkBinding() error {
	if err := m.source.Check(); err != nil {
		return errors.New("source changed during migration")
	}
	if err := m.noJournals(); err != nil {
		return err
	}
	return m.project.Check()
}

// install and finish run under the same locks. If interrupted between them,
// repeating the command rechecks and syncs the existing copy before removal.
func (m *migration) install() error {
	if m.old.Info == nil {
		return nil // Already installed; finish still verifies both locations.
	}
	// Lock acquisition can block behind a writer. Check scope again before
	// staging any private data, not just at the publication boundary.
	if err := m.project.Check(); err != nil {
		return err
	}
	if m.chosen.Info != nil {
		return m.chosen.Sync()
	}
	stage, err := m.project.root.Stage(m.to, m.old.Data, 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	m.chosen, err = stage.PublishChecked(nil, func() error {
		if err := m.old.Check(); err != nil {
			return errors.New("original review changed during migration")
		}
		return m.checkBinding()
	})
	return err
}

func (m *migration) finish() error {
	if err := m.checkBinding(); err != nil {
		return err
	}
	if err := m.chosen.Check(); err != nil {
		return errors.New("destination review changed during migration")
	}
	if m.old.Info == nil {
		return m.project.root.Absent(m.from)
	}
	// Remove rechecks the original's identity and contents before unlinking,
	// and syncs its directory. Never roll back the durable destination.
	return m.old.Remove()
}
