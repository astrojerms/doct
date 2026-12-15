// Package review manages discussions about passages of a Markdown document.
package review

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
)

type File struct {
	Version    int        `json:"version"`
	DocumentID string     `json:"document_id"`
	Threads    []Thread   `json:"threads"`
	History    []history  `json:"history,omitempty"`
	Deliveries []Delivery `json:"deliveries,omitempty"`
}

// Thread keeps the first quote even when the reviewer selects a new anchor.
// Location is derived from the current source, independently of Status.
type Thread struct {
	ID            string        `json:"id"`
	Author        string        `json:"author,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	Status        string        `json:"status,omitempty"`
	OriginalQuote string        `json:"original_quote,omitempty"`
	Anchor        anchor.Anchor `json:"anchor,omitzero"`
	Messages      []Message     `json:"messages,omitzero"`
	Deleted       bool          `json:"deleted,omitempty"`
	Unhighlighted bool          `json:"unhighlighted,omitempty"`
	Assignee      string        `json:"assignee,omitempty"`
	Suggestions   []Suggestion  `json:"suggestions,omitempty"`
}

type Message struct {
	ID        string          `json:"id"`
	Author    string          `json:"author"`
	CreatedAt time.Time       `json:"created_at"`
	Body      string          `json:"body"`
	Deleted   bool            `json:"deleted,omitempty"`
	EditedAt  *time.Time      `json:"edited_at,omitempty"`
	EditedBy  string          `json:"edited_by,omitempty"`
	Request   *ReviewRequest  `json:"request,omitempty"`
	Response  *ReviewResponse `json:"response,omitempty"`
	Agent     bool            `json:"agent,omitempty"`
}

func NewFile() File {
	return File{Version: 1, DocumentID: rand.Text(), Threads: []Thread{}}
}

func validText(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

func validDigest(revision string) bool {
	digest, ok := strings.CutPrefix(revision, "sha256:")
	return ok && len(digest) == 2*sha256.Size && strings.Trim(digest, "0123456789abcdef") == ""
}

func validateAnchor(a anchor.Anchor) error {
	if err := a.Validate(); err != nil {
		return err
	}
	// The anchor package accepts opaque revisions, but stored selections
	// must use the exact digest format of document.Snapshot.Revision.
	if !validDigest(a.Revision) {
		return errors.New("invalid SHA-256 anchor revision")
	}
	return nil
}

func validTime(t time.Time) bool {
	_, offset := t.Zone()
	return !t.IsZero() && offset == 0 && t.Year() >= 0 && t.Year() <= 9999
}

func (t *Thread) Hidden() bool { return t.Deleted }

// Validate checks stored data without requiring the original Markdown.
func (f *File) Validate() error {
	if f.Version < 1 || f.Version > 4 || f.Version == 2 && len(f.History) == 0 {
		return fmt.Errorf("unsupported review version %d or missing history", f.Version)
	}
	if f.Version == 1 && f.History != nil {
		return errors.New("unexpected history in version 1")
	}
	if f.Version < 4 && f.Deliveries != nil || f.Version == 4 && len(f.Deliveries) == 0 {
		return errors.New("delivery history requires version 4 and at least one delivery")
	}
	if !validText(f.DocumentID) {
		return errors.New("invalid document ID")
	}
	if f.Threads == nil {
		return errors.New("expected a threads array")
	}
	ids := map[string]bool{f.DocumentID: true}
	if err := f.validateIndex(ids); err != nil {
		return err
	}
	used := 0
	lookup := func(id string) history {
		h := f.history(id)
		if h.Target != "" {
			used++
		}
		return h
	}
	checkID := func(id string, created time.Time) error {
		if !validText(id) {
			return errors.New("invalid ID")
		}
		if ids[id] {
			return errors.New("duplicate ID")
		}
		ids[id] = true
		if !validTime(created) {
			return errors.New("invalid UTC creation time")
		}
		return nil
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		if err := checkID(t.ID, t.CreatedAt); err != nil {
			return fmt.Errorf("thread %d: %w", i, err)
		}
		h := lookup(t.ID)
		if err := h.validateThread(*t); err != nil {
			return fmt.Errorf("thread %d: %w", i, err)
		}
		if t.Hidden() {
			if h.Saved == nil {
				for _, r := range h.Retired {
					if err := checkID(r.ID, r.CreatedAt); err != nil {
						return fmt.Errorf("thread %d retired record: %w", i, err)
					}
					if r.Decision == "" {
						child := lookup(r.ID)
						// An immutable message's origin commits to its entire
						// contents. It can never have a management action.
						if r.Origin == r.Current && (f.Version < 3 || child.Target != "") {
							return fmt.Errorf("thread %d: invalid retired review message", i)
						}
						if err := child.validateMessage(nil, r.Current); err != nil {
							return fmt.Errorf("thread %d retired message: %w", i, err)
						}
					}
				}
				continue
			}
			t = h.Saved
		}
		if !validText(t.Author) {
			return fmt.Errorf("thread %d: invalid author", i)
		}
		if t.Status != "open" && t.Status != "resolved" {
			return fmt.Errorf("thread %d: invalid status", i)
		}
		if t.OriginalQuote == "" || !utf8.ValidString(t.OriginalQuote) {
			return fmt.Errorf("thread %d: invalid original quote", i)
		}
		if err := validateAnchor(t.Anchor); err != nil {
			return fmt.Errorf("thread %d: %w", i, err)
		}
		if t.Assignee != "" && !ValidHandle(t.Assignee) {
			return fmt.Errorf("thread %d: invalid assignee", i)
		}
		if t.Messages == nil {
			return fmt.Errorf("thread %d: expected a messages array", i)
		}
		var pending pendingRequests
		for j := range t.Messages {
			m := &t.Messages[j]
			if err := checkID(m.ID, m.CreatedAt); err != nil {
				return fmt.Errorf("thread %d message %d: %w", i, j, err)
			}
			if err := pending.observe(f.Version, m); err != nil {
				return fmt.Errorf("thread %d message %d: %w", i, j, err)
			}
			if err := lookup(m.ID).validateMessage(m, ""); err != nil {
				return fmt.Errorf("thread %d message %d: %w", i, j, err)
			}
		}
		for j := range t.Suggestions {
			s := &t.Suggestions[j]
			if s.Agent && (f.Version < 3 || !ValidHandle(s.Author)) {
				return fmt.Errorf("thread %d suggestion %d: invalid agent attribution", i, j)
			}
			if !validText(s.Author) || h.Saved != nil && s.Status == "pending" {
				return fmt.Errorf("thread %d suggestion %d: invalid author or pending in deleted thread", i, j)
			}
			if err := checkID(s.ID, s.CreatedAt); err != nil {
				return fmt.Errorf("thread %d suggestion %d: %w", i, j, err)
			}
			if err := validateEdit(s.Anchor, s.Replacement); err != nil {
				return fmt.Errorf("thread %d suggestion %d: %w", i, j, err)
			}
			if s.Status != "pending" && s.Status != "accepted" && s.Status != "rejected" {
				return fmt.Errorf("thread %d suggestion %d: invalid status", i, j)
			}
		}
	}
	if used != len(f.History) {
		return errors.New("history references an unknown target")
	}
	return f.validateDeliveries(ids)
}

func (f *File) Find(id string) (*Thread, error) {
	if !validText(id) {
		return nil, errors.New("expected a nonblank UTF-8 thread ID")
	}
	for i := range f.Threads {
		if f.Threads[i].ID == id && !f.Threads[i].Hidden() {
			return &f.Threads[i], nil
		}
	}
	return nil, fmt.Errorf("thread %q not found", id)
}

// Add starts a discussion, or a highlight with no messages when body is empty.
// Pointers returned by Add and Find refer to the slice until the next Add.
func (f *File) Add(a anchor.Anchor, author, body string) (*Thread, error) {
	if err := validateAnchor(a); err != nil {
		return nil, err
	}
	if !validText(author) {
		return nil, errors.New("expected a nonblank UTF-8 author")
	}
	if body != "" && !validText(body) {
		return nil, errors.New("expected a nonblank UTF-8 body")
	}
	now := time.Now().UTC()
	messages := []Message{}
	if body != "" {
		messages = append(messages, Message{ID: rand.Text(), Author: author, CreatedAt: now, Body: body})
	}
	f.Threads = append(f.Threads, Thread{
		ID: rand.Text(), Author: author, CreatedAt: now, Status: "open",
		OriginalQuote: a.Quote, Anchor: a, Messages: messages,
	})
	return &f.Threads[len(f.Threads)-1], nil
}

func (t *Thread) Reply(author, body string) error {
	if t.Status != "open" {
		return errors.New("reopen the resolved thread before replying")
	}
	if !validText(author) {
		return errors.New("expected a nonblank UTF-8 author")
	}
	if !validText(body) {
		return errors.New("expected a nonblank UTF-8 body")
	}
	t.Messages = append(t.Messages, Message{ID: rand.Text(), Author: author, CreatedAt: time.Now().UTC(), Body: body})
	return nil
}

func (t *Thread) SetResolved(resolved bool) {
	if resolved {
		t.Status = "resolved"
	} else {
		t.Status = "open"
	}
}
