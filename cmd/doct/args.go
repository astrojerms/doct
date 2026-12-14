package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type command struct {
	name, path, id      string
	quote, body, author string
	revision, status    string
	start               *int
	asJSON              bool
}

func (c *command) parse(args []string) error {
	var needsID bool
	switch c.name {
	case "init", "highlight", "comment", "threads", "tui":
	case "thread", "reply", "resolve", "reopen", "reattach":
		needsID = true
	default:
		return errUsage
	}
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be valid UTF-8")
		}
	}
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("doct %s requires a path", c.name)
	}
	c.path, args = args[0], args[1:]
	if needsID {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("doct %s requires a thread ID after the path", c.name)
		}
		c.id, args = args[0], args[1:]
	}

	selection := c.name == "highlight" || c.name == "comment" || c.name == "reattach"
	message := c.name == "comment" || c.name == "reply"
	authored := message || c.name == "highlight" || c.name == "tui"
	values := make(map[string]*string)
	var start string
	if c.name != "threads" && c.name != "thread" && c.name != "tui" {
		values["--revision"] = &c.revision
	}
	if selection {
		values["--quote"], values["--start"] = &c.quote, &start
	}
	if message {
		values["--body"] = &c.body
	}
	if authored {
		values["--author"] = &c.author
		c.author = os.Getenv("DOCT_AUTHOR")
		if c.author == "" {
			c.author = "local"
		}
	}

	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !c.asJSON && c.name != "tui":
			c.asJSON = true
		case (name == "--open" || name == "--resolved") && !inline && c.name == "threads":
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
			if value == "" {
				return fmt.Errorf("%s cannot be empty", name)
			}
			*values[name] = value
			delete(values, name) // Do not silently override an earlier option.
		default:
			return fmt.Errorf("unexpected argument %q for doct %s; see doct --help", name, c.name)
		}
	}
	if selection && c.quote == "" {
		return errors.New("--quote is required")
	}
	if start != "" {
		n, err := strconv.ParseUint(start, 10, strconv.IntSize-1)
		if err != nil {
			return errors.New("--start must be a nonnegative decimal byte offset")
		}
		offset := int(n)
		c.start = &offset
	}
	if message && strings.TrimSpace(c.body) == "" {
		return errors.New("--body requires nonblank text")
	}
	if authored && (strings.TrimSpace(c.author) == "" || !utf8.ValidString(c.author)) {
		return errors.New("--author or DOCT_AUTHOR must be a nonblank UTF-8 name")
	}
	return nil
}
