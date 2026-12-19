package agentops

import (
	"errors"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// QuestionsResult pairs the current inventory with visible discussions across
// the document, not just the submissions of a particular presentation.
type QuestionsResult struct {
	Path         string           `json:"path"`
	Revision     string           `json:"revision"`
	DocumentID   string           `json:"document_id"`
	Instance     string           `json:"instance,omitempty"`
	QuestionScan string           `json:"question_scan"`
	Questions    []QuestionResult `json:"questions"`
	Answers      []AnswerResult   `json:"answers"`
}

type QuestionResult struct {
	question.Question
	Answered bool `json:"answered"`
}

// Revision and byte coordinates describe the original selection; Location
// describes the discussion today, even if explicitly reattached elsewhere.
type AnswerResult struct {
	ThreadID  string           `json:"thread_id"`
	MessageID string           `json:"message_id"`
	Author    string           `json:"author"`
	Body      string           `json:"body"`
	Answer    *question.Answer `json:"answer"`
	Revision  string           `json:"revision"`
	Start     int              `json:"start"`
	End       int              `json:"end"`
	Quote     string           `json:"quote"`
	Location  anchor.Location  `json:"location"`
	Stale     bool             `json:"stale"`
}

func questions(v session.View) (QuestionsResult, error) {
	if v.QuestionScan == "" {
		return QuestionsResult{}, errors.New("the listener doesn't provide a question inventory; upgrade it and try again")
	}
	r := QuestionsResult{
		Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Instance: v.Instance,
		QuestionScan: v.QuestionScan, Questions: make([]QuestionResult, len(v.Questions)), Answers: []AnswerResult{},
	}
	// Session has already verified the reviewed revision, definition and
	// placement for each current answer. Only those starts name today's blocks.
	answered := make(map[int]bool)
	var records, size int
	for i := range v.Threads {
		t := &v.Threads[i]
		s := t.AnswerSelection
		if s == nil {
			continue
		}
		m := &t.Messages[0]
		a := m.Answer
		// Count decoded UTF-8, not JSON escapes, other discussion messages
		// or the size of an entire (potentially unbounded) local sidecar.
		records++
		size += len(t.ID) + len(m.ID) + len(m.Author) + len(m.Body) + len(t.OriginalQuote) + len(a.QuestionID) + len(a.Digest) + len(a.Kind)
		switch value := a.Value.Data.(type) {
		case string:
			size += len(value)
		case []string:
			records += len(value)
			for _, id := range value {
				size += len(id)
			}
		}
		if records > review.MaxSharedRecords || size > review.MaxSharedBytes {
			return QuestionsResult{}, errors.New("visible answers exceed the questions result limit; inspect individual threads instead")
		}
		if !s.Stale {
			answered[s.Start] = true
		}
		r.Answers = append(r.Answers, AnswerResult{
			ThreadID: t.ID, MessageID: m.ID, Author: m.Author, Body: m.Body, Answer: a,
			Revision: s.Revision, Start: s.Start, End: s.End, Quote: t.OriginalQuote,
			Location: t.Location, Stale: s.Stale,
		})
	}
	for i := range v.Questions {
		q := &v.Questions[i]
		r.Questions[i] = QuestionResult{Question: *q, Answered: answered[q.Start]}
	}
	return r, nil
}
