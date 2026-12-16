package review

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
)

const ProjectReviewDir = ".doct/reviews"

func reviewStem(source, id string, project bool) string {
	if !project {
		return source
	}
	return fmt.Sprintf("%s/%x", ProjectReviewDir, sha256.Sum256([]byte(id)))
}

// ReviewPath and JournalPath also address the two candidates during an
// explicit move. The project key is independent of source bytes and path.
func ReviewPath(source, id string, project bool) string {
	return reviewStem(source, id, project) + sidecarSuffix
}

func JournalPath(source, id string, project bool) string {
	return reviewStem(source, id, project) + intentSuffix
}

var (
	// ErrBusy means both optimistic reads raced a change. No snapshot
	// was verified. Only a fresh authorized read can resolve the binding.
	ErrBusy = errors.New("workspace review is changing; retry the read")

	errWrongReview   = errors.New("review does not match the configured document ID")
	errMissingReview = errors.New("configured review missing; restore it or migrate the initialized review to the configured storage")
)

// Store is one immutable binding to an explicitly selected document. The
// project owns the root, validates the manifest and narrows the caller's
// scope before constructing a Store. No operation here initializes a review.
type Store struct {
	root            *boundfs.Root
	source, id      string
	stem, alternate string
	validate        func() error
	lockContext     context.Context
	bindingLost     func(time.Time, string)
}

func NewStore(root *boundfs.Root, source, id string, project bool, validate func() error) (*Store, error) {
	if id == "" {
		return nil, errWrongReview
	}
	if validate != nil {
		if err := validate(); err != nil {
			return nil, err
		}
	}
	if err := root.Dir(path.Dir(source), false); err != nil {
		return nil, err
	}
	if err := root.Dir(ProjectReviewDir, false); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if project {
			return nil, errMissingReview
		}
	}
	return &Store{
		root: root, source: source, id: id, validate: validate, lockContext: context.Background(),
		stem: reviewStem(source, id, project), alternate: reviewStem(source, id, !project),
	}, nil
}

func (s *Store) Path() string       { return s.source }
func (s *Store) DocumentID() string { return s.id }

// WithLockContext scopes lock acquisition to a single request. Neither the
// shared binding nor an already locked publication is canceled by a timeout.
func (s Store) WithLockContext(ctx context.Context) *Store {
	s.lockContext = ctx
	return &s
}

// Even identical copies require an explicit move to finish publication.
// Never consult the alternate's contents or attempt recovery there.
func (s *Store) ready() error {
	if s.validate != nil {
		if err := s.validate(); err != nil {
			return err
		}
	}
	if err := s.root.Absent(s.alternate + sidecarSuffix); err != nil {
		return fmt.Errorf("conflicting review location; reconcile or finish migration: %w", err)
	}
	if err := s.root.Absent(s.alternate + intentSuffix); err != nil {
		return fmt.Errorf("check the pending operation in the other storage location: %w", err)
	}
	return nil
}

func (s *Store) uninterrupted() error {
	return CheckPending(s.root, s.stem)
}

func readReview(root *boundfs.Root, name string) (File, diskFile, error) {
	original, err := root.Read(name, MaxSharedBytes)
	if errors.Is(err, os.ErrNotExist) {
		return File{}, diskFile{}, errMissingReview
	}
	if err != nil {
		return File{}, diskFile{}, err
	}
	file, err := DecodeShared(original.Data)
	if err != nil {
		return File{}, diskFile{}, fmt.Errorf("invalid workspace review: %w", err)
	}
	return file, boundFile(name, original), nil
}

func readSource(root *boundfs.Root, name string) (diskFile, error) {
	source, err := root.Read(name, MaxSharedBytes)
	if err != nil {
		return diskFile{}, err
	}
	if !utf8.Valid(source.Data) {
		return diskFile{}, errors.New("workspace source is not valid UTF-8")
	}
	return boundFile(name, source), nil
}

