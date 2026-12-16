package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"strings"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

const workspaceReadInterrupted = "workspace read interrupted; inspect the review again"

// RunWorkspace fixes the maximum scope before the first query. The client
// applies the launch restriction at the source, including for remote queries.
func RunWorkspace(ctx context.Context, target, identity, role, allow string, in io.Reader, out io.Writer) error {
	if allow == "" {
		return errors.New("workspace mcp requires --allow ID[,ID...]")
	}
	if role == "" {
		role = "reader"
	}
	ids := strings.SplitN(allow, ",", project.MaxDocuments+1)
	c, err := workspace.OpenMCP(target, identity, role, ids)
	if err != nil {
		// A failed open can include filesystem or manifest details outside
		// the launch scope. Diagnose the configuration with the local CLI.
		if session.Remote(target) {
			return errors.New("workspace mcp requires a trusted HTTPS agent, matching --as handle, distinct --allow IDs and role reader, commenter or proposer")
		}
		return errors.New("workspace mcp requires a readable local project, valid --as handle, distinct --allow IDs and role reader, commenter or editor")
	}
	defer c.Close()
	s := server{workspace: c, access: review.Access{Name: identity, Role: role, Agent: c.Remote()}}
	// Establish a verified identity and pin the live instance before serving
	// even a direct, modern tools/call. Do not cache this first catalog.
	tree, err := s.tree(ctx)
	if errors.Is(err, session.ErrSnapshotInterrupted) {
		return errors.New(workspaceReadInterrupted)
	}
	if err != nil || len(tree.Documents) == 0 {
		return errors.New("workspace mcp requires a readable allowed review and a matching agent for HTTPS")
	}
	if s.access.Agent {
		s.tools = agentTools(s.access, role)
	} else {
		s.tools, err = toolsFor(role)
		if err != nil {
			return err
		}
	}
	s.tools = append(s.tools, define(reader, "follow", "Resolve a portable reference in this document without opening it.", []string{"fragment"}))
	for i := range s.tools {
		t := &s.tools[i]
		switch t.Name {
		case "link":
			*t = define(reader, "link", "Link this document, or specify exactly one of message id, thread_id, or revision with start and end.", nil, "id", "thread_id", "revision", "start", "end")
		case "comment":
			*t = commentTool(true)
		default:
			// The original property maps also belong to single-file servers.
			t.Input.Properties = maps.Clone(t.Input.Properties)
		}
		t.Input.Required = append([]string{"document_id"}, t.Input.Required...)
		t.Input.Properties["document_id"] = object{"type": "string"}
	}
	return s.serve(ctx, in, out)
}

var workspaceQueries = []tool{
	define(reader, "tree", "List readable documents, their relative labels and visible discussion counts.", nil),
	define(reader, "workspace_search", "Search visible source and discussions across allowed documents. Advance offset while has_more is true.", nil, "query", "author", "assignee", "status", "offset"),
	define(reader, "workspace_inbox", "Find open assignments, mentions and outstanding review requests for this reviewer.", nil, "offset"),
}

func (s *server) tree(ctx context.Context) (catalog.Result, error) {
	if err := s.throttle(ctx); err != nil {
		return catalog.Result{}, err
	}
	return s.workspace.Query(ctx, catalog.Query{Op: "list"})
}

// s.tools is only the launch ceiling. Narrow each schema to the fresh
// eligible IDs in tree order, without turning discovery into authorization.
func (s *server) workspaceCatalog(entries []catalog.Entry) []tool {
	tools := make([]tool, 0, len(workspaceQueries)+len(s.tools))
	tools = append(tools, workspaceQueries...)
	all := make([]string, len(entries))
	for i, entry := range entries {
		all[i] = entry.DocumentID
	}
	for _, t := range s.tools {
		ids := all
		if s.access.Agent && t.level != reader {
			ids = nil
			for _, entry := range entries {
				if entry.Actor != nil && entry.Actor.Agent && entry.Actor.Allowed(t.Name) {
					ids = append(ids, entry.DocumentID)
				}
			}
		}
		if len(ids) == 0 {
			continue
		}
		t.Input.Properties = maps.Clone(t.Input.Properties)
		t.Input.Properties["document_id"] = object{"type": "string", "enum": ids}
		tools = append(tools, t)
	}
	return tools
}

func (s *server) callWorkspace(ctx context.Context, name string, args json.RawMessage) (object, *rpcError) {
	if err := s.throttle(ctx); err != nil {
		return nil, invalidParams("workspace session unavailable")
	}
	for _, t := range workspaceQueries {
		if name != t.Name {
			continue
		}
		var q catalog.Query
		if err := t.decode(args, &q); err != nil {
			return toolResult(object{"error": "invalid workspace query arguments"}, true)
		}
		switch name {
		case "tree":
			q.Op = "list"
		case "workspace_search":
			q.Op = "search"
		case "workspace_inbox":
			q.Op, q.As = "inbox", s.access.Name
		}
		return workspaceResult(s.workspace.Query(ctx, q))
	}
	for _, t := range s.tools {
		if name != t.Name {
			continue
		}
		q, err := t.request(args, s.access.Name)
		if err != nil {
			return toolResult(object{"error": "invalid document tool arguments"}, true)
		}
		// Bind checks the launch set before I/O. Execute through this one
		// binding: it verifies the review and live actor, including the
		// clipped role before sending a mutation. Never use a listed grant.
		doc, err := s.workspace.Bind(q.DocumentID)
		if err != nil {
			return workspaceResult(nil, err)
		}
		return workspaceResult(agentops.ExecuteBound(ctx, doc, q))
	}
	return nil, invalidParams("unknown or unauthorized tool")
}

// Neither filesystem errors nor untrusted upstream diagnostics belong in
// a tool response. In particular a denied ID must not be an existence oracle.
func workspaceResult(result any, err error) (object, *rpcError) {
	if err == nil {
		return toolResult(result, false)
	}
	message := "workspace operation unavailable; check access and inspect the current review"
	switch {
	case errors.Is(err, session.ErrSnapshotInterrupted):
		message = workspaceReadInterrupted
	case errors.Is(err, session.ErrStale):
		message = "stale revision, target or guard; inspect the document again"
	case errors.Is(err, agentops.ErrSearchLimit):
		message = "more than 200 matches; use workspace_search with offset to page through results"
	case errors.Is(err, catalog.ErrInvalidQuery):
		message = "invalid workspace query"
	case errors.Is(err, catalog.ErrInvalidLink):
		message = "invalid workspace reference"
	}
	return toolResult(object{"error": message}, true)
}
