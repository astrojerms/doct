package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
)

type command struct {
	agentops.Request
	path, role, reviewID      string
	cursor                    string
	asJSON, clearAuthor       bool
	bodyStdin, humanPlacement bool
	assets                    []string // nil unless this invocation permits local grants
}

func newCommand(op string) command {
	return command{Request: agentops.Request{Op: op}}
}

func localReviewPath(path string) bool {
	if strings.HasPrefix(path, "-") || strings.Contains(path, "://") {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	default:
		return !markdown.IsDocument(path)
	}
}

func validArgs(args []string) error {
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be valid UTF-8")
		}
	}
	return nil
}

// A path starting with "-" must be supplied inline so a missing value
// cannot consume the next option or the stdin marker.
func pathValue(value string, inline bool, args []string) (string, []string) {
	if !inline && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return value, args
}

func (c *command) parse(args []string) error {
	if c.DocumentID != "" {
		// Workspace dispatch already consumed the root or origin and ID.
		switch c.Op {
		case "init", "purge", "author", "mcp", "tui", "reattach-candidates":
			return errWorkspaceUsage
		case "read", "link", "follow":
			return c.parseDestination(args)
		}
	}
	var idKind string
	switch c.Op {
	case "init", "highlight", "comment", "threads", "search", "tui", "outline", "artifacts", "questions", "changes", "watch", "inbox", "summary", "notifications", "mcp", "trash", "author":
	case "thread", "reply", "resolve", "reopen", "reattach", "reattach-candidates", "suggest", "assign", "unassign", "request", "unhighlight", "delete-thread", "address":
		idKind = "thread"
	case "complete", "approve":
		idKind = "request"
	case "edit", "delete", "link":
		idKind = "message"
	case "undo", "purge":
		idKind = "message or thread"
	case "accept", "reject":
		idKind = "suggestion"
	case "section":
		idKind = "section"
	default:
		if c.DocumentID != "" {
			return errWorkspaceUsage
		}
		return errUsage
	}
	if c.DocumentID == "" {
		if err := validArgs(args); err != nil {
			return err
		}
	}
	if c.DocumentID == "" && c.Op != "author" {
		if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("doct %s requires a path", c.Op)
		}
		c.path, args = args[0], args[1:]
	}
	remote := session.Remote(c.path)
	if c.DocumentID == "" && !remote {
		switch c.Op {
		case "artifacts", "comment", "thread", "threads", "tui", "mcp":
			c.assets = []string{}
		}
	}
	if idKind != "" {
		if c.Op == "reply" && len(args) > 0 && strings.HasPrefix(args[0], "-") {
			return errors.New("reply requires a thread ID; IDs starting with '-' are not supported")
		}
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
			if c.DocumentID != "" {
				return fmt.Errorf("workspace %s requires a %s ID", c.Op, idKind)
			}
			return fmt.Errorf("doct %s requires a %s ID after the path", c.Op, idKind)
		}
		c.ID, args = args[0], args[1:]
	}

	selection := c.Op == "highlight" || c.Op == "comment" || c.Op == "reattach"
	answer := c.Op == "complete" || c.Op == "approve"
	address := c.Op == "address"
	message := c.Op == "comment" || c.Op == "reply" || c.Op == "request" || answer || c.Op == "edit" || address
	authored := message && c.Op != "edit" || c.Op == "highlight" || c.Op == "tui" || c.Op == "suggest"
	remoteAccept := c.Op == "accept" && remote
	requireGuard := remoteAccept
	values := make(map[string]*string)
	var start, end, target, expected, format string
	switch c.Op {
	case "reattach-candidates":
		values["--start"], values["--revision"], values["--cursor"] = &start, &c.Revision, &c.cursor
		values["--format"] = &format
	case "address":
		// Never inferred: every target supplies the inspected guard and revision.
		requireGuard = true
		values["--message"], values["--suggestion"] = &c.Message, &c.Suggestion
		values["--start"], values["--end"] = &start, &end
		values["--guard"], values["--revision"] = &c.Guard, &c.Revision
	case "edit", "delete", "unhighlight", "delete-thread", "undo":
		requireGuard = true
		fallthrough
	case "suggest", "accept", "reject", "assign", "unassign", "request", "complete", "approve", "reply":
		values["--guard"] = &c.Guard
		fallthrough
	case "init", "highlight", "comment", "resolve", "reopen", "reattach", "purge":
		values["--revision"] = &c.Revision
	case "changes", "watch":
		values["--since"] = &c.Since
	case "search":
		values["--query"], values["--author"] = &c.Query, &c.Author
		values["--assignee"], values["--status"] = &c.Assignee, &c.Status
	case "inbox", "notifications", "mcp":
		values["--as"] = &c.Author
	}
	switch c.Op {
	case "comment":
		values["--target"] = &target
		if c.DocumentID == "" {
			values["--expected-document-id"] = &expected
		}
		if remote {
			values["--instance"] = &c.Instance
		}
	case "mcp":
		values["--role"], values["--review"] = &c.role, &c.reviewID
	case "suggest":
		values["--with"] = &c.Replacement
	case "assign", "request":
		values["--to"] = &c.Assignee
	case "undo":
		values["--undo"] = &c.Undo
	case "purge":
		values["--confirm"] = &c.Guard
	case "author":
		values["--set"] = &c.Author
	}
	if selection {
		values["--quote"], values["--start"] = &c.Quote, &start
	}
	if message {
		values["--body"] = &c.Body
	}
	if authored {
		values["--author"] = &c.Author
	}

	if err := c.options(args, values); err != nil {
		return err
	}
	if c.Op == "reattach-candidates" {
		if format != "" {
			if format != "human" {
				return errors.New("--format must be human")
			}
			if c.asJSON {
				return errors.New("--format human cannot be combined with --json")
			}
			c.humanPlacement = true
		}
		if (start == "") != (c.Revision == "") || (start == "") != (c.cursor == "") {
			return errors.New("continue with --start, --revision and --cursor from the inspected page")
		}
	}
	if c.Op == "reply" && (c.Guard != "" || c.bodyStdin) {
		if c.DocumentID != "" || !localReviewPath(c.path) {
			return errors.New("reply with --guard or --body-stdin requires a local Markdown or HTML file, not a session URL or workspace")
		}
		if c.Guard == "" || c.Revision == "" {
			return errors.New("guarded reply requires both --guard and --revision from the inspected thread")
		}
		if c.bodyStdin == (c.Body != "") {
			return errors.New("guarded reply requires exactly one of --body and --body-stdin")
		}
	}
	if c.Op == "comment" {
		// options removes supplied flags. An explicit empty ID guards
		// creation of the first thread; omission is not equivalent.
		if c.DocumentID == "" && values["--expected-document-id"] == nil {
			c.ExpectedDocumentID = &expected
		}
		if target != "" {
			if c.Quote != "" || start != "" {
				return errors.New("--target cannot be combined with --quote or --start")
			}
			if c.Revision == "" {
				return errors.New("--target requires --revision")
			}
			if c.DocumentID == "" && c.ExpectedDocumentID == nil {
				return errors.New("--target requires --expected-document-id (use '' if uninitialized)")
			}
			if remote && c.Instance == "" {
				return errors.New("--target on a session URL requires --instance")
			}
			if err := json.Unmarshal([]byte(target), &c.Target); err != nil {
				return fmt.Errorf("invalid --target: %w", err)
			}
			delete(values, "--quote")
		} else if c.ExpectedDocumentID != nil || c.Instance != "" {
			return errors.New("--expected-document-id and --instance are only for --target")
		}
	}
	if address {
		if c.bodyStdin == (c.Body != "") {
			return errors.New("address requires exactly one of --body and --body-stdin")
		}
		if (start == "") != (end == "") {
			return errors.New("address range requires both --start and --end; an omitted endpoint is not zero")
		}
		if start != "" && c.Suggestion != "" {
			return errors.New("choose only one of --suggestion and --start/--end")
		}
	}
	for _, required := range []string{"--quote", "--with", "--to", "--as", "--undo", "--message"} {
		if values[required] != nil {
			return fmt.Errorf("%s is required", required)
		}
	}
	if requireGuard && c.Guard == "" {
		return errors.New("--guard is required")
	}
	if (answer || remoteAccept || address) && c.Revision == "" {
		return errors.New("--revision is required")
	}
	if c.clearAuthor && c.Author != "" {
		return errors.New("choose only one of --set and --clear")
	}
	if c.Op == "watch" && !c.asJSON {
		return errors.New("doct watch requires --json")
	}
	if start != "" {
		offset, err := decimal("--start", start)
		if err != nil {
			return err
		}
		c.Start = &offset
	}
	if end != "" {
		offset, err := decimal("--end", end)
		if err != nil {
			return err
		}
		c.End = &offset
	}
	if message && !c.bodyStdin && strings.TrimSpace(c.Body) == "" {
		return errors.New("--body requires nonblank text")
	}
	if authored {
		// A protected address treats an explicit --author as a precondition,
		// never a saved or environment display preference.
		if address && remote && os.Getenv("DOCT_TOKEN") != "" {
			return nil
		}
		if c.DocumentID != "" {
			return c.resolveWorkspaceAuthor()
		}
		return c.resolveAuthor()
	}
	return nil
}

