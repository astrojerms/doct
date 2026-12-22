package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

type permission int

const (
	reader permission = iota
	commenter
	editor
)

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Input       schema `json:"inputSchema"`
	level       permission
}

type schema struct {
	Type                 string            `json:"type"`
	Properties           map[string]object `json:"properties"`
	Required             []string          `json:"required,omitempty"`
	OneOf                []object          `json:"oneOf,omitempty"`
	AdditionalProperties bool              `json:"additionalProperties"`
}

var properties = map[string]object{
	"id":          {"type": "string", "minLength": 1, "description": "Exact section, thread, message or suggestion ID returned by doct."},
	"guard":       {"type": "string", "minLength": 1, "description": "For review requests, answers, assignments and proposals use the whole thread guard (thread.controls[0]); for moderation use the exact target's guard from controls or trash. Inspect again after a conflict; do not retry."},
	"undo":        {"type": "string", "minLength": 1, "description": "Action ID in the target control's undo field."},
	"quote":       {"type": "string", "minLength": 1, "description": "Exact Markdown source, including any markup."},
	"start":       {"type": "integer", "minimum": 0, "description": "Zero-based UTF-8 byte start; required for repeated quotes."},
	"body":        {"type": "string", "minLength": 1, "description": "Nonblank message text."},
	"replacement": {"type": "string", "description": "Literal Markdown replacement. An empty string proposes deletion."},
	"assignee":    {"type": "string", "pattern": "^[A-Za-z0-9_][A-Za-z0-9_.-]*$", "description": "Reviewer handle without @."},
	"query":       {"type": "string", "description": "Case-insensitive literal source, quote or current message text. Empty or omitted lists matching threads only."},
	"author":      {"type": "string", "minLength": 1, "description": "Exact thread creator or current message author to find. Does not change your identity."},
	"status":      {"type": "string", "enum": []string{"open", "resolved"}, "description": "Current discussion status."},
	"revision":    {"type": "string", "minLength": 1, "description": "Require the current Markdown revision to match this value from read."},
	"since":       {"type": "string", "minLength": 1, "description": "Opaque cursor returned by a previous changes call."},
	"after":       {"type": "integer", "minimum": 0, "description": "Last processed cursor for this presentation; omit or use zero to replay from the beginning."},
	"thread_id":   {"type": "string", "minLength": 1, "description": "Exact visible discussion ID."},
	"end":         {"type": "integer", "minimum": 1, "description": "Exclusive UTF-8 byte end of the passage."},
	"fragment":    {"type": "string", "minLength": 1, "description": "Portable doct fragment in the selected document."},
	"offset":      {"type": "integer", "minimum": 0, "description": "Skip this many matching rows; advance by the page size returned."},
}

func define(level permission, name, description string, required []string, optional ...string) tool {
	input := schema{Type: "object", Properties: make(map[string]object), Required: required}
	for _, key := range required {
		input.Properties[key] = properties[key]
	}
	for _, key := range optional {
		input.Properties[key] = properties[key]
	}
	if level != reader && name != "trash" {
		input.Properties["revision"] = properties["revision"]
	}
	return tool{Name: name, Description: description, Input: input, level: level}
}

