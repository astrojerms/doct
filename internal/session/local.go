// Package session shares document and review operations across doct clients.
package session

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// LocalApply errors matching these sentinels are safe to report to a remote
// caller. Other errors may contain private filesystem paths.
var (
	ErrStale   = errors.New("stale revision")
	ErrInvalid = errors.New("invalid action")
)

type Thread struct {
	review.Thread
	Location anchor.Location `json:"location"`
}

// ThreadFilter matches all threads when both fields are empty.
type ThreadFilter struct {
	ID, Status string
}

func (f ThreadFilter) matches(t *review.Thread) bool {
	return (f.ID == "" || f.ID == t.ID) && (f.Status == "" || f.Status == t.Status)
}

// Actor is the identity authenticated by a shared session, never a local
// display author or a credential.
type Actor struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type View struct {
	Path       string   `json:"path"`
	Instance   string   `json:"instance,omitempty"`
	Actor      *Actor   `json:"actor,omitempty"`
	Revision   string   `json:"revision"`
	DocumentID string   `json:"document_id"`
	Markdown   string   `json:"markdown"`
	HTML       string   `json:"html,omitempty"`
	Threads    []Thread `json:"threads"`
}

type Action struct {
	Op       string `json:"op"`
	ID       string `json:"id,omitempty"`
	Instance string `json:"instance,omitempty"`
	Revision string `json:"revision,omitempty"`
	Quote    string `json:"quote,omitempty"`
	Body     string `json:"body,omitempty"`
	Author   string `json:"author,omitempty"`
	Start    *int   `json:"start,omitempty"`
}

type Result struct {
	DocumentID string  `json:"document_id"`
	Revision   string  `json:"revision"`
	Thread     *Thread `json:"thread,omitempty"`
}

func locate(t *review.Thread, source []byte, revision string) Thread {
	return Thread{Thread: *t, Location: t.Anchor.Locate(source, revision)}
}

// LocalView locates discussions against the exact source returned, without
// rendering the Markdown or initializing a missing review.
func LocalView(path string) (View, error) {
	return localView(path, ThreadFilter{})
}

func localView(path string, filter ThreadFilter) (View, error) {
	s, err := readLocalSnapshot(path)
	if err != nil {
		return View{}, err
	}
	return s.view(filter), nil
}

type localSnapshot struct {
	doc      document.Snapshot
	revision string
	file     review.File
}

func readLocalSnapshot(path string) (localSnapshot, error) {
	doc, err := document.Read(path)
	if err != nil {
		return localSnapshot{}, err
	}
	file, err := review.Load(path)
	if err != nil {
		return localSnapshot{}, err
	}
	return localSnapshot{doc, doc.Revision(), file}, nil
}

func (s localSnapshot) view(filter ThreadFilter) View {
	doc, file := s.doc, s.file
	v := View{
		Path:       filepath.Base(doc.Path),
		Revision:   s.revision,
		DocumentID: file.DocumentID,
		Markdown:   string(doc.Markdown),
		Threads:    []Thread{},
	}
	if filter == (ThreadFilter{}) {
		v.Threads = make([]Thread, 0, len(file.Threads))
	}
	for i := range file.Threads {
		t := &file.Threads[i]
		// On a changed revision each placement can scan all of Markdown.
		if filter.matches(t) {
			v.Threads = append(v.Threads, locate(t, doc.Markdown, v.Revision))
		}
	}
	return v
}

// LocalApply applies a mutation to the latest review. A local caller may omit
// the revision guard; the store still checks for edits before publication.
func LocalApply(path string, a Action) (Result, error) {
	doc, err := document.Read(path)
	if err != nil {
		return Result{}, err
	}
	r := Result{Revision: doc.Revision()}
	if a.Revision != "" && a.Revision != r.Revision {
		return Result{}, fmt.Errorf("%w: current Markdown revision is %s", ErrStale, r.Revision)
	}
	selection, err := a.prepare(doc.Markdown, r.Revision)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	var changed *review.Thread
	err = review.Update(doc, func(file *review.File) error {
		t, err := a.change(file, selection)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		r.DocumentID, changed = file.DocumentID, t
		return nil
	})
	if errors.Is(err, review.ErrRevisionChanged) {
		// The store wraps this with the local path; expose only the cause.
		return Result{}, fmt.Errorf("%w: %w", ErrStale, review.ErrRevisionChanged)
	}
	if err != nil {
		return Result{}, err
	}
	if changed != nil {
		t := locate(changed, doc.Markdown, r.Revision)
		r.Thread = &t
	}
	return r, nil
}

// Check operation-specific fields before taking the review lock. The model
// validates the actual ID, author and message text when applying the change.
func (a Action) prepare(source []byte, revision string) (anchor.Anchor, error) {
	switch a.Op {
	case "init", "highlight", "comment":
		if a.ID != "" {
			return anchor.Anchor{}, fmt.Errorf("%s does not take a thread ID", a.Op)
		}
	case "reply", "resolve", "reopen", "reattach":
	default:
		return anchor.Anchor{}, fmt.Errorf("unknown operation %q", a.Op)
	}
	message := a.Op == "comment" || a.Op == "reply"
	switch {
	case message && a.Body == "":
		// Add would otherwise treat an empty comment as a highlight.
		return anchor.Anchor{}, fmt.Errorf("%s requires a body", a.Op)
	case !message && a.Body != "":
		return anchor.Anchor{}, fmt.Errorf("%s does not take a body", a.Op)
	case !message && a.Op != "highlight" && a.Author != "":
		return anchor.Anchor{}, fmt.Errorf("%s does not take an author", a.Op)
	}
	if a.Op == "highlight" || a.Op == "comment" || a.Op == "reattach" {
		return anchor.Select(source, revision, a.Quote, a.Start)
	}
	if a.Quote != "" || a.Start != nil {
		return anchor.Anchor{}, fmt.Errorf("%s does not take a selection", a.Op)
	}
	return anchor.Anchor{}, nil
}

func (a Action) change(file *review.File, selection anchor.Anchor) (*review.Thread, error) {
	switch a.Op {
	case "init":
		return nil, nil
	case "highlight", "comment":
		return file.Add(selection, a.Author, a.Body)
	}
	t, err := file.Find(a.ID)
	if err != nil {
		return nil, err
	}
	switch a.Op {
	case "reply":
		err = t.Reply(a.Author, a.Body)
	case "resolve", "reopen":
		t.SetResolved(a.Op == "resolve")
	case "reattach":
		err = t.Reattach(selection)
	}
	return t, err
}
