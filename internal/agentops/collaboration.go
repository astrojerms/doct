package agentops

import (
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type SuggestionResult struct {
	Suggestion review.Suggestion `json:"suggestion"`
	Diff       string            `json:"diff"`
}

func inbox(path, name string, access review.Access) (ReviewResult, error) {
	if !review.ValidHandle(name) {
		return ReviewResult{}, errors.New("inbox requires a valid handle")
	}
	doc, err := document.Read(path)
	if err != nil {
		return ReviewResult{}, err
	}
	file, err := review.Load(path)
	if err != nil {
		return ReviewResult{}, err
	}
	matches := review.Inbox(file.Threads, name)
	revision := doc.Revision()
	threads := make([]session.Thread, len(matches))
	p := file.Project(access)
	for i := range matches {
		threads[i] = session.ProjectThread(p, &matches[i], doc.Markdown, revision)
	}
	return ReviewResult{Path: path, Revision: revision, DocumentID: file.DocumentID, Threads: threads}, nil
}

func update(path string, q Request) (any, error) {
	if q.Op == "accept" {
		// Accept owns source validation and both publications under one lock.
		s, err := review.Accept(path, q.ID, q.Revision)
		if err != nil {
			return nil, err
		}
		return SuggestionResult{Suggestion: s, Diff: s.Diff()}, nil
	}
	if q.Op == "assign" && !review.ValidHandle(q.Assignee) {
		return nil, errors.New("assign requires a valid handle")
	}
	doc, err := document.Read(path)
	if err != nil {
		return nil, err
	}
	revision := doc.Revision()
	if q.Revision != "" && q.Revision != revision {
		return nil, fmt.Errorf("%w: current Markdown revision is %s", session.ErrStale, revision)
	}
	var suggestion *review.Suggestion
	var assigned *review.Thread
	var updated *review.File
	err = review.Update(doc, func(file *review.File) error {
		if q.Op == "reject" {
			_, s, err := file.Suggestion(q.ID)
			if err != nil {
				return err
			}
			suggestion = s
			return s.Reject()
		}
		t, err := file.Find(q.ID)
		if err != nil {
			return err
		}
		if q.Op == "suggest" {
			// A relocated thread retains its original anchor. The proposal must
			// instead pin the exact bytes and revision being reviewed now.
			loc := t.Anchor.Locate(doc.Markdown, revision)
			if loc.State != "attached" {
				return fmt.Errorf("thread is %s; reattach before suggesting an edit", loc.State)
			}
			a, err := anchor.Select(doc.Markdown, revision, t.Anchor.Quote, loc.Start)
			if err != nil {
				return err
			}
			suggestion, err = t.Suggest(a, q.Author, q.Replacement)
			return err
		}
		updated, assigned = file, t
		if q.Op == "unassign" {
			return t.Assign("")
		}
		return t.Assign(q.Assignee)
	})
	if err != nil {
		return nil, err
	}
	if suggestion != nil {
		return SuggestionResult{Suggestion: *suggestion, Diff: suggestion.Diff()}, nil
	}
	thread := session.ProjectThread(updated.Project(q.Access), assigned, doc.Markdown, revision)
	return detail(path, session.Result{Revision: revision, DocumentID: updated.DocumentID, Thread: &thread}), nil
}
