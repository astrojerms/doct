// Package session shares document and review operations across doct clients.
package session

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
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
	Location        anchor.Location  `json:"location"`
	CurrentQuote    string           `json:"current_quote,omitempty"`
	Controls        []review.Control `json:"controls"`
	AnswerSelection *AnswerSelection `json:"answer_selection,omitempty"`

	// Derived from the visible thread and current revision, never stored:
	// the state of each address message and the addresses naming each
	// message or suggestion ID, in thread order.
	AddressState map[string]string   `json:"address_state,omitempty"`
	AddressedBy  map[string][]string `json:"addressed_by,omitempty"`
}

// ThreadFilter matches all threads when all fields are empty. SourceOnly
// skips discussion projection without skipping review identity checks.
type ThreadFilter struct {
	ID, Status, Inbox string
	SourceOnly        bool
}

func (f ThreadFilter) matches(t *review.Thread) bool {
	return !f.SourceOnly && (f.ID == "" || f.ID == t.ID) && (f.Status == "" || f.Status == t.Status) &&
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
	Path         string              `json:"path"`
	Instance     string              `json:"instance,omitempty"`
	Actor        *Actor              `json:"actor,omitempty"`
	Presentation *Presentation       `json:"presentation,omitempty"`
	Revision     string              `json:"revision"`
	DocumentID   string              `json:"document_id"`
	Markdown     string              `json:"markdown"`
	HTML         string              `json:"html,omitempty"`
	Artifacts    []artifact.Entry    `json:"artifacts,omitempty"`
	QuestionScan string              `json:"question_scan,omitempty"`
	Questions    []question.Question `json:"questions,omitzero"`
	Threads      []Thread            `json:"threads"`
	Trash        []review.Control    `json:"trash,omitempty"`

	// Work is set only on a listener's wire snapshot. Every reader derives
	// it from the threads it validated with Work(v) instead of trusting it.
	Work []WorkGroup `json:"work,omitzero"`
}

type Action struct {
	Op          string          `json:"op"`
	ID          string          `json:"id,omitempty"`
	Instance    string          `json:"instance,omitempty"`
	Revision    string          `json:"revision,omitempty"`
	Quote       string          `json:"quote,omitempty"`
	Target      artifact.Target `json:"target,omitzero"`
	Body        string          `json:"body,omitempty"`
	Author      string          `json:"author,omitempty"`
	Start       *int            `json:"start,omitempty"`
	Guard       string          `json:"guard,omitempty"`
	Undo        string          `json:"undo,omitempty"`
	Assignee    string          `json:"assignee,omitempty"`
	Replacement *string         `json:"replacement,omitempty"`

	// Address evidence names the addressed message in thread ID and links
	// at most one same-thread suggestion or a Start/End range on Revision.
	MessageID    string `json:"message_id,omitempty"`
	SuggestionID string `json:"suggestion_id,omitempty"`
	End          *int   `json:"end,omitempty"`

	// A non-nil empty ID requires the review to be uninitialized.
	ExpectedDocumentID *string `json:"expected_document_id,omitempty"`

	// The listener sets this precondition for older clients, never from JSON.
	RequireAnswerFree bool `json:"-"`

	// Only explicit guarded reply entry points set this, never the wire.
	replyGuard string
}

type Result struct {
	DocumentID string  `json:"document_id"`
	Path       string  `json:"path,omitempty"`
	Instance   string  `json:"instance,omitempty"`
	Revision   string  `json:"revision"`
	Thread     *Thread `json:"thread,omitempty"`
}

// ProjectThread locates a visible thread independently of mark suppression.
// Share the validated file's answer slots and source across the projection.
func ProjectThread(p review.Projection, t *review.Thread, doc *review.Source, slots map[string]review.AnswerSlot) Thread {
	out := Thread{Thread: *t, Controls: p.Controls(t)}
	if t.Target.IsZero() {
		out.Location = t.Anchor.Locate(doc.Markdown, doc.Revision())
		if len(t.Messages) != 0 && t.Messages[0].Answer != nil {
			slot := slots[t.ID]
			out.AnswerSelection = SelectAnswer(doc, t, slot.Revision, slot.Start, out.Location)
		}
	} else {
		out.locateTarget(doc.Markdown, doc.Artifacts())
	}
	out.deriveEvidence(doc.Revision())
	return out
}

// deriveEvidence recomputes address states and links from the thread alone,
// so a client never relies on a listener's copy of either.
func (t *Thread) deriveEvidence(revision string) {
	t.AddressState = t.Thread.AddressStates(revision)
	t.AddressedBy = t.Thread.AddressedBy()
}

