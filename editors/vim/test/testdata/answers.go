// Build the editors' local review with real delivery bindings, without a listener.
package main

import (
	"log"
	"os"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

const source = "Café\r\n\r\n" +
	"~~~doct-question\r\nversion: 1\r\nid: cutover\r\nkind: approve\r\nprompt: Ship?\r\nrecommend: yes\r\n~~~  \r\n\r\n" +
	"~~~doct-question\r\nversion: 1\r\nid: checks\r\nkind: checklist\r\nprompt: Verified?\r\noption: a Recovery\r\n~~~\r\n\r\n" +
	"~~~doct-question\r\nversion: 1\r\nid: limit\r\nkind: parameter\r\nprompt: Retries?\r\ntype: integer\r\nmin: 0\r\nmax: 3\r\n~~~\r\n\r\n" +
	"~~~doct-question\r\nversion: 1\r\nid: details\r\nkind: clarify\r\nprompt: Why?\r\n~~~\r\n"

func main() {
	doc := document.Snapshot{Path: os.Args[1], Markdown: []byte(source)}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		log.Fatal(err)
	}
	questions := question.Scan(doc.Path, doc.Markdown).Questions
	err := review.Update(doc, func(f *review.File) error {
		req := review.Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID, Instance: "live",
			Revision: doc.Revision(), SubmissionID: "editor-review-01", Author: "Jo",
		}
		for i, value := range []any{false, []string{}, 0, "false"} {
			q := questions[i]
			req.Comments = append(req.Comments, review.DraftComment{
				Start: q.Start, Quote: q.Quote, Body: "Original explanation",
				Answer: &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: value}},
			})
		}
		_, _, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
