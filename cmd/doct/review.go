package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

type locatedThread struct {
	*review.Thread
	Location anchor.Location `json:"location"`
}

type result struct {
	Path       string          `json:"path"`
	Revision   string          `json:"revision"`
	DocumentID string          `json:"document_id"`
	Thread     *locatedThread  `json:"thread,omitempty"`
	Threads    []locatedThread `json:"threads,omitzero"` // nil for non-list commands, [] for an empty list
}

func (c command) run(out io.Writer) error {
	doc, err := document.Read(c.path)
	if err != nil {
		return err
	}
	r := result{Path: doc.Path, Revision: doc.Revision()}
	if c.revision != "" && c.revision != r.Revision {
		return fmt.Errorf("stale revision: current Markdown revision is %s", r.Revision)
	}
	locate := func(t *review.Thread) locatedThread {
		return locatedThread{t, t.Anchor.Locate(doc.Markdown, r.Revision)}
	}

	var thread *review.Thread
	if c.name == "threads" || c.name == "thread" {
		f, err := review.Load(doc.Path)
		if err != nil {
			return err
		}
		r.DocumentID = f.DocumentID
		if c.name == "thread" {
			thread, err = f.Find(c.id)
			if err != nil {
				return err
			}
		} else {
			r.Threads = make([]locatedThread, 0, len(f.Threads))
			for i := range f.Threads {
				t := &f.Threads[i]
				if c.status == "" || t.Status == c.status {
					r.Threads = append(r.Threads, locate(t))
				}
			}
		}
	} else {
		var a anchor.Anchor
		if c.quote != "" {
			a, err = anchor.Select(doc.Markdown, r.Revision, c.quote, c.start)
			if err != nil {
				return err
			}
		}
		err = review.Update(doc, func(f *review.File) error {
			r.DocumentID = f.DocumentID
			var err error
			thread, err = c.change(f, a)
			return err
		})
		if err != nil {
			return err
		}
	}
	if thread != nil {
		t := locate(thread)
		r.Thread = &t
	}
	if c.asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	return r.print(out)
}

func (c command) change(f *review.File, a anchor.Anchor) (*review.Thread, error) {
	switch c.name {
	case "init":
		return nil, nil
	case "highlight", "comment":
		return f.Add(a, c.author, c.body)
	}
	t, err := f.Find(c.id)
	if err != nil {
		return nil, err
	}
	switch c.name {
	case "reply":
		err = t.Reply(c.author, c.body)
	case "resolve", "reopen":
		t.SetResolved(c.name == "resolve")
	case "reattach":
		err = t.Reattach(a)
	}
	return t, err
}

func (r *result) print(out io.Writer) error {
	w := bufio.NewWriter(out)
	switch {
	case r.Thread != nil:
		r.Thread.print(w)
		for _, m := range r.Thread.Messages {
			fmt.Fprintf(w, "  Message %q by %q at %s: %q\n", m.ID, m.Author, m.CreatedAt.Format(time.RFC3339Nano), m.Body)
		}
	case r.Threads != nil:
		if len(r.Threads) == 0 {
			fmt.Fprintln(w, "No matching threads.")
		}
		for i := range r.Threads {
			r.Threads[i].print(w)
		}
	default:
		fmt.Fprintf(w, "Review %q for %q at %s\n", r.DocumentID, r.Path, r.Revision)
	}
	return w.Flush()
}

func (t *locatedThread) print(w io.Writer) {
	fmt.Fprintf(w, "Thread %q: %s, %s", t.ID, t.Status, t.Location.State)
	if t.Location.State == "attached" {
		fmt.Fprintf(w, " bytes [%d, %d)", *t.Location.Start, *t.Location.End)
	}
	fmt.Fprintf(w, " by %q at %s: %q\n", t.Author, t.CreatedAt.Format(time.RFC3339Nano), t.Anchor.Quote)
	if t.OriginalQuote != t.Anchor.Quote {
		fmt.Fprintf(w, "  Original quote: %q\n", t.OriginalQuote)
	}
}
