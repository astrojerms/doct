// Package agentops shares typed document and discussion operations between
// the command line and the single-document MCP server.
package agentops

import (
	"context"
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Request deliberately has no path. The caller chooses the document and
// supplies the author; for suggest it must require an explicit replacement
// (the empty string is a deletion).
type Request struct {
	Op          string `json:"op"`
	ID          string `json:"id"`
	Quote       string `json:"quote"`
	Body        string `json:"body"`
	Author      string `json:"author"`
	Revision    string `json:"revision"`
	Replacement string `json:"replacement"`
	Assignee    string `json:"assignee"`
	Since       string `json:"since"`
	Start       *int   `json:"start"`
	Guard       string `json:"guard"`
	Undo        string `json:"undo"`

	// Only a trusted launcher can constrain local access. The zero role
	// means a direct file operation, never the MCP default reader.
	Access review.Access `json:"-"`
}

type Source struct {
	Path     string `json:"path"`
	Revision string `json:"revision"`
	ID       string `json:"id,omitempty"` // set only for section reads
	Markdown string `json:"markdown"`
}

type Outline struct {
	Path     string            `json:"path"`
	Revision string            `json:"revision"`
	Sections []insight.Section `json:"sections"`
}

type ReviewResult struct {
	Path       string            `json:"path"`
	Revision   string            `json:"revision"`
	DocumentID string            `json:"document_id"`
	Thread     *session.Thread   `json:"thread,omitempty"`
	Threads    []session.Thread  `json:"threads,omitzero"` // [] for an empty list
	Diffs      map[string]string `json:"diffs,omitempty"`
}

func detail(path string, result session.Result) ReviewResult {
	r := ReviewResult{Path: path, Revision: result.Revision, DocumentID: result.DocumentID, Thread: result.Thread}
	if r.Thread != nil && len(r.Thread.Suggestions) > 0 {
		r.Diffs = make(map[string]string, len(r.Thread.Suggestions))
		for _, s := range r.Thread.Suggestions {
			r.Diffs[s.ID] = s.Diff()
		}
	}
	return r
}

// ListThreads applies a status filter before locating local discussions.
func ListThreads(ctx context.Context, path, status string) (ReviewResult, error) {
	return threads(ctx, path, session.ThreadFilter{Status: status}, review.Access{})
}

func threads(ctx context.Context, path string, filter session.ThreadFilter, access review.Access) (ReviewResult, error) {
	var v session.View
	var err error
	if access.Role != "" {
		v, err = session.LocalThreadsAs(path, filter, access)
	} else {
		v, err = session.ReadThreads(ctx, path, filter)
	}
	if err != nil {
		return ReviewResult{}, err
	}
	if filter.ID != "" {
		if len(v.Threads) == 0 {
			return ReviewResult{}, fmt.Errorf("thread %q not found", filter.ID)
		}
		return detail(path, session.Result{Revision: v.Revision, DocumentID: v.DocumentID, Thread: &v.Threads[0]}), nil
	}
	return ReviewResult{Path: path, Revision: v.Revision, DocumentID: v.DocumentID, Threads: v.Threads}, nil
}

// Execute returns a single JSON result. Only the existing session operations
// may use a URL; new local writes must never be forwarded to a server.
func Execute(ctx context.Context, path string, q Request) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if q.Access.Role != "" && session.Remote(path) {
		return nil, session.ErrDenied
	}
	switch q.Op {
	case "read":
		if session.Remote(path) {
			v, err := session.Read(ctx, path)
			if err != nil {
				return nil, err
			}
			return Source{Path: path, Revision: v.Revision, Markdown: v.Markdown}, nil
		}
	case "threads":
		return threads(ctx, path, session.ThreadFilter{}, q.Access)
	case "thread":
		if q.ID == "" {
			return nil, errors.New("thread ID required")
		}
		return threads(ctx, path, session.ThreadFilter{ID: q.ID}, q.Access)
	case "link", "trash":
		return inspect(ctx, path, q)
	case "init", "highlight", "comment", "reply", "resolve", "reopen", "reattach",
		"edit", "delete", "unhighlight", "delete-thread", "undo":
		a := session.Action{
			Op: q.Op, ID: q.ID, Revision: q.Revision, Quote: q.Quote,
			Body: q.Body, Author: q.Author, Start: q.Start, Guard: q.Guard, Undo: q.Undo,
		}
		var r session.Result
		var err error
		if q.Access.Role != "" {
			r, err = session.LocalApplyAs(path, a, q.Access)
		} else {
			r, err = session.Apply(ctx, path, a)
		}
		if err != nil {
			return nil, err
		}
		return detail(path, r), nil
	}
	if session.Remote(path) {
		return nil, fmt.Errorf("%s requires a local file, not a session URL", q.Op)
	}
	switch q.Op {
	case "read", "outline", "section":
		// Source-only queries work independently of the discussion sidecar.
		doc, err := document.Read(path)
		if err != nil {
			return nil, err
		}
		source := string(doc.Markdown)
		switch q.Op {
		case "outline":
			return Outline{Path: path, Revision: doc.Revision(), Sections: insight.Outline(source)}, nil
		case "section":
			section, err := insight.ReadSection(source, q.ID)
			if err != nil {
				return nil, err
			}
			return Source{Path: path, Revision: doc.Revision(), ID: q.ID, Markdown: section}, nil
		default:
			return Source{Path: path, Revision: doc.Revision(), Markdown: source}, nil
		}
	case "changes":
		v, err := session.LocalViewAs(path, q.Access)
		if err != nil {
			return nil, err
		}
		v.Path = path
		return insight.Changes(v, q.Since)
	case "inbox":
		return inbox(path, q.Author, q.Access)
	case "purge":
		return purge(ctx, path, q)
	case "accept", "reject", "suggest", "assign", "unassign":
		return update(path, q)
	default:
		return nil, fmt.Errorf("unknown operation %q", q.Op)
	}
}
