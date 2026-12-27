package presentation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Page is a non-consuming read of a single presentation's delivery history.
type Page struct {
	ReviewID   string  `json:"review_id"`
	DocumentID string  `json:"document_id"`
	Cursor     int     `json:"cursor"`
	Finished   bool    `json:"finished"`
	Events     []Event `json:"events"`
}

type Event struct {
	Event        string            `json:"event"`
	ReviewID     string            `json:"review_id"`
	DocumentID   string            `json:"document_id"`
	SubmissionID string            `json:"submission_id"`
	Cursor       int               `json:"cursor"`
	Author       string            `json:"author"`
	Revision     string            `json:"revision"`
	Note         string            `json:"note,omitempty"`
	Comments     []FeedbackComment `json:"comments"`
	Replies      []FeedbackReply   `json:"replies,omitempty"`
}

// FeedbackReply points to an existing discussion, not a new selection.
// Index is its position among the visible comments and replies together.
type FeedbackReply struct {
	Index     int    `json:"index"`
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Body      string `json:"body"`
	Stale     bool   `json:"stale"`
}

// FeedbackComment pairs the visible opener with its original reviewed bytes.
// Only typed discussions also report a separate current placement.
type FeedbackComment struct {
	ThreadID        string           `json:"thread_id"`
	MessageID       string           `json:"message_id"`
	Body            string           `json:"body"`
	Start           int              `json:"start"`
	End             int              `json:"end"`
	Quote           string           `json:"quote"`
	SectionID       string           `json:"section_id"`
	SectionStart    int              `json:"section_start"`
	Heading         string           `json:"heading"`
	Stale           bool             `json:"stale"`
	Target          artifact.Target  `json:"target,omitzero"`
	Answer          *question.Answer `json:"answer,omitempty"`
	CurrentRevision string           `json:"current_revision,omitempty"`
	Location        anchor.Location  `json:"location,omitzero"`
	CurrentQuote    string           `json:"current_quote,omitempty"`
	CurrentHeading  string           `json:"current_heading,omitempty"`
}

var ErrCursor = errors.New("feedback cursor outside this review's history")

// Feedback returns all deliveries after the given cursor. A waiter wakes on
// submission or finish, not on ordinary discussion activity or a source edit.
func (l *Lease) Feedback(ctx context.Context, after int, wait bool) (Page, error) {
	page, _, err := l.feedback(ctx, after, wait)
	return page, err
}

// StreamFeedback replays from the beginning, then waits through finish.
// Never hold a store lock across emit or advance past an unflushed event.
func (l *Lease) StreamFeedback(ctx context.Context, emit func(Event) error) error {
	for after := 0; ; {
		page, snapshot, err := l.feedback(ctx, after, true)
		if err != nil {
			return fmt.Errorf("waiting for review feedback: %w", err)
		}
		for i, event := range page.Events {
			// The first record was just checked by ObserveFeedback. After
			// each write, discard stale projections, including cached finish.
			if i > 0 && !snapshot.Current() {
				break
			}
			if err := emit(event); err != nil {
				return err
			}
			after = event.Cursor
		}
		if page.Finished && after == page.Cursor {
			return nil
		}
	}
}

func (l *Lease) feedback(ctx context.Context, after int, wait bool) (Page, *review.FeedbackSnapshot, error) {
	if after < 0 {
		return Page{}, nil, ErrCursor
	}
	for {
		if err := ctx.Err(); err != nil {
			return Page{}, nil, err
		}
		var page Page
		snapshot, err := l.Store.ObserveFeedbackWithAssets(l.Images, func(doc *review.Source, file *review.File) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			cursor, finished := file.DeliveryState(l.ReviewID)
			if after > cursor {
				return ErrCursor
			}
			page = Page{
				ReviewID: l.ReviewID, DocumentID: file.DocumentID,
				Cursor: cursor, Finished: finished, Events: make([]Event, 0, cursor-after),
			}
			if cursor > after {
				page.project(doc, file, after)
			}
			return nil
		})
		if ctx.Err() != nil {
			return Page{}, nil, ctx.Err()
		}
		if err != nil {
			if !wait || !errors.Is(err, review.ErrBusy) {
				return Page{}, nil, err
			}
		} else if !wait || page.Finished || len(page.Events) != 0 {
			return page, snapshot, nil
		}
		if err := awaitChange(ctx, snapshot); err != nil {
			return Page{}, nil, err
		}
	}
}

const feedbackInterval = 250 * time.Millisecond

func awaitChange(ctx context.Context, snapshot *review.FeedbackSnapshot) error {
	timer := time.NewTimer(feedbackInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		if snapshot == nil { // Both optimistic reads raced a save; no verified snapshot.
			return nil
		}
		same, err := snapshot.Unchanged()
		if err != nil || !same {
			return err
		}
		timer.Reset(feedbackInterval)
	}
}

type replyContent struct {
	body  string
	stale bool
}

