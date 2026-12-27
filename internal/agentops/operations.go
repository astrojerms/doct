// Package agentops shares typed document and discussion operations between
// the command line and the MCP server.
package agentops

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

// ErrSearchLimit directs callers to the paged query, never a partial result.
var ErrSearchLimit = fmt.Errorf("more than %d matches; use paginated workspace search", catalog.PageSize)

// Request deliberately has no path. The caller chooses the document and
// supplies the author for contributions. On search, author is a filter only.
// For suggest the caller must require an explicit replacement (the empty
// string is a deletion).
type Request struct {
	Op          string `json:"op"`
	ID          string `json:"id"`
	Quote       string `json:"quote"`
	Body        string `json:"body"`
	Author      string `json:"author"`
	Revision    string `json:"revision"`
	Replacement string `json:"replacement"`
	Assignee    string `json:"assignee"`
	Query       string `json:"query"`
	Status      string `json:"status"`
	Since       string `json:"since"`
	Start       *int   `json:"start"`
	Guard       string `json:"guard"`
	Undo        string `json:"undo"`

	// Address evidence names the addressed message and at most one link:
	// a same-thread suggestion, or Start with End on Revision.
	Message    string `json:"message"`
	Suggestion string `json:"suggestion"`

	// Typed comments carry the caller's original inspection. An explicit
	// empty expected ID means the single-file review must not yet exist.
	Target             artifact.Target `json:"target,omitzero"`
	ExpectedDocumentID *string         `json:"expected_document_id,omitempty"`
	Instance           string          `json:"instance,omitempty"`

	// DocumentID checks a trusted binding; it is never interpreted as a
	// path or used here to select another review. Only workspace clients
	// can supply it; a presentation uses the launcher's fixed identity.
	DocumentID string `json:"document_id"`
	ThreadID   string `json:"thread_id"`
	Fragment   string `json:"fragment"`
	End        *int   `json:"end"`

	// Only a trusted launcher can constrain local access. The zero role
	// means a direct file operation, never the MCP default reader.
	Access review.Access `json:"-"`

	// Only an explicit local single-file grant supplies immutable images.
	Images asset.Set `json:"-"`

	// Remote MCP supplies the freshly authorized, pinned snapshot for this
	// call only. Reads consume it; writes bind to it without a second read.
	Session *session.View `json:"-"`

	// CLI thread --json includes the work and identity observed with the guard.
	ThreadContext bool `json:"-"`
}

type Source struct {
	Path       string `json:"path"`
	Revision   string `json:"revision"`
	DocumentID string `json:"document_id,omitempty"`
	ID         string `json:"id,omitempty"` // set only for section reads
	Markdown   string `json:"markdown"`
}

type Outline struct {
	Path       string            `json:"path"`
	Revision   string            `json:"revision"`
	DocumentID string            `json:"document_id,omitempty"`
	Sections   []insight.Section `json:"sections"`
}

type ArtifactsResult struct {
	Path       string           `json:"path"`
	Revision   string           `json:"revision"`
	DocumentID string           `json:"document_id"`
	Instance   string           `json:"instance,omitempty"`
	Artifacts  []artifact.Entry `json:"artifacts"`
}

type threadActor struct {
	Name  string `json:"name"`
	Agent bool   `json:"agent"`
}

type ReviewResult struct {
	Path       string              `json:"path"`
	Revision   string              `json:"revision"`
	DocumentID string              `json:"document_id"`
	Instance   string              `json:"instance,omitempty"`
	Thread     *session.Thread     `json:"thread,omitempty"`
	Threads    []session.Thread    `json:"threads,omitzero"` // [] for an empty list
	Diffs      map[string]string   `json:"diffs,omitempty"`
	Work       []session.WorkGroup `json:"work,omitzero"`
	Actor      *threadActor        `json:"actor,omitempty"`
}

// Detail includes proposal diffs from the same snapshot as the thread.
func Detail(result session.Result) ReviewResult {
	r := ReviewResult{
		Path: result.Path, Revision: result.Revision, DocumentID: result.DocumentID,
		Instance: result.Instance, Thread: result.Thread,
	}
	if r.Thread != nil && len(r.Thread.Suggestions) > 0 {
		r.Diffs = make(map[string]string, len(r.Thread.Suggestions))
		for _, s := range r.Thread.Suggestions {
			r.Diffs[s.ID] = s.Diff()
		}
	}
	return r
}

