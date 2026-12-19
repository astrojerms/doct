package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func presentedServer(t *testing.T, serve http.HandlerFunc) string {
	t.Helper()
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	s := httptest.NewServer(serve)
	t.Cleanup(s.Close)
	return s.URL
}

func reviewRequest() review.Submission {
	return review.Submission{
		ReviewID: rand.Text(), Instance: rand.Text(), DocumentID: rand.Text(), SubmissionID: rand.Text(),
		Revision: (document.Snapshot{Markdown: []byte("é\r\né")}).Revision(), Author: "Jo", Note: "Questions",
		Comments: []review.DraftComment{{Start: 0, Quote: "é", Body: "First?"}, {Start: 4, Quote: "é", Body: "Second?"}},
	}
}

func reviewReceipt(req review.Submission) review.Receipt {
	ids := make([]string, len(req.Comments))
	for i := range ids {
		ids[i] = rand.Text()
	}
	receipt := review.Receipt{ReviewID: req.ReviewID, DocumentID: req.DocumentID, Instance: req.Instance,
		Revision: req.Revision, SubmissionID: req.SubmissionID, Cursor: 3, Finish: req.Finish, ThreadIDs: ids}
	for range req.Replies {
		receipt.ReplyIDs = append(receipt.ReplyIDs, rand.Text())
	}
	return receipt
}

func TestPresentationReadAndOrdinaryReply(t *testing.T) {
	req := reviewRequest()
	v := View{Instance: req.Instance, DocumentID: req.DocumentID, Path: "notes.md", Markdown: "é\r\né",
		Revision: req.Revision, Threads: []Thread{}, Presentation: &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada"}}
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/document":
			if r.Header.Get("Doct-View") != "source" || r.Header.Get("Doct-Work") != "1" || r.Header.Get("Doct-Questions") != "1" {
				t.Error("did not request presentation source with work and questions")
			}
			json.NewEncoder(w).Encode(v)
		case "/api/threads":
			var a Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a.Op != "reply" || a.ID != "existing" || a.Instance != v.Instance ||
				a.ExpectedDocumentID == nil || *a.ExpectedDocumentID != v.DocumentID || a.Revision != v.Revision {
				t.Errorf("missing ordinary reply preconditions: %+v, %v", a, err)
			}
			json.NewEncoder(w).Encode(Result{Revision: v.Revision, DocumentID: v.DocumentID, Thread: &Thread{Thread: review.Thread{ID: "existing"}}})
		default:
			t.Error("ordinary action treated as a submission")
		}
	})
	if got, err := Read(t.Context(), url); err != nil || !reflect.DeepEqual(got, v) {
		t.Fatalf("presentation read: %+v, %v", got, err)
	}
	if _, err := Apply(t.Context(), url, Action{Op: "reply", ID: "existing", Author: "Jo", Body: "reply"}); err != nil {
		t.Fatal(err)
	}
}