// AdjacentID is for manifest creation only, when the owner explicitly
// supplied a source name but the ID is not known yet.
func AdjacentID(root *boundfs.Root, source string) (string, error) {
	file, original, err := readReview(root, source+sidecarSuffix)
	if errors.Is(err, errMissingReview) {
		return "", errors.New("no adjacent review; initialize this document with doct init before adding it")
	}
	if err != nil {
		return "", err
	}
	s, err := NewStore(root, source, file.DocumentID, false, nil)
	if err != nil {
		return "", err
	}
	doc, err := readSource(root, source)
	if err != nil {
		return "", err
	}
	if err := file.ValidateSource(source, doc.data); err != nil {
		return "", err
	}
	if err := s.ready(); err != nil {
		return "", err
	}
	if err := s.uninterrupted(); err != nil {
		return "", err
	}
	if err := doc.bound.CheckIdentity(); err != nil {
		return "", err
	}
	if err := original.check(); err != nil {
		return "", err
	}
	return file.DocumentID, nil
}

func (s *Store) currentReview() (File, diskFile, error) {
	if err := s.ready(); err != nil {
		return File{}, diskFile{}, err
	}
	file, review, err := readReview(s.root, s.stem+sidecarSuffix)
	if err != nil {
		return File{}, diskFile{}, err
	}
	if file.DocumentID != s.id {
		return File{}, diskFile{}, errWrongReview
	}
	return file, review, nil
}

func (s *Store) load() (writeSet, File, error) {
	file, review, err := s.currentReview()
	if err != nil {
		return writeSet{}, File{}, err
	}
	source, err := readSource(s.root, s.source)
	if err != nil {
		return writeSet{}, File{}, err
	}
	return writeSet{store: s, source: source, review: review}, file, nil
}

func (s *Store) marker() (diskFile, error) {
	name := s.stem + intentSuffix
	marker, err := s.root.Read(name, MaxSharedBytes)
	if err != nil {
		return diskFile{}, err
	}
	return boundFile(name, marker), nil
}

// Check revalidates a binding before disclosing a rendered view or event.
// The review must still be readable with the same ID. An ordinary editor
// save can change the source without changing that binding. Reauthorize
// before each attempt, including when the first read raced a publication.
func (s *Store) Check(authorized func() bool) error {
	for range 2 {
		if authorized != nil && !authorized() {
			return ErrDenied
		}
		if err := s.check(); !s.snapshotChanged(err) {
			return err
		}
	}
	return ErrBusy
}

// Reacquire once after a save or publication. Never wait for a writer,
// retry a write or adopt a changed policy.
func (s *Store) snapshotChanged(err error) bool {
	if err == nil {
		return false
	}
	if boundfs.Modified(err, s.source) || boundfs.Replaced(err, s.source) || boundfs.Replaced(err, s.stem+sidecarSuffix) {
		return true
	}
	// Either store can clear and restage a journal. Only the single-file
	// writer creates it empty, writes it and sets its mode in place. Probe
	// the selected name without opening it; both read paths reauthorize
	// before reopening and validating the whole binding from scratch.
	journal := s.stem + intentSuffix
	changed := boundfs.Disappeared(err, journal) || boundfs.Replaced(err, journal) ||
		s.stem == s.source && boundfs.Initializing(err, journal)
	return changed && s.root.RegularOrAbsent(journal, MaxSharedBytes)
}

func (s *Store) check() error {
	file, review, err := s.currentReview()
	if err != nil {
		return err
	}
	if file.Version >= 5 {
		doc, err := readSource(s.root, s.source)
		if err != nil {
			return err
		}
		if err := file.ValidateSource(s.source, doc.data); err != nil {
			return err
		}
		if err := doc.bound.CheckIdentity(); err != nil {
			return err
		}
	} else if err := s.root.CheckFile(s.source, MaxSharedBytes); err != nil {
		return err
	}
	return s.checkRead(review)
}