// ThreadDetail projects a view filtered to one visible discussion. CLI JSON
// includes only that discussion's work and the authenticated actor, if any.
func ThreadDetail(v session.View, withContext bool) ReviewResult {
	detail := Detail(session.Result{Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Thread: &v.Threads[0]})
	if withContext {
		detail.Work = session.Work(v)
		if v.Actor != nil {
			detail.Actor = &threadActor{Name: v.Actor.Name, Agent: v.Actor.Agent}
		}
	}
	return detail
}

// A workspace document has no path target. Its relative label is only
// available in the authorized view or receipt, never as an input to I/O.
type operation struct {
	*Request
	path  string
	doc   *workspace.Document
	store *review.Store // fixed local presentation; path is for display only
}

func (q *operation) view(ctx context.Context, filter session.ThreadFilter) (session.View, error) {
	v, err := q.snapshot(ctx, filter)
	if q.doc == nil {
		v.Path = q.path
	}
	return v, err
}

// Apply cheap filters before locating discussions on disk. For a session the
// filter runs on the authorized snapshot, never on a caller-specified file.
func (q *operation) snapshot(ctx context.Context, filter session.ThreadFilter) (session.View, error) {
	switch {
	case q.doc != nil:
		return q.doc.ReadThreads(ctx, filter)
	case q.store != nil:
		return session.BoundThreadsWithAssets(q.store, filter, q.Access, q.Images)
	case q.Session != nil:
		q.Session.FilterThreads(filter)
		return *q.Session, nil
	case session.Remote(q.path):
		return session.ReadThreads(ctx, q.path, filter)
	default:
		return session.LocalThreadsWithAssets(q.path, filter, q.Access, q.Images)
	}
}

func (q *operation) source(ctx context.Context) (any, error) {
	path, sourcePath := q.path, q.path
	var source, revision string
	bound := q.doc != nil || q.store != nil
	if bound || session.Remote(path) {
		v, err := q.snapshot(ctx, session.ThreadFilter{SourceOnly: bound})
		if err != nil {
			return nil, err
		}
		sourcePath, source, revision = v.Path, v.Markdown, v.Revision
		if q.doc != nil {
			path = v.Path
		}
	} else {
		// Source-only queries work independently of the discussion sidecar.
		doc, err := document.Read(path)
		if err != nil {
			return nil, err
		}
		source, revision = string(doc.Markdown), doc.Revision()
	}
	switch q.Op {
	case "outline":
		sections := []insight.Section{}
		if markdown.IsDocument(sourcePath) {
			sections = insight.Outline(source)
		}
		return Outline{Path: path, Revision: revision, DocumentID: q.DocumentID, Sections: sections}, nil
	case "section":
		if !markdown.IsDocument(sourcePath) {
			return nil, fmt.Errorf("%w: sections are available only for Markdown documents", session.ErrInvalid)
		}
		section, err := insight.ReadSection(source, q.ID)
		if err != nil {
			return nil, err
		}
		return Source{Path: path, Revision: revision, DocumentID: q.DocumentID, ID: q.ID, Markdown: section}, nil
	default:
		return Source{Path: path, Revision: revision, DocumentID: q.DocumentID, Markdown: source}, nil
	}
}

// Execute returns a single JSON result for a file or a session root.
func Execute(ctx context.Context, path string, q Request) (any, error) {
	remote := session.Remote(path)
	if remote && (q.Access.Role != "" || q.Images != nil) || !remote && q.Session != nil || q.DocumentID != "" {
		return nil, session.ErrDenied
	}
	op := operation{Request: &q, path: path}
	return op.run(ctx)
}

// ExecuteStore keeps single-file semantics but routes even source-only
// inspection through the launcher's pinned store. Never reopen the label.
func ExecuteStore(ctx context.Context, store *review.Store, path string, q Request) (any, error) {
	if q.Session != nil || q.DocumentID != "" || q.Access.Agent || q.Access.DocumentID != store.DocumentID() ||
		q.Access.Role == "" || q.Access.Role == "open" || q.Op == "init" || q.Op == "purge" {
		return nil, session.ErrDenied
	}
	q.DocumentID = store.DocumentID()
	op := operation{Request: &q, path: path, store: store}
	return op.run(ctx)
}

