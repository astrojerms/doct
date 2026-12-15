package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/astrojerms/doct/internal/presentation"
)

func lifecycle(args []string, out, stderr io.Writer) error {
	cmd := newCommand(args[0])
	args = args[1:]
	if err := validArgs(args); err != nil {
		return err
	}
	var id, dir string
	if cmd.Op != "sessions" {
		if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("doct %s requires a review ID", cmd.Op)
		}
		id, args = args[0], args[1:]
	}
	if cmd.Op == "promote" {
		if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return errors.New("doct promote requires a new directory after the review ID")
		}
		dir, args = args[0], args[1:]
	}
	if err := cmd.options(args, nil); err != nil {
		return err
	}
	var record presentation.Record
	var err error
	switch cmd.Op {
	case "sessions":
		records, err := presentation.List()
		if errors.Is(err, presentation.ErrSkippedSessions) {
			fmt.Fprintln(stderr, "doct: warning:", err)
		} else if err != nil {
			return err
		}
		if cmd.asJSON {
			return json.NewEncoder(out).Encode(struct {
				Sessions []presentation.Record `json:"sessions"`
			}{records})
		}
		for _, r := range records {
			if err := printSession(out, r); err != nil {
				return err
			}
		}
		return nil
	case "cleanup":
		if err := presentation.Cleanup(id); err != nil {
			return err
		}
		if cmd.asJSON {
			return json.NewEncoder(out).Encode(struct {
				ReviewID string `json:"review_id"`
				Cleaned  bool   `json:"cleaned"`
			}{id, true})
		}
		_, err := fmt.Fprintln(out, "Cleaned temporary review", id)
		return err
	case "archive":
		record, err = presentation.Archive(id)
	case "promote":
		record, err = presentation.Promote(id, dir)
	default:
		return errUsage
	}
	if err != nil {
		return err
	}
	if cmd.asJSON {
		return json.NewEncoder(out).Encode(record)
	}
	return printSession(out, record)
}

func printSession(out io.Writer, r presentation.Record) error {
	kind := "persistent"
	if r.Temporary {
		kind = "temporary"
	}
	if r.Archived {
		kind += ", archived"
	}
	_, err := fmt.Fprintf(out, "%s  %s  %s by %s  %s\n", r.ReviewID, kind, printable(r.Title), printable(r.Author), printable(r.Path))
	return err
}
