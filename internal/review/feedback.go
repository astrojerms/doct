package review

import (
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
)

// FeedbackSnapshot binds a projection to the files it was read from.
type FeedbackSnapshot struct {
	files writeSet
}

// ObserveFeedback projects a local read before the final snapshot checks, so a
// publication (including a withdrawal) during projection invalidates the result.
// As in Read, project may run twice. Only use the last result on success.
func (s *Store) ObserveFeedback(project func(document.Snapshot, *File) error) (*FeedbackSnapshot, error) {
	return s.ObserveFeedbackWithAssets(nil, func(source *Source, file *File) error {
		return project(source.Snapshot, file)
	})
}

// ObserveFeedbackWithAssets shares the validated inventory with projection.
func (s *Store) ObserveFeedbackWithAssets(images asset.Set, project func(*Source, *File) error) (*FeedbackSnapshot, error) {
	for range 2 {
		w, file, err := s.load()
		if err == nil {
			source := Source{Snapshot: w.snapshot(), images: images}
			if err := source.validate(&file); err != nil {
				return nil, err
			}
			result := project(&source, &file)
			if err = w.source.bound.CheckIdentity(); err == nil {
				err = s.checkRead(w.review)
			}
			if err == nil {
				return &FeedbackSnapshot{files: w}, result
			}
		}
		if !s.snapshotChanged(err) {
			return nil, err
		}
	}
	return nil, ErrBusy
}

// Current reauthorizes the next record of a stream after a possibly blocking
// write. Publications replace the sidecar. Check readability and the same
// identities (including change times) as a fresh projection, without copying
// the entire history per event. On any change or error, require a fresh read.
func (f *FeedbackSnapshot) Current() bool {
	w := &f.files
	s := w.store
	return s.ready() == nil &&
		s.root.CheckFile(w.source.name, MaxSharedBytes) == nil &&
		s.root.CheckFile(w.review.name, MaxSharedBytes) == nil &&
		w.source.bound.CheckIdentity() == nil && s.checkRead(w.review) == nil
}

// Unchanged compares exact bytes through the checked descriptors. This rechecks access
// even on an idle wait, without allocating, decoding and validating another
// whole review. A failed comparison requires a fresh authorized snapshot.
func (f *FeedbackSnapshot) Unchanged() (bool, error) {
	w := &f.files
	s := w.store
	if err := s.ready(); err != nil {
		return false, err
	}
	if w.source.bound.Check() != nil || w.review.bound.Check() != nil {
		return false, nil
	}
	err := s.checkRead(w.review)
	if s.snapshotChanged(err) {
		return false, nil
	}
	return err == nil, err
}
