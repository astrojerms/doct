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
	Version    int      `json:"version"`
	DocumentID string   `json:"document_id"`
	Threads    []Thread `json:"threads"`
}

// Thread keeps the first quote even when the reviewer selects a new anchor.
// Location is derived from the current source, independently of Status.
type Thread struct {
	ID            string        `json:"id"`
	Author        string        `json:"author"`
	CreatedAt     time.Time     `json:"created_at"`
	Status        string        `json:"status"`
	OriginalQuote string        `json:"original_quote"`
	Anchor        anchor.Anchor `json:"anchor"`
	Messages      []Message     `json:"messages"`
	Assignee      string        `json:"assignee,omitempty"`
	Suggestions   []Suggestion  `json:"suggestions,omitempty"`
}

type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	Body      string    `json:"body"`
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

// Validate checks stored data without requiring the original Markdown.
func (f *File) Validate() error {
	if f.Version != 1 {
		return fmt.Errorf("unsupported review version %d", f.Version)
	}
	if !validText(f.DocumentID) {
		return errors.New("invalid document ID")
	}
	if f.Threads == nil {
		return errors.New("expected a threads array")
	}
	ids := map[string]bool{f.DocumentID: true}
	checkRecord := func(id, author string, created time.Time) error {
		if !validText(id) {
			return errors.New("invalid ID")
		}
		if ids[id] {
			return fmt.Errorf("duplicate ID %q", id)
		}
		ids[id] = true
		if !validText(author) {
			return errors.New("invalid author")
		}
		_, offset := created.Zone()
		if created.IsZero() || offset != 0 || created.Year() < 0 || created.Year() > 9999 {
			return errors.New("invalid UTC creation time")
		}
		return nil
	}
	for i := range f.Threads {
		t := &f.Threads[i]
		if err := checkRecord(t.ID, t.Author, t.CreatedAt); err != nil {
			return fmt.Errorf("thread %d: %w", i, err)
		}
		if t.Status != "open" && t.Status != "resolved" {
			return fmt.Errorf("thread %d: invalid status %q", i, t.Status)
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
		for j := range t.Messages {
			m := &t.Messages[j]
			if err := checkRecord(m.ID, m.Author, m.CreatedAt); err != nil {
				return fmt.Errorf("thread %d message %d: %w", i, j, err)
			}
			if !validText(m.Body) {
				return fmt.Errorf("thread %d message %d: invalid body", i, j)
			}
		}
		for j := range t.Suggestions {
			s := &t.Suggestions[j]
			if err := checkRecord(s.ID, s.Author, s.CreatedAt); err != nil {
				return fmt.Errorf("thread %d suggestion %d: %w", i, j, err)
			}
			if err := validateEdit(s.Anchor, s.Replacement); err != nil {
				return fmt.Errorf("thread %d suggestion %d: %w", i, j, err)
			}
			if s.Status != "pending" && s.Status != "accepted" && s.Status != "rejected" {
				return fmt.Errorf("thread %d suggestion %d: invalid status %q", i, j, s.Status)
			}
		}
	}
	return nil
}

func (f *File) Find(id string) (*Thread, error) {
	if !validText(id) {
		return nil, errors.New("expected a nonblank UTF-8 thread ID")
	}
	for i := range f.Threads {
		if f.Threads[i].ID == id {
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

func (t *Thread) Reattach(a anchor.Anchor) error {
	if err := validateAnchor(a); err != nil {
		return err
	}
	t.Anchor = a
	return nil
}

func (t *Thread) SetResolved(resolved bool) {
	if resolved {
		t.Status = "resolved"
	} else {
		t.Status = "open"
	}
}