func (s *Store) checkRead(review diskFile) error {
	err := s.root.CheckFile(s.stem+intentSuffix, MaxSharedBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := review.bound.CheckIdentity(); err != nil {
		return err
	}
	return s.ready()
}

// Read allows inspecting an interrupted acceptance at the selected location
// so a reviewer can obtain the current guard and revision for recovery.
func (s *Store) Read(check func(string) error) (document.Snapshot, File, error) {
	source, file, err := s.ReadWithAssets(check, nil)
	return source.Snapshot, file, err
}

// ReadWithAssets shares a single source index with the caller's projection.
func (s *Store) ReadWithAssets(check func(string) error, images asset.Set) (Source, File, error) {
	for attempt := range 2 {
		// Reauthorize before reopening either file as well as against the
		// actual ID on the fresh snapshot.
		if attempt != 0 && check != nil {
			if err := check(s.id); err != nil {
				return Source{}, File{}, err
			}
		}
		doc, file, err := s.read(check, images)
		if !s.snapshotChanged(err) {
			return doc, file, err
		}
	}
	return Source{}, File{}, ErrBusy
}

func (s *Store) read(check func(string) error, images asset.Set) (Source, File, error) {
	w, file, err := s.load()
	if err != nil {
		return Source{}, File{}, err
	}
	if check != nil {
		if err := check(file.DocumentID); err != nil {
			return Source{}, File{}, err
		}
	}
	source := Source{Snapshot: w.snapshot(), images: images}
	if err := source.validate(&file); err != nil {
		return Source{}, File{}, err
	}
	if err := w.source.bound.CheckIdentity(); err != nil {
		return Source{}, File{}, err
	}
	if err := s.checkRead(w.review); err != nil {
		return Source{}, File{}, err
	}
	return source, file, nil
}

// WithBindingLoss reports a lost binding under the write lock. Reopening
// the files after rejection can miss a replacement followed by restoration.
// Only the configured ID is reported, never another review's identity.
func (s Store) WithBindingLoss(report func(time.Time, string)) *Store {
	s.bindingLost = report
	return &s
}

func (s *Store) loadForWrite() (writeSet, File, error) {
	started := time.Now()
	w, file, err := s.load()
	if err != nil && s.bindingLost != nil && !errors.Is(err, ErrBusy) && !s.snapshotChanged(err) {
		s.bindingLost(started, s.id)
	}
	return w, file, err
}

// UpdateChecked serializes with moves, acceptances and adjacent writers. fn
// receives the current exact source, not a path to reopen outside the root.
func (s *Store) UpdateChecked(check func(string) error, fn func(document.Snapshot, *File) (bool, error)) error {
	return s.UpdateWithAssets(check, nil, func(source *Source, file *File) (bool, error) {
		return fn(source.Snapshot, file)
	})
}

// UpdateWithAssets supplies the same checked source index for selection and
// publication. Only the caller can grant access to an image snapshot.
func (s *Store) UpdateWithAssets(check func(string) error, images asset.Set, fn func(*Source, *File) (bool, error)) error {
	unlock, err := s.root.LockContext(s.lockContext, path.Dir(s.source), path.Dir(s.stem))
	if err != nil {
		return err
	}
	defer unlock()
	w, file, err := s.loadForWrite()
	if err != nil {
		return err
	}
	if err := s.uninterrupted(); err != nil {
		return err
	}
	return w.update(file, check, images, fn)
}

// AcceptChecked holds the same lock set across both replacements, including
// when the review and its journal live outside the Markdown directory.
func (s *Store) AcceptChecked(id, revision, guard string, check func(string) error) (AcceptedEdit, error) {
	unlock, err := s.root.LockContext(s.lockContext, path.Dir(s.source), path.Dir(s.stem))
	if err != nil {
		return AcceptedEdit{}, err
	}
	defer unlock()
	w, file, err := s.loadForWrite()
	if err != nil {
		return AcceptedEdit{}, err
	}
	tx := acceptance{writeSet: w}
	edit, err := tx.accept(file, id, revision, guard, check)
	if err != nil {
		return AcceptedEdit{}, err
	}
	// A decision already committed to source must be recorded even when
	// its caller has since lost permission to see the result.
	if check != nil {
		if err := check(edit.File.DocumentID); err != nil {
			return AcceptedEdit{}, err
		}
	}
	return edit, nil
}