// Replies can revisit any thread. Index only the requested messages, then
// scan visible discussions once. Never consult recovery or retired evidence.
func indexReplies(doc *review.Source, threads []review.Thread, deliveries []review.Delivery, reviewID string) map[string]replyContent {
	index := make(map[string]replyContent)
	for i := range deliveries {
		d := &deliveries[i]
		if d.ReviewID == reviewID {
			for _, r := range d.Replies {
				index[r.MessageID] = replyContent{stale: d.Revision != doc.Revision()}
			}
		}
	}
	for i := range threads {
		t := &threads[i]
		if t.Hidden() {
			continue
		}
		var checked, attached bool
		for j := range t.Messages {
			m := &t.Messages[j]
			content, wanted := index[m.ID]
			if !wanted || m.Deleted {
				continue
			}
			if !content.stale && !checked {
				attached, checked = doc.Attached(t), true
			}
			content.body = m.Body
			content.stale = content.stale || !attached
			index[m.ID] = content
		}
	}
	return index
}

func (p *Page) project(doc *review.Source, file *review.File, after int) {
	threads := file.Threads
	markdownSource := markdown.IsDocument(doc.Path)
	var replies map[string]replyContent
	var outline []insight.Section
	var scanned bool
	heading := func(start int, original *review.DeliveryItem) string {
		if !markdownSource {
			return ""
		}
		if !scanned {
			outline, scanned = insight.Outline(string(doc.Markdown)), true
		}
		return feedbackHeading(outline, start, original)
	}
	for i := range file.Deliveries {
		d := &file.Deliveries[i]
		if d.ReviewID != p.ReviewID || d.Cursor <= after {
			continue
		}
		event := Event{
			Event: "review.submitted", ReviewID: p.ReviewID, DocumentID: p.DocumentID,
			SubmissionID: d.SubmissionID, Cursor: d.Cursor, Author: d.Author,
			Revision: d.Revision, Note: d.Note, Comments: make([]FeedbackComment, 0, len(d.Items)),
		}
		if d.Finish {
			event.Event = "review.finished"
		}
		if len(d.Replies) != 0 && replies == nil {
			replies = indexReplies(doc, file.Threads, file.Deliveries[i:], p.ReviewID)
		}
		nextReply := 0
		for pos := range len(d.Items) + len(d.Replies) {
			if nextReply < len(d.Replies) && d.Replies[nextReply].Index == pos {
				r := d.Replies[nextReply]
				nextReply++
				// Only a visible message has a nonempty body. Count only
				// earlier visible contributions when assigning its position.
				if content := replies[r.MessageID]; content.body != "" {
					event.Replies = append(event.Replies, FeedbackReply{
						Index: len(event.Comments) + len(event.Replies), ThreadID: r.ThreadID,
						MessageID: r.MessageID, Body: content.body, Stale: content.stale,
					})
				}
				continue
			}
			item := d.Items[pos-nextReply]
			// Validation guarantees thread order within one presentation
			// and an exact reference to the opener, even after a merge.
			for threads[0].ID != item.ThreadID {
				threads = threads[1:]
			}
			t := &threads[0]
			threads = threads[1:]
			if t.Hidden() || t.Messages[0].Deleted {
				continue
			}
			comment := FeedbackComment{
				ThreadID: t.ID, MessageID: item.MessageID, Body: t.Messages[0].Body,
				Start: item.Start, End: item.Start + len(t.OriginalQuote), Quote: t.OriginalQuote,
				Stale: true,
			}
			revision := doc.Revision()
			if markdownSource {
				comment.SectionID, comment.SectionStart = item.SectionID, item.SectionStart
				if revision == d.Revision && item.SectionID != "preamble" {
					comment.Heading = heading(item.Start, &item)
				}
			}
			if answer := t.Messages[0].Answer; answer != nil {
				comment.Answer, comment.CurrentRevision = answer, revision
				comment.Location = t.Anchor.Locate(doc.Markdown, revision)
				comment.Stale = session.SelectAnswer(doc, t, d.Revision, item.Start, comment.Location).Stale
			} else if !t.Target.IsZero() {
				comment.Target, comment.CurrentRevision = t.Target, revision
				loc := doc.Artifacts().Locate(t.Target)
				comment.Location = loc
				if loc.State == "attached" {
					comment.CurrentQuote = artifact.CurrentQuote(doc.Markdown, loc)
					comment.CurrentHeading = heading(*loc.Start, nil)
					comment.Stale = !review.MatchesTarget(revision, loc, t.Anchor.Quote, d.Revision, item.Start, t.OriginalQuote) ||
						string(doc.Markdown[*loc.Start:*loc.End]) != t.OriginalQuote
				}
			} else if revision == d.Revision && t.Anchor.Revision == revision {
				loc := t.Anchor.Locate(doc.Markdown, revision)
				comment.Stale = !review.MatchesTarget(revision, loc, t.Anchor.Quote, d.Revision, item.Start, t.OriginalQuote)
			}
			event.Comments = append(event.Comments, comment)
		}
		p.Events = append(p.Events, event)
	}
}

func feedbackHeading(outline []insight.Section, start int, original *review.DeliveryItem) string {
	i := sort.Search(len(outline), func(i int) bool { return outline[i].Start > start })
	if i == 0 || original != nil && (outline[i-1].ID != original.SectionID || outline[i-1].Start != original.SectionStart) {
		return ""
	}
	// A single long heading can be referenced by many comments. Limit its
	// display preview, not the section identity, quote or message body.
	heading := outline[i-1].Heading
	const limit = 512
	if len(heading) > limit {
		n := limit - len("…")
		for !utf8.RuneStart(heading[n]) {
			n--
		}
		heading = heading[:n] + "…"
		outline[i-1].Heading = heading
	}
	return heading
}
