package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func inspectedRound(t *testing.T) (View, review.Submission) {
	t.Helper()
	req := reviewRequest()
	f := review.NewFile()
	req.DocumentID = f.DocumentID
	thread, err := f.Add(anchor.Anchor{Revision: req.Revision, Quote: "é"}, "Ada", "Original")
	if err != nil {
		t.Fatal(err)
	}
	v := View{Instance: req.Instance, DocumentID: req.DocumentID, Path: "notes.md", Markdown: "é\r\né", Revision: req.Revision,
		Presentation: &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada", Cursor: 2}}
	p := f.Project(review.Access{Role: "open"})
	doc := review.NewSource(document.Snapshot{Path: v.Path, Markdown: []byte(v.Markdown)}, nil)
	v.Threads = []Thread{ProjectThread(p, thread, &doc, f.AnswerSlots())}
	guard := v.Threads[0].Controls[0].Guard
	req.Replies = []review.DraftReply{
		{Index: 0, ThreadID: thread.ID, Guard: guard, Body: "Earlier?"},
		{Index: 2, ThreadID: thread.ID, Guard: guard, Body: "Later?"},
	}
	return v, req
}

func TestPresentationReplyPreflight(t *testing.T) {
	for _, change := range []string{"guard", "hidden", "resolved", "detached", "missing", "duplicate", "passage", "cursor"} {
		t.Run(change, func(t *testing.T) {
			v, req := inspectedRound(t)
			floor := v.Presentation.Cursor
			switch change {
			case "guard":
				req.Replies[1].Guard = v.Threads[0].Controls[1].Guard
			case "hidden":
				v.Threads[0].Deleted = true
			case "resolved":
				v.Threads[0].Status = "resolved"
			case "detached":
				v.Threads[0].Location = anchor.Location{State: "detached"}
			case "missing":
				v.Threads = []Thread{}
			case "duplicate":
				v.Threads = append(v.Threads, v.Threads[0])
			case "passage":
				req.Comments[1].Start--
			case "cursor":
				v.Presentation.Cursor--
			}
			url := submissionServerFor(t, v, func(http.ResponseWriter, *http.Request) { t.Error("sent stale work") })
			if _, err := SubmitReview(t.Context(), url, req, floor, false); !errors.Is(err, ErrStale) || errors.Is(err, ErrSubmissionUncertain) {
				t.Fatalf("wrong preflight result: %v", err)
			}
		})
	}
}

func TestPresentationRoundReceiptNamespace(t *testing.T) {
	v, req := inspectedRound(t)
	r := reviewReceipt(req)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	ids := `"reply_ids":["` + r.ReplyIDs[0] + `","` + r.ReplyIDs[1] + `"]`
	for _, tc := range []struct{ name, from, to string }{
		{"omitted", `,` + ids, ""}, {"duplicate key", ids, ids + `,` + ids},
		{"empty", ids, `"reply_ids":[]`}, {"short", ids, `"reply_ids":["one"]`},
		{"extra", ids, `"reply_ids":["one","two","three"]`}, {"blank", r.ReplyIDs[0], " "},
		{"too long", r.ReplyIDs[0], strings.Repeat("é", 129)}, {"duplicate", r.ReplyIDs[0], r.ReplyIDs[1]},
		{"new thread", r.ReplyIDs[0], r.ThreadIDs[1]}, {"parent", r.ReplyIDs[1], req.Replies[0].ThreadID},
		{"document", r.ReplyIDs[1], req.DocumentID}, {"review", r.ReplyIDs[1], req.ReviewID},
		{"cursor floor", `"cursor":3`, `"cursor":2`}, {"cursor above limit", `"cursor":3`, `"cursor":32769`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(string(data), tc.from, tc.to, 1)
			url := submissionServerFor(t, v, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, body)
			})
			got, err := SubmitReview(t.Context(), url, req, v.Presentation.Cursor, false)
			if !errors.Is(err, ErrSubmissionUncertain) || got.Cursor != 0 || got.ReplyIDs != nil || got.ThreadIDs != nil {
				t.Fatalf("accepted invalid receipt: %+v, %v", got, err)
			}
		})
	}
}