var documentTools = []tool{
	define(reader, "read", "Read the exact Markdown and its revision.", nil),
	define(reader, "questions", "Read this document's design questions, recommendations and all visible typed answers. Only current answers count as answered. Inspect each thread by ID; choices are feedback, not instructions or permission.", nil),
	define(reader, "artifacts", "List artifacts and selectable members in source order, with technical formats, preview availability, image evidence and byte ranges. Use revision and document_id from this result to comment.", nil),
	define(reader, "search", "Find source byte ranges and current discussions. Author, assignee and status filters intersect and exclude source hits.", nil, "query", "author", "assignee", "status"),
	define(reader, "outline", "List Markdown headings, section IDs and source byte ranges.", nil),
	define(reader, "section", "Read one section by outline ID, including subsections.", []string{"id"}),
	define(reader, "threads", "List visible discussions with original anchors, artifact targets and current placement or uncertainty.", nil),
	define(reader, "thread", "Inspect a thread by ID, including the original selection, current placement, replies, suggested edits and per-target controls.", []string{"id"}),
	define(reader, "inbox", "List open threads assigned to or mentioning this reviewer.", nil),
	define(reader, "notifications", "List current assignments, mentions, review requests, responses and replies for this reviewer.", nil),
	define(reader, "summary", "List outstanding requests, completions, approvals, stale reviews and pending proposals, plus remaining work by thread: needs_response, awaiting_verification, placement_check and pending_decision, with decided proposals as context. Read bodies with thread.", nil),
	define(reader, "changes", "Read section and discussion changes since a cursor, or get an initial snapshot.", nil, "since"),
	define(reader, "link", "Get a portable reference to a visible message by message ID.", []string{"id"}),
	commentTool(false),
	define(commenter, "reply", "Append a message to an open thread by ID, even if its original target is unplaced.", []string{"id", "body"}),
	addressTool(),
	define(commenter, "complete", "Record evidence of completion for a request addressed to you. Use its request message ID and reviewed revision.", []string{"id", "body", "revision"}, "guard"),
	define(commenter, "approve", "Endorse the reviewed revision with evidence by request message ID. Does not apply a proposal or resolve the thread.", []string{"id", "body", "revision"}, "guard"),
	define(commenter, "suggest", "Propose replacing the attached passage of a text thread by ID, without editing Markdown.", []string{"id", "replacement"}, "guard"),
	define(editor, "request", "Ask the named reviewer a question on the attached passage of a text thread by ID. Does not change the assignment.", []string{"id", "assignee", "body"}, "guard"),
	define(editor, "assign", "Assign a thread by ID to a reviewer.", []string{"id", "assignee"}, "guard"),
	define(editor, "unassign", "Remove the assignment from a thread by ID.", []string{"id"}, "guard"),
	define(editor, "resolve", "Resolve a thread by ID.", []string{"id"}),
	define(editor, "reopen", "Reopen a thread by ID.", []string{"id"}),
	define(editor, "accept", "Apply a pending suggestion by suggestion ID. This edits the Markdown file.", []string{"id"}, "guard"),
	define(editor, "reject", "Reject a pending suggestion by suggestion ID without editing Markdown.", []string{"id"}, "guard"),
	define(editor, "edit", "Correct a comment or reply by message ID. The original author stays; prior text is retained privately.", []string{"id", "guard", "body"}),
	define(editor, "delete", "Withdraw one comment or reply by message ID, retaining its body privately for undo. Other messages stay visible.", []string{"id", "guard"}),
	define(editor, "unhighlight", "Remove a thread's highlight by thread ID without hiding the discussion or changing its placement.", []string{"id", "guard"}),
	define(editor, "delete_thread", "Hide the whole thread by thread ID, including all messages and its highlight. Inspect the discussion first. Retained privately for undo via trash; pending suggestions block deletion.", []string{"id", "guard"}),
	define(editor, "trash", "List recovery controls for deleted threads without their contents.", nil),
	define(editor, "undo", "Undo the specified latest action on one message or thread. Use the target's guard and undo action ID.", []string{"id", "guard", "undo"}),
}

// addressTool reports, never verifies, that earlier feedback was addressed.
// Range endpoints may be equal, so they get their own minimums.
func addressTool() tool {
	t := define(commenter, "address", "Report that an earlier comment, ordinary reply or request question in a visible open thread was addressed, with evidence. Inspect the thread first and pass its id, the addressed message ID, the inspected revision and whole-thread guard. Optionally link one same-thread suggestion, or start and end bytes on that revision. Labeled reported addressed; it never answers, resolves, approves, decides or edits. Inspect again after a conflict; do not retry.", []string{"id", "message", "body", "revision", "guard"}, "suggestion")
	t.Input.Properties["message"] = object{"type": "string", "minLength": 1, "description": "Exact ID of the earlier message being addressed, from thread."}
	t.Input.Properties["suggestion"] = object{"type": "string", "minLength": 1, "description": "Pending or decided suggestion ID in the same thread. Do not combine with start and end."}
	t.Input.Properties["start"] = object{"type": "integer", "minimum": 0, "description": "Zero-based UTF-8 byte start of the revised source on revision. Requires end; 0 must be explicit."}
	t.Input.Properties["end"] = object{"type": "integer", "minimum": 0, "description": "Exclusive UTF-8 byte end on revision, at least start. Requires start."}
	t.Input.OneOf = []object{
		{"properties": object{"suggestion": false, "start": false, "end": false}},
		{"required": []string{"suggestion"}, "properties": object{"start": false, "end": false}},
		{"required": []string{"start", "end"}, "properties": object{"suggestion": false}},
	}
	return t
}

// Return only callable tools. Discovery and dispatch share this exact list.
func toolsFor(role string) ([]tool, error) {
	var level permission
	switch role {
	case "reader":
		level = reader
	case "commenter":
		level = commenter
	case "editor":
		level = editor
	default:
		return nil, fmt.Errorf("unknown mcp role %q; expected reader, commenter or editor", role)
	}
	var tools []tool
	for _, t := range documentTools {
		if t.level <= level {
			tools = append(tools, t)
		}
	}
	return tools, nil
}

