package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/agentops"
)

type command struct {
	agentops.Request
	path, status, role string
	asJSON             bool
}

func newCommand(op string) command {
	return command{Request: agentops.Request{Op: op}}
}

func (c *command) parse(args []string) error {
	var idKind string
	switch c.Op {
	case "init", "highlight", "comment", "threads", "tui", "outline", "changes", "watch", "inbox", "mcp":
	case "thread", "reply", "resolve", "reopen", "reattach", "suggest", "assign", "unassign":
		idKind = "thread"
	case "accept", "reject":
		idKind = "suggestion"
	case "section":
		idKind = "section"
	default:
		return errUsage
	}
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be valid UTF-8")
		}
	}
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("doct %s requires a path", c.Op)
	}
	c.path, args = args[0], args[1:]
	if idKind != "" {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("doct %s requires a %s ID after the path", c.Op, idKind)
		}
		c.ID, args = args[0], args[1:]
	}

	selection := c.Op == "highlight" || c.Op == "comment" || c.Op == "reattach"
	message := c.Op == "comment" || c.Op == "reply"
	authored := message || c.Op == "highlight" || c.Op == "tui" || c.Op == "suggest"
	values := make(map[string]*string)
	var start string
	switch c.Op {
	case "init", "highlight", "comment", "reply", "resolve", "reopen", "reattach", "suggest", "accept", "reject", "assign", "unassign":
		values["--revision"] = &c.Revision
	case "changes", "watch":
		values["--since"] = &c.Since
	case "inbox", "mcp":
		values["--as"] = &c.Author
	}
	switch c.Op {
	case "mcp":
		values["--role"] = &c.role
	case "suggest":
		values["--with"] = &c.Replacement
	case "assign":
		values["--to"] = &c.Assignee
	}
	if selection {
		values["--quote"], values["--start"] = &c.Quote, &start
	}
	if message {
		values["--body"] = &c.Body
	}
	if authored {
		values["--author"] = &c.Author
		c.Author = os.Getenv("DOCT_AUTHOR")
		if c.Author == "" {
			c.Author = "local"
		}
	}

	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !c.asJSON && c.Op != "tui" && c.Op != "mcp":
			c.asJSON = true
		case (name == "--open" || name == "--resolved") && !inline && c.Op == "threads":
			if c.status != "" {
				return errors.New("choose only one of --open and --resolved")
			}
			c.status = name[2:]
		case values[name] != nil:
			if !inline {
				if len(args) == 0 || strings.HasPrefix(args[0], "--") {
					return fmt.Errorf("%s requires a value", name)
				}
				value, args = args[0], args[1:]
			}
			if value == "" && name != "--with" {
				return fmt.Errorf("%s cannot be empty", name)
			}
			*values[name] = value
			delete(values, name) // Do not silently override an earlier option.
		default:
			return fmt.Errorf("unexpected argument %q for doct %s; see doct --help", name, c.Op)
		}
	}
	for _, required := range []string{"--quote", "--with", "--to", "--as"} {
		if values[required] != nil {
			return fmt.Errorf("%s is required", required)
		}
	}
	if c.Op == "watch" && !c.asJSON {
		return errors.New("doct watch requires --json")
	}
	if start != "" {
		n, err := strconv.ParseUint(start, 10, strconv.IntSize-1)
		if err != nil {
			return errors.New("--start must be a nonnegative decimal byte offset")
		}
		offset := int(n)
		c.Start = &offset
	}
	if message && strings.TrimSpace(c.Body) == "" {
		return errors.New("--body requires nonblank text")
	}
	if authored && (strings.TrimSpace(c.Author) == "" || !utf8.ValidString(c.Author)) {
		return errors.New("--author or DOCT_AUTHOR must be a nonblank UTF-8 name")
	}
	return nil
}