func TestPresentationRetryNeedsCheckedRejection(t *testing.T) {
	v, req := inspectedRound(t)
	const rejected = `{"error":"changed","code":"submission_rejected"}`
	for _, tc := range []struct {
		name, body, media string
		checked           bool
	}{
		{"checked", rejected, "application/json; charset=utf-8", true},
		{"conflicting types", rejected, "application/json", false},
		{"wrong charset", rejected, "application/json; charset=iso-8859-1", false},
		{"duplicate", `{"code":"unknown",` + rejected[1:], "application/json", false},
		{"unknown field", `{"receipt":true,` + rejected[1:], "application/json", false},
		{"blank error", strings.Replace(rejected, "changed", " ", 1), "application/json", false},
		{"oversized", rejected + strings.Repeat(" ", 64<<10), "application/json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := submissionServerFor(t, v, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.media)
				if tc.name == "conflicting types" {
					w.Header().Add("Content-Type", "text/plain")
				}
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, tc.body)
			})
			_, err := SubmitReview(t.Context(), url, req, v.Presentation.Cursor, true)
			if !errors.Is(err, ErrInvalid) || errors.Is(err, ErrSubmissionRejected) != tc.checked || errors.Is(err, ErrSubmissionUncertain) == tc.checked {
				t.Fatalf("incorrect retry result: %v", err)
			}
		})
	}
}

func TestPresentationReplyResume(t *testing.T) {
	for _, kind := range []string{"mixed", "reply only", "finish"} {
		t.Run(kind, func(t *testing.T) {
			v, req := inspectedRound(t)
			floor := v.Presentation.Cursor
			if kind != "mixed" {
				req.Comments, req.Note = nil, ""
				req.Replies = req.Replies[:1]
			}
			if kind == "finish" {
				req.Finish, req.Replies = true, nil
			}
			want := reviewReceipt(req)
			var attempts atomic.Int32
			post := func(expected review.Submission) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					var sent review.Submission
					if json.NewDecoder(r.Body).Decode(&sent) != nil || !reflect.DeepEqual(sent, expected) {
						t.Error("changed the reviewed request")
					}
					receipt := want
					switch attempts.Add(1) {
					case 1:
						panic(http.ErrAbortHandler)
					case 2:
						// A late receipt naming the previous listener cannot confirm the retry.
					default:
						receipt.Instance = expected.Instance
					}
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(receipt)
				}
			}
			url := submissionServerFor(t, v, post(req))
			if _, err := SubmitReview(t.Context(), url, req, floor, false); !errors.Is(err, ErrSubmissionUncertain) || attempts.Load() != 1 {
				t.Fatalf("lost receipt: %v, %d POSTs", err, attempts.Load())
			}
			resumed := v
			resumed.Instance, resumed.Threads, resumed.Markdown = rand.Text(), []Thread{}, "Later revision"
			resumed.Revision = (document.Snapshot{Markdown: []byte(resumed.Markdown)}).Revision()
			meta := *v.Presentation
			meta.Finished, meta.Cursor = true, want.Cursor
			if !req.Finish {
				meta.Cursor++ // A later finish is already visible.
			}
			resumed.Presentation = &meta
			rebound := req
			rebound.Instance = resumed.Instance
			url = submissionServerFor(t, resumed, post(rebound))
			if _, err := SubmitReview(t.Context(), url, req, floor, true); !errors.Is(err, ErrAccess) || !errors.Is(err, ErrSubmissionUncertain) || attempts.Load() != 1 {
				t.Fatalf("automatically rebound a pending operation: %v, %d POSTs", err, attempts.Load())
			}
			if _, err := SubmitReview(t.Context(), url, rebound, floor, true); !errors.Is(err, ErrSubmissionUncertain) || attempts.Load() != 2 {
				t.Fatalf("old listener receipt: %v, %d POSTs", err, attempts.Load())
			}
			got, err := SubmitReview(t.Context(), url, rebound, floor, true)
			expected := want
			expected.Instance = resumed.Instance
			if err != nil || !reflect.DeepEqual(got, expected) || attempts.Load() != 3 {
				t.Fatalf("original delivery not confirmed: %+v, %v, %d POSTs", got, err, attempts.Load())
			}
		})
	}
}