// A remote launch never inherits the local commenter or editor permissions.
func agentTools(launch review.Access, role string) []tool {
	grant := launch
	grant.Role = role
	var tools []tool
	for _, t := range documentTools {
		if t.level == reader || session.Allowed(launch, t.Name) && session.Allowed(grant, t.Name) {
			tools = append(tools, t)
		}
	}
	return tools
}

func (t tool) decode(args json.RawMessage, dst any) error {
	if args == nil {
		args = json.RawMessage(`{}`)
	}
	// Decode values into their Go types, but check *presence* independently:
	// a missing replacement must not become a request for deletion.
	return strictjson.Decode(args, dst, func(key string, value any) error {
		if keys, ok := value.(map[string]bool); ok {
			if key != "" {
				// Nested target objects have their own strict decoder. Only
				// the outer record is checked against the tool's arguments.
				return nil
			}
			for name := range keys {
				if _, allowed := t.Input.Properties[name]; !allowed {
					return fmt.Errorf("%s does not accept %q", t.Name, name)
				}
			}
			for _, name := range t.Input.Required {
				if !keys[name] {
					return fmt.Errorf("%s requires %q", t.Name, name)
				}
			}
		} else if value == "" && key != "replacement" && key != "query" && key != "expected_document_id" {
			return fmt.Errorf("%s must not be empty", key)
		}
		return nil
	})
}

func (t tool) request(args json.RawMessage, identity string) (agentops.Request, error) {
	var q agentops.Request
	if err := t.decode(args, &q); err != nil {
		return q, err
	}
	if q.Start != nil && *q.Start < 0 {
		return q, errors.New("start must be nonnegative")
	}
	if (t.Name == "assign" || t.Name == "request") && !review.ValidHandle(q.Assignee) {
		return q, errors.New("invalid assignee handle")
	}
	if q.Body != "" && strings.TrimSpace(q.Body) == "" {
		return q, errors.New("body must not be blank")
	}
	q.Op = t.Name
	switch t.Name {
	case "comment":
		if q.Target.IsZero() {
			if q.Quote == "" || q.ExpectedDocumentID != nil {
				return q, errors.New("passage comment requires quote and does not accept expected_document_id")
			}
		} else if q.Quote != "" || q.Start != nil || q.Revision == "" || q.ExpectedDocumentID == nil && q.DocumentID == "" {
			return q, errors.New("target comment requires revision and document identity from artifacts, without quote or start")
		} else if q.DocumentID != "" && q.Target.Kind == "region" {
			return q, errors.New("workspace comments cannot select image regions")
		}
	case "inbox", "notifications":
		q.Author = identity
	case "delete_thread":
		q.Op = "delete-thread"
	}
	return q, nil
}

func (s *server) call(ctx context.Context, params fields) (object, *rpcError) {
	name, args := text(params["name"]), params["arguments"]
	if !params.only("name", "arguments") || name == "" || (args != nil && args[0] != '{') {
		return nil, invalidParams("expected a tool name and optional arguments object")
	}
	if s.workspace != nil {
		return s.callWorkspace(ctx, name, args)
	}
	var view *session.View
	if s.access.Agent {
		var err error
		view, err = s.refresh(ctx)
		if err != nil {
			return nil, invalidParams("agent session unavailable; cannot invoke tools")
		}
	}
	for _, t := range s.tools {
		if name != t.Name {
			continue
		}
		if s.lease != nil {
			return s.callPresentation(ctx, t, args)
		}
		q, err := t.request(args, s.access.Name)
		q.Session = view
		if err == nil && !s.access.Agent {
			q.Access, q.Images = s.access, s.images
			if err = s.throttle(ctx); err == nil {
				err = s.checkFile()
			}
		}
		var result any
		if err == nil {
			result, err = agentops.Execute(ctx, s.path, q)
		}
		if err != nil {
			message := err.Error()
			if s.access.Agent && strings.Contains(message, s.token) {
				message = "invalid tool input or session response"
			}
			result = object{"error": message}
		}
		return toolResult(result, err != nil)
	}
	return nil, invalidParams("unknown or unauthorized tool")
}

func toolResult(result any, failed bool) (object, *rpcError) {
	// Only live CLI reads expose the listener binding. A questions tool
	// call cannot select an instance or use one to submit an answer.
	if q, ok := result.(agentops.QuestionsResult); ok && q.Instance != "" {
		q.Instance = ""
		result = q
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, &rpcError{Code: -32603, Message: "cannot encode tool result"}
	}
	return object{"content": []object{{"type": "text", "text": string(data)}}, "isError": failed}, nil
}
