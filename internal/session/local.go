// Package session shares document and review operations across doct clients.
package session

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// LocalApply errors matching these sentinels are safe to report to a remote
// caller. Other errors may contain private filesystem paths.
var (
	ErrStale   = errors.New("stale revision")
	ErrInvalid = errors.New("invalid action")
	ErrDenied  = review.ErrDenied
)

type Thread struct {
	review.Thread
	Location anchor.Location  `json:"location"`
	Controls []review.Control `json:"controls"`
}

// ThreadFilter matches all threads when all fields are empty.
type ThreadFilter struct {
	ID, Status, Inbox string
}

func (f ThreadFilter) matches(t *review.Thread) bool {
	return (f.ID == "" || f.ID == t.ID) && (f.Status == "" || f.Status == t.Status) &&
		(f.Inbox == "" || t.InInbox(f.Inbox))
}

// Actor is the identity authenticated by a shared session, never a local
// display author or a credential.
type Actor struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Agent       bool   `json:"agent,omitempty"`
	SourceWrite bool   `json:"source_write,omitempty"`
}

type View struct {
	Path       string           `json:"path"`
	Instance   string           `json:"instance,omitempty"`
	Actor      *Actor           `json:"actor,omitempty"`
	Revision   string           `json:"revision"`
	DocumentID string           `json:"document_id"`
	Markdown   string           `json:"markdown"`
	HTML       string           `json:"html,omitempty"`
	Threads    []Thread         `json:"threads"`
	Trash      []review.Control `json:"trash,omitempty"`
}

type Action struct {
	Op          string  `json:"op"`
	ID          string  `json:"id,omitempty"`
	Instance    string  `json:"instance,omitempty"`
	Revision    string  `json:"revision,omitempty"`
	Quote       string  `json:"quote,omitempty"`
	Body        string  `json:"body,omitempty"`
	Author      string  `json:"author,omitempty"`
	Start       *int    `json:"start,omitempty"`
	Guard       string  `json:"guard,omitempty"`
	Undo        string  `json:"undo,omitempty"`
	Assignee    string  `json:"assignee,omitempty"`
	Replacement *string `json:"replacement,omitempty"`

	// A non-nil empty ID requires the review to be uninitialized.
	ExpectedDocumentID *string `json:"expected_document_id,omitempty"`
}

type Result struct {
	DocumentID string  `json:"document_id"`
	Revision   string  `json:"revision"`
	Thread     *Thread `json:"thread,omitempty"`
}

// ProjectThread presents a visible discussion with the caller's controls.
// Placement is independent of whether the reviewer suppressed the mark.
func ProjectThread(p review.Projection, t *review.Thread, source []byte, revision string) Thread {
	return Thread{
		Thread:   *t,
		Location: t.Anchor.Locate(source, revision),
		Controls: p.Controls(t),
	}
}

// LocalView locates discussions against the exact source returned, without
// rendering the Markdown or initializing a missing review.
func LocalView(path string) (View, error) {
	return LocalViewAs(path, review.Access{})
}

// LocalViewAs projects a local review for a server or tool's fixed authority.
func LocalViewAs(path string, access review.Access) (View, error) {
	return LocalThreadsAs(path, ThreadFilter{}, access)
}