func decimal(flag, value string) (int, error) {
	n, err := strconv.ParseUint(value, 10, strconv.IntSize-1)
	if err != nil {
		if flag == "--offset" {
			return 0, errors.New("--offset must be a nonnegative decimal row offset")
		}
		return 0, fmt.Errorf("%s must be a nonnegative decimal byte offset", flag)
	}
	return int(n), nil
}

func (c *command) options(args []string, values map[string]*string) error {
	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !c.asJSON && c.Op != "tui" && c.Op != "mcp" && c.Op != "migrate":
			c.asJSON = true
		case name == "--body-stdin" && !inline && !c.bodyStdin && (c.Op == "reply" || c.Op == "address"):
			c.bodyStdin = true
		case name == "--clear" && !inline && !c.clearAuthor && c.Op == "author":
			c.clearAuthor = true
		case (name == "--open" || name == "--resolved") && !inline && c.Op == "threads":
			if c.Status != "" {
				return errors.New("choose only one of --open and --resolved")
			}
			c.Status = name[2:]
		case name == "--asset" && c.assets != nil:
			value, args = pathValue(value, inline, args)
			if strings.TrimSpace(value) == "" {
				return errors.New("--asset requires a relative path")
			}
			c.assets = append(c.assets, value)
		case values[name] != nil:
			if !inline {
				if len(args) == 0 || strings.HasPrefix(args[0], "--") {
					return fmt.Errorf("%s requires a value", name)
				}
				value, args = args[0], args[1:]
			}
			if value == "" && name != "--with" && name != "--query" && name != "--expected-document-id" {
				return fmt.Errorf("%s cannot be empty", name)
			}
			switch name {
			case "--guard", "--confirm", "--undo", "--set", "--revision", "--instance", "--cursor":
				if strings.TrimSpace(value) == "" {
					return fmt.Errorf("%s requires a nonblank value", name)
				}
			}
			*values[name] = value
			delete(values, name) // Do not silently override an earlier option.
		default:
			return fmt.Errorf("unexpected argument for doct %s; see doct --help", c.Op)
		}
	}
	return nil
}

func (c *command) resolveAuthor() error {
	if c.Author == "" {
		c.Author = os.Getenv("DOCT_AUTHOR")
	}
	if c.Author != "" {
		if strings.TrimSpace(c.Author) == "" || !utf8.ValidString(c.Author) {
			return errors.New("--author or DOCT_AUTHOR must be a nonblank UTF-8 name")
		}
		return nil
	}
	// The TUI loads the preference after learning the session identity,
	// so it can change the default without overriding a flag or environment.
	if c.Op == "tui" || session.Remote(c.path) && os.Getenv("DOCT_TOKEN") != "" {
		return nil
	}
	name, err := preferences.Author()
	if err != nil {
		return err
	}
	if name == "" {
		name = "local"
	}
	c.Author = name
	return nil
}