func TestPresentationExplicitRevisionConflict(t *testing.T) {
	req := reviewRequest()
	v := View{Instance: req.Instance, DocumentID: req.DocumentID, Path: "notes.md", Markdown: "é\r\né",
		Revision: req.Revision, Threads: []Thread{}, Presentation: &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada"}}
	var reads, writes atomic.Int32
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/document":
			reads.Add(1)
			json.NewEncoder(w).Encode(v)
		case "/api/threads":
			writes.Add(1)
			var a Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a.Instance != v.Instance ||
				a.ExpectedDocumentID == nil || *a.ExpectedDocumentID != v.DocumentID || a.Revision != "inspected" {
				t.Errorf("wrong preconditions: %+v, %v", a, err)
			}
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"error":"stale revision"}`)
		default:
			t.Error("unexpected request")
		}
	})
	_, err := Apply(t.Context(), url, Action{Op: "reply", ID: "existing", Revision: "inspected", Author: "Jo", Body: "reply"})
	if !errors.Is(err, ErrStale) || reads.Load() != 1 || writes.Load() != 1 {
		t.Fatalf("expected one guarded conflict, got %v (%d reads, %d writes)", err, reads.Load(), writes.Load())
	}
}

func TestPresentationReadRejectsAmbiguousBinding(t *testing.T) {
	req := reviewRequest()
	view := fmt.Sprintf(`{"path":"x.md","revision":%q,"markdown":"é\r\né","threads":[],"document_id":%q,"instance":%q,"presentation":{"review_id":%q,"title":"Title","author":"Author","cursor":0,"finished":false}}`, req.Revision, req.DocumentID, req.Instance, req.ReviewID)
	for _, change := range [][2]string{
		{`"instance":`, `"instance":"different","instance":`}, {req.Instance, ""}, {req.DocumentID, " "}, {req.ReviewID, "other"},
		{`"cursor":0,`, ""}, {`"cursor":0`, `"cursor":-1`}, {`,"finished":false`, ""}, {`false`, `true`},
		{`"Author"`, `" "`}, {`"Title"`, `"\ud800"`}, {`"Title"`, `"` + strings.Repeat("é", 2049) + `"`},
		{`"x.md"`, `"/private/x.md"`}, {`é`, `e`}, {`"presentation":`, `"presentation":null,"presentation":`},
	} {
		t.Run(change[0], func(t *testing.T) {
			body := strings.Replace(view, change[0], change[1], 1)
			url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
			if got, err := Read(t.Context(), url); err == nil || got.Presentation != nil || got.Markdown != "" {
				t.Fatalf("returned invalid presentation: %+v, %v", got, err)
			}
		})
	}
}

func submissionServer(t *testing.T, req review.Submission, post http.HandlerFunc) string {
	t.Helper()
	v := View{Instance: req.Instance, DocumentID: req.DocumentID, Path: "notes.md", Markdown: "é\r\né",
		Revision: req.Revision, Threads: []Thread{}, Presentation: &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada"}}
	return submissionServerFor(t, v, post)
}

func submissionServerFor(t *testing.T, v View, post http.HandlerFunc) string {
	t.Helper()
	var checked sync.Map
	return presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/document" {
			if !reflect.DeepEqual(r.Header.Values("Doct-Questions"), []string{"1"}) || !reflect.DeepEqual(r.Header.Values("Doct-Work"), []string{"1"}) || r.Header.Get("Doct-View") != "source" {
				t.Error("preflight did not request source, work and questions once")
			}
			checked.Store(r.RemoteAddr, true)
			json.NewEncoder(w).Encode(v)
			return
		}
		if _, ok := checked.LoadAndDelete(r.RemoteAddr); !ok {
			t.Error("submission did not use its preflight connection")
		}
		post(w, r)
	})
}

func TestPresentationSubmissionPreflight(t *testing.T) {
	for _, mode := range []string{"unchanged", "changed", "finished", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			req := reviewRequest()
			want := reviewReceipt(req)
			v := View{Instance: req.Instance, DocumentID: req.DocumentID, Path: "notes.md", Markdown: "é\r\né",
				Revision: req.Revision, Threads: []Thread{}, Presentation: &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada"}}
			switch mode {
			case "changed":
				v.Markdown = "new"
				v.Revision = (document.Snapshot{Markdown: []byte(v.Markdown)}).Revision()
			case "finished":
				v.Presentation.Finished, v.Presentation.Cursor = true, 4
			case "replaced":
				v.Instance = rand.Text()
			}
			var writes atomic.Int32
			url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					json.NewEncoder(w).Encode(v)
					return
				}
				writes.Add(1)
				var posted review.Submission
				if json.NewDecoder(r.Body).Decode(&posted) != nil || !reflect.DeepEqual(posted, req) {
					t.Error("submission changed after preflight")
				}
				json.NewEncoder(w).Encode(want)
			})
			got, err := SubmitReview(t.Context(), url, req, 0, false)
			if mode == "unchanged" {
				if err != nil || !reflect.DeepEqual(got, want) || writes.Load() != 1 {
					t.Fatalf("initial send: %v, %d writes", err, writes.Load())
				}
				return
			}
			reason := ErrStale
			if mode == "replaced" {
				reason = ErrAccess
			}
			if !errors.Is(err, reason) || writes.Load() != 0 {
				t.Fatalf("initial preflight: %v, %d writes", err, writes.Load())
			}
			got, err = SubmitReview(t.Context(), url, req, 0, true)
			if mode == "replaced" {
				if !errors.Is(err, ErrAccess) || writes.Load() != 0 {
					t.Fatalf("retry crossed a binding: %v, %d writes", err, writes.Load())
				}
			} else if err != nil || !reflect.DeepEqual(got, want) || writes.Load() != 1 {
				t.Fatalf("retry: %v, %d writes", err, writes.Load())
			}
		})
	}
}

func TestPresentationSubmissionCancellation(t *testing.T) {
	for _, phase := range []string{"preflight", "submission"} {
		t.Run(phase, func(t *testing.T) {
			req := reviewRequest()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			block := func(w http.ResponseWriter, r *http.Request) {
				if phase == "preflight" && r.Method != http.MethodGet {
					t.Error("transmitted work during canceled preflight")
				}
				io.Copy(io.Discard, r.Body)
				cancel()
				<-r.Context().Done()
			}
			var url string
			if phase == "preflight" {
				url = presentedServer(t, block)
			} else {
				url = submissionServer(t, req, block)
			}
			_, err := SubmitReview(ctx, url, req, 0, false)
			if !errors.Is(err, context.Canceled) || errors.Is(err, ErrSubmissionUncertain) != (phase == "submission") {
				t.Fatalf("unexpected cancellation outcome: %v", err)
			}
		})
	}
}

func TestPresentationLostReceiptRetriesOnlyOnRequest(t *testing.T) {
	for _, kind := range []string{"comments", "note", "finish"} {
		t.Run(kind, func(t *testing.T) {
			req := reviewRequest()
			if kind != "comments" {
				req.Comments = nil
			}
			if kind == "finish" {
				req.Finish, req.Note = true, ""
			}
			want := reviewReceipt(req)
			var attempts atomic.Int32
			url := submissionServer(t, req, func(w http.ResponseWriter, r *http.Request) {
				var got review.Submission
				if r.Method != http.MethodPost || r.URL.Path != "/api/review" || r.Header.Get("Content-Type") != "application/json" ||
					json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, req) {
					t.Errorf("wrong submission: %s %s, %+v", r.Method, r.URL, got)
				}
				if attempts.Add(1) == 1 {
					panic(http.ErrAbortHandler)
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				json.NewEncoder(w).Encode(want)
			})
			if got, err := SubmitReview(t.Context(), url, req, 0, false); !errors.Is(err, ErrSubmissionUncertain) || got.Cursor != 0 || attempts.Load() != 1 {
				t.Fatalf("lost receipt acknowledged or replayed: %+v, %v (%d attempts)", got, err, attempts.Load())
			}
			if got, err := SubmitReview(t.Context(), url, req, 0, true); err != nil || !reflect.DeepEqual(got, want) || attempts.Load() != 2 {
				t.Fatalf("retry: %+v, %v (%d attempts)", got, err, attempts.Load())
			}
		})
	}
}

func TestPresentationInvalidReceiptIsUncertain(t *testing.T) {
	req := reviewRequest()
	r := reviewReceipt(req)
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{r.Instance, "other"}, {r.Revision, "other"}, {r.ReviewID, "other"}, {r.DocumentID, "other"}, {r.SubmissionID, "other"},
		{r.ThreadIDs[0], ""}, {r.ThreadIDs[1], r.ThreadIDs[0]}, {`,"` + r.ThreadIDs[1] + `"`, ""},
		{r.ThreadIDs[0], r.DocumentID}, {r.ThreadIDs[0], r.ReviewID}, {`}`, `,"reply_ids":[]}`},
		{`}`, `,"reply_ids":["extra"]}`}, {`}`, `,"reply_ids":null}`},
		{`"finish":false,`, ""}, {`false`, `true`}, {`"cursor":3`, `"cursor":0`},
		{`"cursor":3`, `"cursor":1,"cursor":3`}, {`}`, `} {}`}, {`}`, `}` + strings.Repeat(" ", 64<<10)},
	} {
		t.Run(change[0], func(t *testing.T) {
			body := strings.Replace(string(data), change[0], change[1], 1)
			url := submissionServer(t, req, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, body)
			})
			if got, err := SubmitReview(t.Context(), url, req, 0, false); !errors.Is(err, ErrSubmissionUncertain) || got.Cursor != 0 || got.ThreadIDs != nil {
				t.Fatalf("accepted a malformed receipt: %+v, %v", got, err)
			}
		})
	}
}

func TestPresentationStatusAndNoRedirect(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{400, ErrInvalid}, {401, ErrAccess}, {403, ErrDenied}, {404, ErrPresentationUnavailable}, {409, ErrStale},
		{500, ErrSubmissionUncertain}, {503, ErrSubmissionUncertain}, {307, ErrSubmissionUncertain},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			var calls atomic.Int32
			req := reviewRequest()
			url := submissionServer(t, req, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Location", "/different-review")
				w.WriteHeader(tc.status)
				if calls.Add(1) == 1 && tc.status == 409 {
					io.WriteString(w, `{"error":"conflict","code":"submission_rejected"}`)
				} else if tc.status == 409 {
					io.WriteString(w, `{"error":"stale revision, submission conflict or finished review"}`)
				} else {
					io.WriteString(w, `{"error":"/private/details"}`)
				}
			})
			_, err := SubmitReview(t.Context(), url, req, 0, false)
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), fmt.Sprint(tc.status)) || strings.Contains(err.Error(), "private") ||
				calls.Load() != 1 || (tc.status == 409 || tc.status == 404) && errors.Is(err, ErrAccess) ||
				errors.Is(err, ErrSubmissionRejected) != (tc.status == 409) {
				t.Fatalf("unexpected or unsafe failure: %v (%d attempts)", err, calls.Load())
			}
			if tc.status == 409 {
				if _, err := SubmitReview(t.Context(), url, req, 0, false); !errors.Is(err, ErrAccess) || !errors.Is(err, ErrStale) {
					t.Fatalf("unrecognized conflict treated as an unchanged session: %v", err)
				}
			}
		})
	}
}

func TestPresentationNeverTransmitsInvalidOrRedirectedWork(t *testing.T) {
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) { t.Error("sent private work") })
	req := reviewRequest()
	for _, target := range []string{"plan.md", "http://192.0.2.1:80", "https://127.0.0.1:80", url + "/d/other", url + "?id=other"} {
		if _, err := SubmitReview(t.Context(), target, req, 0, false); !errors.Is(err, ErrAccess) {
			t.Fatalf("unsafe destination %q: %v", target, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := SubmitReview(ctx, url, req, 0, false); !errors.Is(err, context.Canceled) || errors.Is(err, ErrSubmissionUncertain) {
		t.Fatalf("canceled before sending: %v", err)
	}
	for _, note := range []string{"\xff", strings.Repeat("é", 1<<19)} {
		req.Note = note
		if _, err := SubmitReview(t.Context(), url, req, 0, false); !errors.Is(err, ErrInvalid) || errors.Is(err, ErrSubmissionUncertain) {
			t.Fatalf("invalid text: %v", err)
		}
	}
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	t.Setenv("DOCT_ORIGIN", "https://localhost")
	if _, err := SubmitReview(t.Context(), url, reviewRequest(), 0, false); !errors.Is(err, ErrAccess) {
		t.Fatalf("credential change allowed anonymous submission: %v", err)
	}
}
