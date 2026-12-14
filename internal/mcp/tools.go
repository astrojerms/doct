package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/review"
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
	AdditionalProperties bool              `json:"additionalProperties"`
}

var properties = map[string]object{
	"id":          {"type": "string", "minLength": 1, "description": "Exact section, thread or suggestion ID returned by doct."},
	"quote":       {"type": "string", "minLength": 1, "description": "Exact Markdown source, including any markup."},
	"start":       {"type": "integer", "minimum": 0, "description": "Zero-based UTF-8 byte start; required for repeated quotes."},
	"body":        {"type": "string", "minLength": 1, "description": "Nonblank message text."},
	"replacement": {"type": "string", "description": "Literal Markdown replacement. An empty string proposes deletion."},
	"assignee":    {"type": "string", "pattern": "^[A-Za-z0-9_][A-Za-z0-9_.-]*$", "description": "Reviewer handle without @."},
	"revision":    {"type": "string", "minLength": 1, "description": "Require the current Markdown revision to match this value from read."},
	"since":       {"type": "string", "minLength": 1, "description": "Opaque cursor returned by a previous changes call."},
}

func define(level permission, name, description string, required []string, optional ...string) tool {
	input := schema{Type: "object", Properties: make(map[string]object), Required: required}
	for _, key := range required {
		input.Properties[key] = properties[key]
	}
	for _, key := range optional {
		input.Properties[key] = properties[key]
	}
	if level != reader {
		input.Properties["revision"] = properties["revision"]
	}
	return tool{Name: name, Description: description, Input: input, level: level}
}

var catalog = []tool{
	define(reader, "read", "Read the exact Markdown and its revision.", nil),
	define(reader, "outline", "List Markdown headings, section IDs and source byte ranges.", nil),
	define(reader, "section", "Read one section by outline ID, including subsections.", []string{"id"}),
	define(reader, "threads", "List all discussions and their current locations.", nil),
	define(reader, "thread", "Inspect a thread by ID, including replies and suggested edits.", []string{"id"}),
	define(reader, "inbox", "List open threads assigned to or mentioning this reviewer.", nil),
	define(reader, "changes", "Read section and discussion changes since a cursor, or get an initial snapshot.", nil, "since"),
	define(commenter, "comment", "Start a discussion on an exact source passage.", []string{"quote", "body"}, "start"),
	define(commenter, "reply", "Append a message to an open thread by ID.", []string{"id", "body"}),
	define(commenter, "suggest", "Propose replacing the attached passage of a thread by ID, without editing Markdown.", []string{"id", "replacement"}),
	define(editor, "assign", "Assign a thread by ID to a reviewer.", []string{"id", "assignee"}),
	define(editor, "unassign", "Remove the assignment from a thread by ID.", []string{"id"}),
	define(editor, "resolve", "Resolve a thread by ID.", []string{"id"}),
	define(editor, "reopen", "Reopen a thread by ID.", []string{"id"}),
	define(editor, "accept", "Apply a pending suggestion by suggestion ID. This edits the Markdown file.", []string{"id"}),
	define(editor, "reject", "Reject a pending suggestion by suggestion ID without editing Markdown.", []string{"id"}),
}

// Return only callable tools. Discovery and dispatch share this exact list.
func toolsFor(role string) ([]tool, error) {
	var level permission
	switch role {
	case "", "reader":
		level = reader
	case "commenter":
		level = commenter
	case "editor":
		level = editor
	default:
		return nil, fmt.Errorf("unknown mcp role %q; expected reader, commenter or editor", role)
	}
	var tools []tool
	for _, t := range catalog {
		if t.level <= level {
			tools = append(tools, t)
		}
	}
	return tools, nil
}

func (t tool) request(args json.RawMessage, identity string) (agentops.Request, error) {
	var q agentops.Request
	if args == nil {
		args = json.RawMessage(`{}`)
	}
	// Decode values into their Go types, but check *presence* independently:
	// a missing replacement must not become a request for deletion.
	err := strictjson.Decode(args, &q, func(key string, value any) error {
		if keys, ok := value.(map[string]bool); ok {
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
		} else if value == "" && key != "replacement" {
			return fmt.Errorf("%s must not be empty", key)
		}
		return nil
	})
	if err != nil {
		return q, err
	}
	if q.Start != nil && *q.Start < 0 {
		return q, errors.New("start must be nonnegative")
	}
	if t.Name == "assign" && !review.ValidHandle(q.Assignee) {
		return q, errors.New("invalid assignee handle")
	}
	if q.Body != "" && strings.TrimSpace(q.Body) == "" {
		return q, errors.New("body must not be blank")
	}
	q.Op = t.Name
	switch t.Name {
	case "comment", "reply", "suggest", "inbox":
		q.Author = identity
	}
	return q, nil
}

func (s *server) call(ctx context.Context, params fields) (object, *rpcError) {
	name, args := text(params["name"]), params["arguments"]
	if !params.only("name", "arguments") || name == "" || (args != nil && args[0] != '{') {
		return nil, invalidParams("expected a tool name and optional arguments object")
	}
	for _, t := range s.tools {
		if name != t.Name {
			continue
		}
		q, err := t.request(args, s.identity)
		if err == nil {
			err = s.beforeCall(ctx)
		}
		var result any
		if err == nil {
			result, err = agentops.Execute(ctx, s.path, q)
		}
		if err != nil {
			result = object{"error": err.Error()}
		}
		data, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			return nil, &rpcError{Code: -32603, Message: "cannot encode tool result"}
		}
		return object{"content": []object{{"type": "text", "text": string(data)}}, "isError": err != nil}, nil
	}
	return nil, invalidParams("unknown or unauthorized tool")
}
