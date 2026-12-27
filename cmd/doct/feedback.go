package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
)

func feedback(args []string, out io.Writer) error {
	var after, timeout string
	var wait, asJSON bool
	var assets []string
	id, err := presentationOptions(args,
		map[string]*string{"--after": &after, "--timeout": &timeout},
		map[string]*bool{"--wait": &wait, "--json": &asJSON}, &assets)
	if err != nil {
		return err
	}
	if !review.ValidReviewID(id) {
		return errors.New("doct feedback requires a review ID")
	}
	var cursor uint64
	if after != "" {
		cursor, err = strconv.ParseUint(after, 10, strconv.IntSize-1)
		if err != nil {
			return errors.New("--after requires a nonnegative decimal feedback cursor")
		}
	}
	var duration time.Duration
	if timeout != "" {
		duration, err = time.ParseDuration(timeout)
		if !wait || err != nil || duration <= 0 {
			return errors.New("--timeout requires --wait and a positive duration such as 30s")
		}
	}

	ctx := context.Background()
	if wait {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
	}
	lease, err := presentation.Open(id)
	if err != nil {
		return fmt.Errorf("cannot open feedback: %w", err)
	}
	defer lease.Close()
	if err := lease.BindImages(assets...); err != nil {
		return fmt.Errorf("cannot verify feedback images: %w", err)
	}
	waitCtx := ctx
	if duration > 0 {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	page, err := lease.Feedback(waitCtx, int(cursor), wait)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("feedback wait timed out: %w", err)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("feedback wait canceled: %w", err)
	case err != nil:
		return fmt.Errorf("cannot read feedback: %w", err)
	}
	output := presentationOutput{out: out, asJSON: asJSON}
	return output.emit(ctx, page, func() error { return writeFeedbackPage(out, page) })
}

func writeFeedbackPage(out io.Writer, page presentation.Page) error {
	if len(page.Events) == 0 {
		state := "open"
		if page.Finished {
			state = "finished"
		}
		_, err := fmt.Fprintf(out, "No new feedback. Review %q is %s at cursor %d.\n", page.ReviewID, state, page.Cursor)
		return err
	}
	for _, event := range page.Events {
		if err := writeFeedbackEvent(out, event); err != nil {
			return err
		}
	}
	return nil
}

func writeFeedbackEvent(out io.Writer, event presentation.Event) error {
	w := bufio.NewWriter(out)
	action := "submitted"
	if event.Event == "review.finished" {
		action = "finished"
	}
	fmt.Fprintf(w, "Review %q %s by %q at cursor %d\n", event.ReviewID, action, event.Author, event.Cursor)
	fmt.Fprintf(w, "  Submission %q, document %q, revision %s\n", event.SubmissionID, event.DocumentID, printable(event.Revision))
	if event.Note != "" {
		fmt.Fprintf(w, "  Cover note: %q\n", event.Note)
	}
	nextReply := 0
	for pos := range len(event.Comments) + len(event.Replies) {
		if nextReply < len(event.Replies) && event.Replies[nextReply].Index == pos {
			r := &event.Replies[nextReply]
			nextReply++
			fmt.Fprintf(w, "  Reply to thread %q, message %q: %q", r.ThreadID, r.MessageID, r.Body)
			if r.Stale {
				fmt.Fprint(w, " (stale; inspect the current thread)")
			}
			fmt.Fprintln(w)
			continue
		}
		c := &event.Comments[pos-nextReply]
		if c.Answer != nil {
			fmt.Fprintf(w, "  Thread %q, message %q: %s: %s\n", c.ThreadID, c.MessageID, answerState(c.Stale), answerChoice(c.Answer))
			fmt.Fprintf(w, "    Body: %q\n    Current revision %s: ", c.Body, printable(c.CurrentRevision))
			printLocation(w, c.Location)
			fmt.Fprintln(w)
		} else {
			fmt.Fprintf(w, "  Thread %q, message %q: %q\n", c.ThreadID, c.MessageID, c.Body)
		}
		fmt.Fprint(w, "    ")
		if c.SectionID != "" {
			fmt.Fprintf(w, "Section %q at byte %d", c.SectionID, c.SectionStart)
			if c.Heading != "" {
				fmt.Fprintf(w, " (%q)", c.Heading)
			}
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "bytes [%d, %d): %q", c.Start, c.End, c.Quote)
		if c.Stale {
			fmt.Fprint(w, " (stale; inspect the current thread)")
		}
		fmt.Fprintln(w)
		if !c.Target.IsZero() {
			fmt.Fprintf(w, "    Target: %q\n    Current revision %s: %s", c.Target.String(), printable(c.CurrentRevision), printable(c.Location.State))
			if c.Location.State == "attached" {
				if c.CurrentHeading != "" {
					fmt.Fprintf(w, " under %q", c.CurrentHeading)
				}
				fmt.Fprintf(w, ", bytes [%d, %d): %q\n", *c.Location.Start, *c.Location.End, c.CurrentQuote)
			} else {
				fmt.Fprintf(w, " (%q)\n", c.Location.Reason)
			}
		}
	}
	return w.Flush()
}