// ExecuteBound uses only the document and authority selected by the trusted
// launcher. A request cannot substitute a file, principal or cached view.
func ExecuteBound(ctx context.Context, doc *workspace.Document, q Request) (any, error) {
	if q.DocumentID == "" || q.DocumentID != doc.DocumentID() || q.Access.Role != "" || q.Session != nil || q.Images != nil {
		return nil, session.ErrDenied
	}
	switch q.Op {
	case "init", "purge":
		return nil, session.ErrDenied
	case "inbox", "notifications":
		if len(q.Author) > catalog.MaxFieldBytes {
			return nil, catalog.ErrInvalidQuery
		}
	}
	op := operation{Request: &q, doc: doc}
	return op.run(ctx)
}

func (q *operation) run(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !q.Target.IsZero() && q.Op != "comment" {
		return nil, fmt.Errorf("%w: only comment takes a target", session.ErrInvalid)
	}
	switch q.Op {
	case "read", "outline", "section":
		return q.source(ctx)
	case "questions":
		v, err := q.view(ctx, session.ThreadFilter{})
		if err != nil {
			return nil, err
		}
		return questions(v)
	case "artifacts":
		v, err := q.view(ctx, session.ThreadFilter{SourceOnly: true})
		if err != nil {
			return nil, err
		}
		if v.Artifacts == nil {
			v.Artifacts = []artifact.Entry{}
		}
		return ArtifactsResult{
			Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID,
			Instance: v.Instance, Artifacts: v.Artifacts,
		}, nil
	case "search":
		return q.search(ctx)
	case "threads", "thread":
		if q.Op == "thread" && q.ID == "" {
			return nil, errors.New("thread ID required")
		}
		if q.Op == "thread" && q.store != nil {
			r, evidence, err := session.BoundPresentationThread(q.store, q.ID, q.Access, q.Images)
			if err != nil {
				return nil, err
			}
			r.Path = q.path
			return struct {
				ReviewResult
				session.ThreadEvidence
			}{Detail(r), evidence}, nil
		}
		v, err := q.view(ctx, session.ThreadFilter{ID: q.ID, Status: q.Status})
		if err != nil {
			return nil, err
		}
		if q.Op == "thread" {
			if len(v.Threads) == 0 {
				return nil, fmt.Errorf("thread %q not found", q.ID)
			}
			return ThreadDetail(v, q.ThreadContext), nil
		}
		return list(v), nil
	case "link", "follow", "trash":
		return q.inspect(ctx)
	case "changes":
		if q.doc != nil {
			return insight.ChangesBound(ctx, q.doc, q.Since)
		}
		v, err := q.snapshot(ctx, session.ThreadFilter{})
		if err != nil {
			return nil, err
		}
		delta, err := insight.Changes(v, q.Since)
		if err != nil {
			return nil, err
		}
		delta.Path = q.path
		return delta, nil
	case "inbox", "notifications", "summary":
		return q.activity(ctx)
	case "purge":
		if session.Remote(q.path) {
			return nil, errors.New("purge requires a local file, not a session URL")
		}
		return purge(ctx, q.path, *q.Request)
	case "init", "highlight", "comment", "reply", "resolve", "reopen", "reattach",
		"edit", "delete", "unhighlight", "delete-thread", "undo",
		"assign", "unassign", "suggest", "accept", "reject", "request", "complete", "approve", "address":
		return q.apply(ctx)
	default:
		return nil, fmt.Errorf("unknown operation %q", q.Op)
	}
}

func (q *operation) search(ctx context.Context) (any, error) {
	if q.doc != nil {
		query := catalog.Query{Op: "search", Query: q.Query, Author: q.Author, Assignee: q.Assignee, Status: q.Status}
		if err := query.Validate(); err != nil {
			return nil, err
		}
	} else {
		if q.Author != "" && strings.TrimSpace(q.Author) == "" {
			return nil, errors.New("author must not be blank")
		}
		if q.Assignee != "" && !review.ValidHandle(q.Assignee) {
			return nil, errors.New("invalid assignee handle")
		}
		if q.Status != "" && q.Status != "open" && q.Status != "resolved" {
			return nil, errors.New("status must be open or resolved")
		}
	}
	v, err := q.view(ctx, session.ThreadFilter{Status: q.Status})
	if err != nil {
		return nil, err
	}
	f := finder.Filter{Query: q.Query, Author: q.Author, Assignee: q.Assignee, Status: q.Status}
	if q.doc == nil {
		return finder.Search(v, f), nil
	}
	result, overflow := finder.SearchLimit(v, f, catalog.PageSize)
	if overflow {
		return nil, ErrSearchLimit
	}
	return result, nil
}

func list(v session.View) ReviewResult {
	return ReviewResult{Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Threads: v.Threads}
}