// LocalThreadsAs selects threads before computing placement and controls.
func LocalThreadsAs(path string, filter ThreadFilter, access review.Access) (View, error) {
	s, err := readLocalSnapshot(path)
	if err != nil {
		return View{}, err
	}
	if err := checkAccess(access, s.file.DocumentID); err != nil {
		return View{}, err
	}
	return s.view(filter, access), nil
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

func (s *localSnapshot) view(filter ThreadFilter, access review.Access) View {
	doc, file := s.doc, &s.file
	p := file.Project(access)
	v := View{
		Path:       filepath.Base(doc.Path),
		Revision:   s.revision,
		DocumentID: file.DocumentID,
		Markdown:   string(doc.Markdown),
		Threads:    []Thread{},
		Trash:      p.Trash(),
	}
	if filter == (ThreadFilter{}) {
		v.Threads = make([]Thread, 0, len(file.Threads))
	}
	for i := range file.Threads {
		t := &file.Threads[i]
		// On a changed revision each placement can scan all of Markdown.
		if !t.Hidden() && filter.matches(t) {
			v.Threads = append(v.Threads, ProjectThread(p, t, doc.Markdown, v.Revision))
		}
	}
	return v
}

// LocalApply applies a mutation to the latest review. A local caller may omit
// the revision guard; the store still checks for edits before publication.
func LocalApply(path string, a Action) (Result, error) {
	return LocalApplyAs(path, a, review.Access{})
}

// LocalApplyAs takes authority separately from the untrusted action. A
// protected contribution is attributed to the account, not a display name.
func LocalApplyAs(path string, a Action, access review.Access) (Result, error) {
	if !Allowed(access, a.Op) {
		if !access.Agent && access.Role == "" {
			return Result{}, fmt.Errorf("%w: unknown operation %q", ErrInvalid, a.Op)
		}
		return Result{}, ErrDenied
	}
	if access.Role != "" && access.Role != "open" && a.authored() {
		a.Author = access.Name
	}
	if err := a.checkGuards(); err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	check := func(documentID string) error {
		if err := checkAccess(access, documentID); err != nil {
			return err
		}
		if a.ExpectedDocumentID != nil && *a.ExpectedDocumentID != documentID {
			return fmt.Errorf("%w: review changed; reload the document", ErrStale)
		}
		return nil
	}

	if a.Op == "accept" {
		edit, err := review.AcceptChecked(path, a.ID, a.Revision, a.Guard, check)
		if err != nil {
			return Result{}, updateError(err)
		}
		return result(edit.File, edit.Thread, access, edit.Markdown, edit.Revision), nil
	}
	doc, err := document.Read(path)
	if err != nil {
		return Result{}, err
	}
	revision := doc.Revision()
	var updated *review.File
	var changed *review.Thread
	err = review.UpdateChecked(doc, check, func(file *review.File) (bool, error) {
		// Do not disclose even revision or selection errors before checking
		// the actual locked review against a remote agent's document grant.
		if a.Revision != "" && a.Revision != revision {
			return false, fmt.Errorf("%w: current Markdown revision is %s", ErrStale, revision)
		}
		t, write, err := a.change(file, doc.Markdown, revision, access)
		if err != nil {
			if errors.Is(err, review.ErrStale) || errors.Is(err, review.ErrDenied) {
				return false, err
			}
			return false, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if a.PostsMessage() && (access.Agent || len(access.Key) != 0) {
			file.Stamp(t, access)
		}
		updated, changed = file, t
		return write, nil
	})
	if err != nil {
		return Result{}, updateError(err)
	}
	return result(updated, changed, access, doc.Markdown, revision), nil
}

func updateError(err error) error {
	switch {
	case errors.Is(err, ErrAccess):
		return ErrAccess
	case errors.Is(err, review.ErrRevisionChanged):
		// The store wraps this with the local path; expose only the cause.
		return fmt.Errorf("%w: %w", ErrStale, review.ErrRevisionChanged)
	case errors.Is(err, review.ErrStale):
		return fmt.Errorf("%w: %w", ErrStale, err)
	case errors.Is(err, review.ErrDenied):
		return ErrDenied
	}
	return err
}

func result(file *review.File, changed *review.Thread, access review.Access, source []byte, revision string) Result {
	r := Result{DocumentID: file.DocumentID, Revision: revision}
	if changed != nil {
		t := ProjectThread(file.Project(access), changed, source, revision)
		r.Thread = &t
	}
	return r
}

// PostsMessage reports whether this action creates a comment or reply.
func (a Action) PostsMessage() bool {
	return a.Op == "comment" || a.Op == "reply"
}

// Managed reports whether this operation requires a discussion target guard.
func (a Action) Managed() bool {
	switch a.Op {
	case "edit", "delete", "delete-thread", "unhighlight", "undo", "purge":
		return true
	}
	return false
}

func (a Action) checkGuards() error {
	if a.Collaboration() {
		return a.checkCollaboration()
	}
	if a.Assignee != "" || a.Replacement != nil {
		return fmt.Errorf("%s does not take an assignee or replacement", a.Op)
	}
	if a.ExpectedDocumentID != nil && !a.PostsMessage() {
		return fmt.Errorf("%s does not take expected_document_id", a.Op)
	}
	if !a.Managed() {
		if a.Guard != "" || a.Undo != "" {
			return fmt.Errorf("%s does not take a guard or undo action", a.Op)
		}
		return nil
	}
	switch {
	case strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Guard) == "":
		return fmt.Errorf("%s requires a target ID and guard", a.Op)
	case a.Op == "undo" && strings.TrimSpace(a.Undo) == "":
		return errors.New("undo requires an action ID")
	case a.Op != "undo" && a.Undo != "":
		return fmt.Errorf("%s does not take an undo action", a.Op)
	case a.Op == "edit" && strings.TrimSpace(a.Body) == "":
		return errors.New("edit requires a nonblank body")
	case a.Op != "edit" && a.Body != "":
		return fmt.Errorf("%s does not take a body", a.Op)
	case a.Author != "" || a.Quote != "" || a.Start != nil:
		return fmt.Errorf("%s does not take an author or selection", a.Op)
	}
	return nil
}

// The model validates the actual ID, author and message text.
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
	message := a.PostsMessage()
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

func (a Action) change(file *review.File, source []byte, revision string, access review.Access) (*review.Thread, bool, error) {
	if a.Collaboration() {
		return a.collaborate(file, source, revision, access)
	}
	if a.Managed() {
		t, err := file.Manage(a.Op, a.ID, a.Guard, a.Undo, a.Body, access)
		return t, true, err
	}
	selection, err := a.prepare(source, revision)
	if err != nil {
		return nil, false, err
	}
	switch a.Op {
	case "init":
		return nil, true, nil
	case "highlight", "comment":
		t, err := file.Add(selection, a.Author, a.Body)
		return t, true, err
	}
	t, err := file.Find(a.ID)
	if err != nil {
		return nil, false, err
	}
	switch a.Op {
	case "reply":
		err = t.Reply(a.Author, a.Body)
	case "resolve", "reopen":
		t.SetResolved(a.Op == "resolve")
	case "reattach":
		err = file.Reattach(t, selection)
	}
	return t, true, err
}
