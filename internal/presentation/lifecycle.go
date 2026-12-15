package presentation

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

// Take the nonblocking session lease first, then serialize with ordinary
// writers to the adjacent review. Keep both until the binding is settled.
func lockInactive(id string) (*Lease, func(), error) {
	l, err := acquire(id)
	if err != nil {
		return nil, nil, err
	}
	unlock, err := l.root.Lock(".")
	if err != nil {
		l.Close()
		return nil, nil, err
	}
	return l, func() {
		unlock()
		l.Close()
	}, nil
}

// Archive changes only the local listing. It does not finish a review.
func Archive(id string) (Record, error) {
	l, release, err := lockInactive(id)
	if err != nil {
		return Record{}, err
	}
	defer release()
	if l.Archived {
		return l.Record, nil
	}
	next := l.Record
	next.Archived = true
	if err := l.save(next, func() error { return l.Store.Check(nil) }); err != nil {
		return Record{}, err
	}
	return next, nil
}

type scratchPair struct {
	lease           *Lease
	source, sidecar boundfs.File
}

// Only the selected session's own fixed names can ever be removed. Read the
// raw sidecar rather than encoding a new copy of its decoded discussion.
func (l *Lease) scratch() (scratchPair, error) {
	if !l.Temporary || l.Path != filepath.Join(l.home, sourceName) {
		return scratchPair{}, errors.New("requires a temporary presentation")
	}
	source, err := l.root.Read(sourceName, review.MaxSharedBytes)
	if err != nil {
		return scratchPair{}, err
	}
	if !utf8.Valid(source.Data) {
		return scratchPair{}, errors.New("invalid UTF-8 in temporary source")
	}
	sidecar, err := l.root.Read(review.ReviewPath(sourceName, l.DocumentID, false), review.MaxSharedBytes)
	if err != nil {
		return scratchPair{}, err
	}
	if !owned(source.Info) || !owned(sidecar.Info) {
		return scratchPair{}, errors.New("temporary review files must belong to the current user")
	}
	file, err := review.DecodeShared(sidecar.Data)
	if err != nil || file.DocumentID != l.DocumentID {
		return scratchPair{}, errors.New("temporary review does not match the presentation")
	}
	p := scratchPair{l, source, sidecar}
	return p, p.check()
}

func (p scratchPair) check() error {
	if err := p.source.Check(); err != nil {
		return err
	}
	if err := p.sidecar.Check(); err != nil {
		return err
	}
	l := p.lease
	for _, name := range []string{
		review.JournalPath(sourceName, l.DocumentID, false),
		review.JournalPath(sourceName, l.DocumentID, true),
		review.ReviewPath(sourceName, l.DocumentID, true),
	} {
		if err := l.root.Absent(name); err != nil {
			return errors.New("resolve interrupted acceptance or conflicting review storage first")
		}
	}
	return l.validate()
}

func (p scratchPair) remove() error {
	if err := p.sidecar.Check(); err != nil {
		return err
	}
	if err := p.source.Remove(); err != nil {
		return err
	}
	return p.sidecar.Remove()
}

// Promote publishes both files before switching the registry. A failure or
// interruption between those commits leaves an independently usable copy,
// not permission to overwrite it on retry.
func Promote(id, dir string) (Record, error) {
	l, release, err := lockInactive(id)
	if err != nil {
		return Record{}, err
	}
	defer release()
	pair, err := l.scratch()
	if err != nil {
		return Record{}, err
	}
	// Open the supplied parent before cleaning: link/../ must not erase a
	// component that would redirect the actual operation.
	dir = strings.TrimRight(dir, "/")
	parent, base := filepath.Split(dir)
	if parent == "" {
		parent = "."
	}
	root, err := boundfs.Open(parent)
	if err != nil {
		return Record{}, err
	}
	defer root.Close()
	absolute, err := filepath.Abs(dir)
	if err != nil || !utf8.ValidString(absolute) {
		return Record{}, errors.New("cannot obtain an absolute UTF-8 destination path")
	}
	next := l.Record
	next.Path = filepath.Join(absolute, sourceName)
	next.Temporary = false
	if err := outsideRegistry(next.Path); err != nil {
		return Record{}, err
	}
	stage, err := root.StageDir(base, pair.source, pair.sidecar)
	if err != nil {
		return Record{}, fmt.Errorf("promotion needs a new directory under a safe parent: %w", err)
	}
	defer stage.Discard()
	if err := stage.Publish(pair.check); err != nil {
		return Record{}, fmt.Errorf("publish saved review: %w", err)
	}
	return pair.rebind(next, stage)
}

// Both cooperating directory locks are held. Keep the old pair until the
// replacement record is durable, even when the destination is already visible.
func (pair scratchPair) rebind(next Record, stage *boundfs.DirStage) (Record, error) {
	if err := pair.lease.save(next, func() error {
		if err := pair.check(); err != nil {
			return err
		}
		return stage.Check()
	}); err != nil {
		return Record{}, fmt.Errorf("saved directory published; check the session binding before retrying: %w", err)
	}
	// Never roll back a published directory or consult stale registration
	// metadata. Only the original verified files are eligible for removal.
	if err := stage.Check(); err != nil {
		return Record{}, err
	}
	if err := pair.remove(); err != nil {
		return Record{}, fmt.Errorf("review promoted, but could not retire temporary files: %w", err)
	}
	return next, nil
}

// Cleanup is explicit, never recursive and never accepts a filesystem path.
func Cleanup(id string) error {
	l, release, err := lockInactive(id)
	if err != nil {
		return err
	}
	defer release()
	if !l.Archived {
		return errors.New("archive the temporary presentation before cleanup")
	}
	pair, err := l.scratch()
	if err != nil {
		return err
	}
	if err := l.root.CheckEntries(".", sourceName, review.ReviewPath(sourceName, l.DocumentID, false), metaName, lockName); err != nil {
		return fmt.Errorf("unexpected entries in temporary storage; keeping the session: %w", err)
	}
	if err := pair.remove(); err != nil {
		return err
	}
	if err := l.meta.Remove(); err != nil {
		return err
	}
	return l.discard()
}