func (t *Thread) locateTarget(source []byte, index *artifact.Index) {
	t.Location = index.Locate(t.Target)
	t.CurrentQuote = artifact.CurrentQuote(source, t.Location)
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

// LocalViewWithAssets uses only the caller's admitted image snapshots.
func LocalViewWithAssets(path string, access review.Access, images asset.Set) (View, error) {
	return LocalThreadsWithAssets(path, ThreadFilter{}, access, images)
}

// LocalThreadsAs selects threads before computing placement and controls.
func LocalThreadsAs(path string, filter ThreadFilter, access review.Access) (View, error) {
	return LocalThreadsWithAssets(path, filter, access, nil)
}

// LocalThreadsWithAssets includes discovery even on a source-only read.
func LocalThreadsWithAssets(path string, filter ThreadFilter, access review.Access, images asset.Set) (View, error) {
	started := time.Now()
	s, err := readLocalSnapshot(path, images)
	if access.Observe != nil {
		access.Observe(started, s.file.DocumentID, err)
	}
	if err != nil {
		return View{}, err
	}
	if err := checkAccess(access, s.file.DocumentID); err != nil {
		return View{}, err
	}
	v := s.view(filter, access)
	if err := checkAccess(access, v.DocumentID); err != nil {
		return View{}, err
	}
	return v, nil
}

type localSnapshot struct {
	doc      review.Source
	revision string
	file     review.File
}

func readLocalSnapshot(path string, images asset.Set) (localSnapshot, error) {
	snapshot, err := document.Read(path)
	if err != nil {
		return localSnapshot{}, err
	}
	doc, file, err := review.LoadWithAssets(snapshot, images)
	if err != nil {
		return localSnapshot{}, err
	}
	doc.Path = filepath.Base(path)
	return localSnapshot{doc, doc.Revision(), file}, nil
}

func (s *localSnapshot) header() View {
	return View{Path: s.doc.Path, Revision: s.revision, DocumentID: s.file.DocumentID, Threads: []Thread{}}
}

func (s *localSnapshot) view(filter ThreadFilter, access review.Access) View {
	v := s.header()
	v.Markdown = string(s.doc.Markdown)
	v.Artifacts = s.doc.Artifacts().Entries()
	inventory := s.doc.Questions()
	v.QuestionScan, v.Questions = inventory.QuestionScan, inventory.Questions
	if filter.SourceOnly {
		return v
	}
	p := s.file.Project(access)
	slots := s.file.AnswerSlots()
	v.Threads = s.project(filter, func(t *review.Thread) Thread {
		return ProjectThread(p, t, &s.doc, slots)
	})
	v.Trash = p.Trash()
	return v
}

// Filter before projection: locating each changed anchor can scan the entire
// source. Catalog queries don't need controls or most placements at all.
func (s *localSnapshot) project(filter ThreadFilter, project func(*review.Thread) Thread) []Thread {
	out := []Thread{}
	if filter == (ThreadFilter{}) {
		out = make([]Thread, 0, len(s.file.Threads))
	}
	for i := range s.file.Threads {
		t := &s.file.Threads[i]
		if !t.Hidden() && filter.matches(t) {
			out = append(out, project(t))
		}
	}
	return out
}

// LocalApply applies a mutation to the latest review. A local caller may omit
// the revision guard; the store still checks for edits before publication.
func LocalApply(path string, a Action) (Result, error) {
	return LocalApplyAs(path, a, review.Access{})
}

// LocalGuardedReply is for direct file callers only. Ordinary replies,
// including those received over HTTP, still reject the guard field.
func LocalGuardedReply(path string, a Action, access review.Access) (Result, error) {
	if access.Role != "" || access.Agent || Remote(path) {
		return Result{}, ErrDenied
	}
	if err := a.guardReply(); err != nil {
		return Result{}, err
	}
	return LocalApplyAs(path, a, access)
}

func (a *Action) guardReply() error {
	if a.Op != "reply" || strings.TrimSpace(a.Guard) == "" || strings.TrimSpace(a.Revision) == "" {
		return fmt.Errorf("%w: guarded reply requires a revision and discussion guard", ErrInvalid)
	}
	a.replyGuard, a.Guard = a.Guard, ""
	return nil
}

// LocalApplyAs takes authority separately from the untrusted action. A
// protected contribution is attributed to the account, not a display name.
func LocalApplyAs(path string, a Action, access review.Access) (Result, error) {
	return LocalApplyWithAssets(path, a, access, nil)
}

// LocalApplyWithAssets takes the viewing authority separately from the action.
func LocalApplyWithAssets(path string, a Action, access review.Access, images asset.Set) (Result, error) {
	a.attribute(access)
	return applyAs(review.LocalWriter{Path: path, Observe: access.Observe}, path, a, access, images)
}

func (a *Action) attribute(access review.Access) {
	if access.Role != "" && access.Role != "open" && a.authored() {
		a.Author = access.Name
	}
}

// The writer decides how to acquire the current source and locked review.
// Neither an action nor a projected path can select the storage location.
type localWriter interface {
	UpdateWithAssets(check func(string) error, images asset.Set, fn func(*review.Source, *review.File) (bool, error)) error
	AcceptChecked(id, revision string, guard review.AcceptGuard, check func(string) error) (review.AcceptedEdit, error)
}

func applyAs(writer localWriter, path string, a Action, access review.Access, images asset.Set) (Result, error) {
	if !Allowed(access, a.Op) {
		if !access.Agent && access.Role == "" {
			return Result{}, fmt.Errorf("%w: unknown operation %q", ErrInvalid, a.Op)
		}
		return Result{}, ErrDenied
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
		guard := review.AcceptGuard{Thread: a.Guard, RequireAnswerFree: a.RequireAnswerFree}
		edit, err := writer.AcceptChecked(a.ID, a.Revision, guard, check)
		if err != nil {
			return Result{}, updateError(err)
		}
		doc := review.NewSource(document.Snapshot{Path: path, Markdown: edit.Markdown}, images)
		return result(edit.File, edit.Thread, access, &doc), nil
	}
	var snapshot *review.Source
	var updated *review.File
	var changed *review.Thread
	err := writer.UpdateWithAssets(check, images, func(doc *review.Source, file *review.File) (bool, error) {
		revision := doc.Revision()
		// Do not disclose even revision or selection errors before checking
		// the actual locked review against a remote agent's document grant.
		if a.Revision != "" && a.Revision != revision {
			return false, fmt.Errorf("%w: current Markdown revision is %s", ErrStale, revision)
		}
		var index *artifact.Index
		if !a.Target.IsZero() {
			if err := access.CheckTargetCompatibility(a.Target); err != nil {
				return false, err
			}
			index = doc.Artifacts()
		}
		t, write, err := a.change(file, doc.Markdown, revision, access, index)
		if err != nil {
			if errors.Is(err, review.ErrStale) || errors.Is(err, review.ErrDenied) || errors.Is(err, ErrStale) ||
				errors.Is(err, review.ErrHTMLArtifact) {
				return false, err
			}
			return false, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		// Check the actual parent after resolving message and proposal IDs,
		// before publishing or returning even an idempotent response. Deleting
		// a whole discussion returns no thread, but targets its ID directly.
		if a.RequireAnswerFree {
			id := a.ID
			if t != nil {
				id = t.ID
			}
			if file.IsAnswerThread(id) {
				return false, review.ErrAnswerThread
			}
		}
		if a.PostsMessage() && (access.Agent || len(access.Key) != 0) {
			file.Stamp(t, access)
		}
		snapshot, updated, changed = doc, file, t
		return write, nil
	})
	if err != nil {
		return Result{}, updateError(err)
	}
	return result(updated, changed, access, snapshot), nil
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

func result(file *review.File, changed *review.Thread, access review.Access, doc *review.Source) Result {
	r := Result{DocumentID: file.DocumentID, Revision: doc.Revision()}
	if changed != nil {
		var slots map[string]review.AnswerSlot
		if len(changed.Messages) != 0 && changed.Messages[0].Answer != nil {
			slots = file.AnswerSlots()
		}
		t := ProjectThread(file.Project(access), changed, doc, slots)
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
	if !a.Target.IsZero() {
		switch {
		case a.Op != "comment":
			return fmt.Errorf("%s does not take a target", a.Op)
		case a.ID != "" || a.Quote != "" || a.Start != nil:
			return errors.New("target cannot be combined with an ID, quote or start")
		case a.ExpectedDocumentID == nil || strings.TrimSpace(a.Revision) == "":
			return errors.New("target requires revision and expected_document_id")
		case strings.TrimSpace(a.Body) == "":
			return errors.New("comment requires a nonblank body")
		}
		if err := a.Target.Validate(); err != nil {
			return err
		}
	}
	if a.Collaboration() {
		return a.checkCollaboration()
	}
	if a.MessageID != "" || a.SuggestionID != "" || a.End != nil {
		return fmt.Errorf("%s does not take address evidence", a.Op)
	}
	if a.Assignee != "" || a.Replacement != nil {
		return fmt.Errorf("%s does not take an assignee or replacement", a.Op)
	}
	if a.ExpectedDocumentID != nil && !a.PostsMessage() {
		return fmt.Errorf("%s does not take expected_document_id", a.Op)
	}
	if !a.Managed() {
		if a.Undo != "" || a.Guard != "" && a.Op != "reattach" {
			return fmt.Errorf("%s does not take a guard or undo action", a.Op)
		}
		if a.Guard != "" && (strings.TrimSpace(a.Guard) == "" || strings.TrimSpace(a.Revision) == "" || strings.TrimSpace(a.ID) == "") {
			return errors.New("guarded reattachment requires a thread ID, revision and discussion guard")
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

func (a Action) change(file *review.File, source []byte, revision string, access review.Access, index *artifact.Index) (*review.Thread, bool, error) {
	if !a.Target.IsZero() {
		selection, err := index.Select(a.Target, revision)
		if err != nil {
			return nil, false, fmt.Errorf("%w: artifact target unavailable; inspect the current document", ErrStale)
		}
		t, err := file.AddTarget(selection, a.Target, a.Author, a.Body)
		return t, true, err
	}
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
	// Guarded reattachments and explicit local replies both depend on the
	// discussion inspected before this write, not just the source bytes.
	guard := cmp.Or(a.Guard, a.replyGuard)
	if guard != "" && (err != nil || file.Project(access).ThreadGuard(t) != guard) {
		return nil, false, review.ErrStale
	}
	if err != nil {
		return nil, false, err
	}
	if err := access.CheckTargetCompatibility(t.Target); err != nil {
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
