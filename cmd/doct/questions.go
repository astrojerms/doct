package main

import (
	"fmt"
	"io"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/question"
)

// Preserve the distinction between literal text and a number, boolean or
// ordered list. Text is quoted for a terminal, not interpreted as Markdown.
func questionValue(v question.Value) string {
	data, _ := v.MarshalJSON() // validated answers and recommendations only
	return printable(string(data))
}

func answerChoice(a *question.Answer) string {
	choice := fmt.Sprintf("%s (%s): %s", printable(a.QuestionID), printable(a.Kind), questionValue(a.Value))
	switch a.Kind {
	case "approve":
		if a.Value.Data == false {
			return choice + " (rejected)"
		}
		return choice + " (approved as feedback only)"
	case "checklist":
		if len(a.Value.Data.([]string)) == 0 {
			return choice + " (none checked)"
		}
	}
	return choice
}

func answerState(stale bool) string {
	if stale {
		return "Stale answer"
	}
	return "Current answer"
}

func printQuestions(w io.Writer, r agentops.QuestionsResult) {
	fmt.Fprintf(w, "Review %q for %q at revision %s\n", r.DocumentID, r.Path, printable(r.Revision))
	if r.Instance != "" {
		fmt.Fprintf(w, "Instance: %q\n", r.Instance)
	}
	fmt.Fprintf(w, "Question scan: %s\n", printable(r.QuestionScan))
	if r.QuestionScan == question.Complete && len(r.Questions) == 0 {
		fmt.Fprintln(w, "No eligible design questions.")
	}
	for i := range r.Questions {
		q := &r.Questions[i]
		status := "unanswered"
		if q.Answered {
			status = "answered"
		}
		fmt.Fprintf(w, "%s (%s), %s, bytes [%d, %d): %q\n", printable(q.ID), printable(q.Kind), status, q.Start, q.End, q.Prompt)
		for _, opt := range q.Options {
			fmt.Fprintf(w, "  %s: %q\n", printable(opt.ID), opt.Label)
		}
		switch q.Type {
		case "integer":
			fmt.Fprintf(w, "  Integer from %d through %d\n", *q.Min, *q.Max)
		case "text":
			fmt.Fprintln(w, "  Text parameter")
		}
		if q.Recommend != nil {
			fmt.Fprintf(w, "  Recommendation: %s\n", questionValue(*q.Recommend))
		}
	}
	for i := range r.Answers {
		a := &r.Answers[i]
		fmt.Fprintf(w, "%s by %q: %s\n", answerState(a.Stale), a.Author, answerChoice(a.Answer))
		fmt.Fprintf(w, "  Thread %q, message %q: ", a.ThreadID, a.MessageID)
		printLocation(w, a.Location)
		fmt.Fprintf(w, "\n  Body: %q\n  Reviewed revision %s, bytes [%d, %d)", a.Body, printable(a.Revision), a.Start, a.End)
		if a.Stale {
			fmt.Fprintf(w, ": %q", a.Quote)
		}
		fmt.Fprintln(w)
	}
}
