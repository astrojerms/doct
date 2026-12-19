package review

import (
	"errors"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
)

// Source shares an immutable document and its caller's admitted images across
// evidence checks, selection and projection within one store operation.
type Source struct {
	document.Snapshot
	images    asset.Set
	revision  string
	index     *artifact.Index
	questions question.Inventory
}

func NewSource(snapshot document.Snapshot, images asset.Set) Source {
	return Source{Snapshot: snapshot, images: images}
}

// WithImages shares the source-only evidence but not the image-dependent index.
func (s Source) WithImages(images asset.Set) Source {
	s.images, s.index = images, nil
	return s
}

func (s *Source) Questions() question.Inventory {
	if s.questions.QuestionScan == "" {
		s.questions = question.Scan(s.Path, s.Markdown)
	}
	return s.questions
}

func (s *Source) Revision() string {
	if s.revision == "" {
		s.revision = s.Snapshot.Revision()
	}
	return s.revision
}

func (s *Source) Artifacts() *artifact.Index {
	if s.index == nil {
		s.index = artifact.Build(s.Path, s.Markdown, s.images)
	}
	return s.index
}

// ValidateSource supplements structural validation of a decoded review when
// the source is available. Never open a path from the review or infer a grant.
func (f *File) ValidateSource(path string, data []byte) error {
	s := NewSource(document.Snapshot{Path: path, Markdown: data}, nil)
	return s.Validate(f)
}

// ValidateAddressRanges supplements structural validation without rebuilding
// the discussion's index. The same source can check several sync inputs.
func (s *Source) ValidateAddressRanges(t *Thread) error {
	for i := range t.Messages {
		if a := t.Messages[i].Address; a != nil && a.Start != nil {
			if err := a.checkLink(s.Revision(), s.Markdown); err != nil {
				return err
			}
		}
	}
	return nil
}

// Validate checks original evidence against this snapshot. The caller
// separately validates the file structure, including retained history.
func (s *Source) Validate(f *File) error {
	if f.Version < 5 {
		return nil
	}
	if err := s.ValidateAnswers(f); err != nil {
		return err
	}
	// Only the reviewed revision can contradict original evidence. On a
	// later one, even a missing or ambiguous match is just a placement.
	check := func(t *Thread) error {
		if !t.Target.IsZero() && t.Anchor.Revision == s.Revision() {
			if err := s.Artifacts().ValidateOriginal(t.Target, t.Anchor); err != nil {
				// A retained selection must not leak into a diagnostic.
				return errors.New("invalid review: artifact selection does not match original source")
			}
		}
		if f.Version >= 7 {
			return s.ValidateAddressRanges(t)
		}
		return nil
	}
	for i := range f.Threads {
		if err := check(&f.Threads[i]); err != nil {
			return err
		}
	}
	for i := range f.History {
		if saved := f.History[i].Saved; saved != nil {
			if err := check(saved); err != nil {
				return err
			}
		}
	}
	return nil
}
