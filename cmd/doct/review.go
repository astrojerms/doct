package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

type result struct {
	Path       string           `json:"path"`
	Revision   string           `json:"revision"`
	DocumentID string           `json:"document_id"`
	Thread     *session.Thread  `json:"thread,omitempty"`
	Threads    []session.Thread `json:"threads,omitzero"` // nil for non-list commands, [] for an empty list
}

func (c command) run(out io.Writer) error {
	ctx := context.Background()
	r := result{Path: c.path}
	if c.name == "threads" || c.name == "thread" {
		view, err := session.Read(ctx, c.path)
		if err != nil {
			return err
		}
		r.Revision, r.DocumentID = view.Revision, view.DocumentID
		if c.name == "thread" {
			for i := range view.Threads {
				if view.Threads[i].ID == c.id {
					r.Thread = &view.Threads[i]
					break
				}
			}
			if r.Thread == nil {
				return fmt.Errorf("thread %q not found", c.id)
			}
		} else {
			r.Threads = view.Threads
			if c.status != "" {
				r.Threads = slices.DeleteFunc(r.Threads, func(t session.Thread) bool { return t.Status != c.status })
			}
		}
	} else {
		change, err := session.Apply(ctx, c.path, session.Action{
			Op: c.name, ID: c.id, Revision: c.revision, Quote: c.quote,
			Body: c.body, Author: c.author, Start: c.start,
		})
		if err != nil {
			return err
		}
		r.Revision, r.DocumentID, r.Thread = change.Revision, change.DocumentID, change.Thread
	}
	if c.asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	return r.print(out)
}

func (r *result) print(out io.Writer) error {
	w := bufio.NewWriter(out)
	switch {
	case r.Thread != nil:
		printThread(w, r.Thread)
		for _, m := range r.Thread.Messages {
			fmt.Fprintf(w, "  Message %q by %q at %s: %q\n", m.ID, m.Author, m.CreatedAt.Format(time.RFC3339Nano), m.Body)
		}
	case r.Threads != nil:
		if len(r.Threads) == 0 {
			fmt.Fprintln(w, "No matching threads.")
		}
		for i := range r.Threads {
			printThread(w, &r.Threads[i])
		}
	default:
		fmt.Fprintf(w, "Review %q for %q at %s\n", r.DocumentID, r.Path, printable(r.Revision))
	}
	return w.Flush()
}

func printThread(w io.Writer, t *session.Thread) {
	fmt.Fprintf(w, "Thread %q: %s, %s", t.ID, printable(t.Status), printable(t.Location.State))
	if t.Location.State == "attached" {
		fmt.Fprintf(w, " bytes [%d, %d)", *t.Location.Start, *t.Location.End)
	}
	fmt.Fprintf(w, " by %q at %s: %q\n", t.Author, t.CreatedAt.Format(time.RFC3339Nano), t.Anchor.Quote)
	if t.OriginalQuote != t.Anchor.Quote {
		fmt.Fprintf(w, "  Original quote: %q\n", t.OriginalQuote)
	}
}
