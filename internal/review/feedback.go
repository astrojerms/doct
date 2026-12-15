package review

import "github.com/astrojerms/doct/internal/document"

// ObserveFeedback projects a local read before the final snapshot checks, so a
// publication (including a withdrawal) during projection invalidates the result.
// As in Read, project may run twice. Only use the last result on success.
// The returned probe is for waiting, never for disclosing an earlier result.
func (s *Store) ObserveFeedback(project func(document.Snapshot, *File) error) (unchanged func() (bool, error), err error) {
	for range 2 {
		w, file, err := s.load()
		if err == nil {
			result := project(w.snapshot(), &file)
			if err = w.source.bound.CheckIdentity(); err == nil {
				err = s.checkRead(w.review)
			}
			if err == nil {
				return w.feedbackUnchanged, result
			}
		}
		if !s.snapshotChanged(err) {
			return nil, err
		}
	}
	return nil, ErrBusy
}

// Compare exact bytes through the checked descriptors. This rechecks access
// even on an idle wait, without allocating, decoding and validating another
// whole review. A failed comparison requires a fresh authorized snapshot.
func (w *writeSet) feedbackUnchanged() (bool, error) {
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
