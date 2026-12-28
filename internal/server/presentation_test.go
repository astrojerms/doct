//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/dirlock"
	registry "github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const presentedSource = "Intro\r\n# Plan\r\nCafé: worker\r\n# Plan\r\nCafé: worker"

func presentationSite(t *testing.T, validate func() error) *site {
	t.Helper()
	return presentationSiteSource(t, validate, "two plans.md", presentedSource)
}

func presentationSiteSource(t *testing.T, validate func() error, name, source string) *site {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newHandler(filepath.Join(dir, name), "127.0.0.1:7331")
	if err := os.WriteFile(s.path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	init, err := session.LocalApply(s.path, session.Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	store, err := review.NewStore(root, filepath.Base(s.path), init.DocumentID, false, validate)
	if err != nil {
		t.Fatal(err)
	}
	s.presentation, err = newPresentation(store, session.Presentation{ReviewID: rand.Text(), Title: "<Design>", Author: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func batchFor(v session.View) review.Submission {
	return review.Submission{
		ReviewID: v.Presentation.ReviewID, DocumentID: v.DocumentID, Instance: v.Instance, Revision: v.Revision,
		SubmissionID: rand.Text(), Author: "Jo", Note: "Review both",
		Comments: []review.DraftComment{
			{Start: strings.LastIndex(v.Markdown, "worker"), Quote: "worker", Body: "Second?"},
			{Start: 0, Quote: "Intro", Body: "First?"},
		},
	}
}

func batchBody(t *testing.T, req review.Submission) string {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func submitBatch(t *testing.T, s *site, req review.Submission, status int) review.Receipt {
	t.Helper()
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), status)
	var receipt review.Receipt
	if status == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil {
			t.Fatal(err)
		}
		if receipt.ReviewID != req.ReviewID || receipt.DocumentID != req.DocumentID || receipt.Instance != req.Instance ||
			receipt.Revision != req.Revision || receipt.SubmissionID != req.SubmissionID || receipt.Finish != req.Finish ||
			receipt.ThreadIDs == nil || len(receipt.ThreadIDs) != len(req.Comments) || !strings.Contains(w.Body.String(), `"finish":`) ||
			len(receipt.ReplyIDs) != len(req.Replies) || strings.Contains(w.Body.String(), `"reply_ids":`) != (len(req.Replies) > 0) {
			t.Fatalf("misbound receipt: %s", w.Body)
		}
	}
	return receipt
}

// Keep all recorder access in the handler goroutine. A flushed frame is the
// barrier for making the next change, not a sampled length of the live body.
type presentationEvents struct {
	*httptest.ResponseRecorder
	frames chan string
	ctx    context.Context
}

func (e *presentationEvents) Flush() {
	e.ResponseRecorder.Flush()
	select {
	case e.frames <- e.Body.String():
	case <-e.ctx.Done():
	}
	e.Body.Reset()
}

func observePresentation(t *testing.T, s *site) <-chan string {
	t.Helper()
	events := &presentationEvents{httptest.NewRecorder(), make(chan string), t.Context()}
	r := httptest.NewRequestWithContext(events.ctx, "GET", s.origin+"/api/events", nil)
	go func() {
		defer close(events.frames)
		s.ServeHTTP(events, r)
	}()
	t.Cleanup(func() {
		// t.Context is canceled before cleanup. Join the subscriber and its
		// watcher before the fixture releases the bound directory.
		for range events.frames {
		}
	})
	expectPresentationChange(t, events.frames)
	return events.frames
}

func expectPresentationChange(t *testing.T, frames <-chan string) {
	t.Helper()
	select {
	case frame := <-frames:
		if frame != "data: changed\n\n" {
			t.Fatalf("expected single-file invalidation only: %q", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("missing change notification")
	}
}

func TestPresentationHTMLSubmitsExactRangeWithoutOutline(t *testing.T) {
	const quote = "Café <em>worker</em> again"
	const source = "<h1>Real title</h1>\r\n\r\n# Not a Markdown heading\r\n\r\n" +
		"```doct-question\r\nversion: 1\r\nid: choice\r\nkind: approve\r\nprompt: Ready?\r\n```\r\n\r\n" +
		"```mermaid\r\nflowchart LR\r\nA --> B\r\n```\r\n\r\n" +
		"<p>" + quote + "</p>\r\n<p>" + quote + "</p>\r\n"
	s := presentationSiteSource(t, nil, "two plans.HTM", source)
	r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
	r.Header.Set("Doct-Questions", "1")
	w := request(t, s, r, 200)
	var v struct {
		session.View
		Headings json.RawMessage `json:"headings"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Markdown != source || v.Presentation == nil || v.HTML == "" || v.Headings != nil ||
		v.QuestionScan != "unsupported" || len(v.Questions) != 0 || len(v.Artifacts) != 0 {
		t.Fatalf("HTML snapshot was not projected as passive source: %s", w.Body)
	}
	start := strings.LastIndex(source, quote)
	req := batchFor(v.View)
	req.Comments = []review.DraftComment{{Start: start, Quote: quote, Body: "The second occurrence"}}
	receipt := submitBatch(t, s, req, 200)
	v.View = getView(t, s)
	if len(v.Threads) != 1 {
		t.Fatalf("wrong discussions: %+v", v.Threads)
	}
	thread := v.Threads[0]
	if thread.ID != receipt.ThreadIDs[0] || thread.Anchor.Revision != receipt.Revision ||
		thread.Anchor.Quote != quote || thread.Location.State != "attached" ||
		*thread.Location.Start != start || *thread.Location.End != start+len(quote) {
		t.Fatalf("wrong submitted range: %+v", thread)
	}
	f, err := review.Load(s.path)
	if err != nil {
		t.Fatal(err)
	}
	item := f.Deliveries[0].Items[0]
	if item.SectionID != "preamble" || item.SectionStart != 0 {
		t.Fatalf("HTML acquired Markdown section evidence: %+v", item)
	}
}

func TestPresentationHTTPDiscussionAndEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := presentationSite(t, nil)
		before := sidecar(t, s)
		v := getView(t, s)
		if v.Presentation == nil || *v.Presentation != s.presentation.meta || v.Instance != s.instance || v.Actor != nil ||
			v.DocumentID != s.presentation.store.DocumentID() || v.Markdown != presentedSource || v.Path != filepath.Base(s.path) || v.HTML == "" {
			t.Fatalf("wrong initial presentation: %+v", v)
		}
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.Header.Set("Doct-View", "source")
		var raw session.View
		w := request(t, s, r, 200)
		if strings.Contains(w.Body.String(), `"submission_key"`) || strings.Contains(w.Body.String(), `"work"`) {
			t.Fatal("source snapshot added a field to the strict legacy schema")
		}
		r.Header.Set("Doct-Work", "1")
		r.Header.Set("Doct-Questions", "1")
		w = request(t, s, r, 200)
		v.HTML = ""
		v.Presentation.SubmissionKey = ""
		if json.Unmarshal(w.Body.Bytes(), &raw) != nil || !reflect.DeepEqual(v, raw) || sidecar(t, s) != before {
			t.Fatal("source-only read changed the snapshot or sidecar")
		}
		events := observePresentation(t, s)
		req := batchFor(v)
		receipt := submitBatch(t, s, req, 200)
		expectPresentationChange(t, events)
		v = getView(t, s)
		if receipt.Cursor != 1 || v.Presentation.Cursor != 1 || v.Presentation.Finished || len(v.Threads) != 2 ||
			v.Threads[0].ID != receipt.ThreadIDs[0] || v.Threads[1].ID != receipt.ThreadIDs[1] ||
			v.Threads[0].Messages[0].Author != req.Author || v.Threads[0].Anchor.Start != req.Comments[0].Start {
			t.Fatalf("wrong published review: %+v", v)
		}
		file, err := review.Load(s.path)
		if err != nil || len(file.Deliveries) != 1 || len(file.Deliveries[0].Items) != 2 {
			t.Fatalf("missing delivery: %v", err)
		}
		items := file.Deliveries[0].Items
		if !strings.HasSuffix(items[0].SectionID, "-2") || items[0].SectionStart != strings.LastIndex(presentedSource, "# Plan") ||
			items[1].SectionID != "preamble" || items[1].SectionStart != 0 {
			t.Fatalf("wrong reviewed sections: %+v", items)
		}
		finish := req
		finish.SubmissionID, finish.Finish, finish.Comments, finish.Note = rand.Text(), true, nil, ""
		if got := submitBatch(t, s, finish, 200); got.Cursor != 2 {
			t.Fatalf("wrong finish: %+v", got)
		}
		expectPresentationChange(t, events)
		reply := session.Action{Op: "reply", ID: receipt.ThreadIDs[0], Author: "Ada", Body: "Answer", ExpectedDocumentID: &v.DocumentID}
		applyAs(t, s, "", session.View{Revision: v.Revision}, reply, 400)
		applyAs(t, s, "", session.View{Revision: v.Revision, Instance: rand.Text()}, reply, 409)
		other := "replacement"
		reply.ExpectedDocumentID = &other
		applyAs(t, s, "", v, reply, 409)
		reply.ExpectedDocumentID = &v.DocumentID
		posted := applyAs(t, s, "", v, reply, 200)
		expectPresentationChange(t, events)
		applyAs(t, s, "", v, session.Action{Op: "accept"}, 403)
		applyAs(t, s, "", v, session.Action{Op: "purge"}, 403)
		applyAs(t, s, "", v, session.Action{Op: "init"}, 403)
		after := getView(t, s)
		if len(posted.Messages) != 2 || posted.Messages[1].Body != reply.Body || after.Presentation.Cursor != 2 ||
			!after.Presentation.Finished || after.Markdown != presentedSource || after.Threads[0].Status != "open" {
			t.Fatal("finish or immediate reply changed review semantics")
		}
		ordinary := newHandler(s.path, s.host)
		if got := getView(t, ordinary); got.Presentation != nil || len(got.Threads[0].Messages) != 2 {
			t.Fatal("historical deliveries changed ordinary serving")
		}
		submitBatch(t, ordinary, req, 404)
	})
}

func TestPresentationHTTPRejectsMalformedAndUnscopedRequests(t *testing.T) {
	s := presentationSite(t, nil)
	v := getView(t, s)
	req := batchFor(v)
	valid := batchBody(t, req)
	before := sidecar(t, s)
	protected, _ := sharedSite(t)
	workspace := serveReviews(t, false)
	for _, other := range []*site{newSite(t), protected, workspace.site} {
		submitBatch(t, other, req, 404)
	}
	workspace.call(t, "/d/A/api/review", "", valid, 404, nil)
	for _, route := range []string{"/api/login", "/api/workspace", "/api/logout"} {
		request(t, s, browserPost(s, route, valid, nil), 404)
	}
	request(t, s, httptest.NewRequest("GET", s.origin+"/api/review", nil), 405)
	request(t, s, browserPost(s, "/api/review?path=other.md", valid, nil), 400)
	for _, tc := range []struct {
		header, value string
		status        int
	}{{"Origin", "https://other.test", 403}, {"Sec-Fetch-Site", "cross-site", 403}, {"Content-Type", "text/plain", 415}} {
		r := browserPost(s, "/api/review", valid, nil)
		r.Header.Set(tc.header, tc.value)
		request(t, s, r, tc.status)
	}
	for _, bad := range []string{
		valid + "{}", `{"path":"other.md",` + valid[1:], `{"review_id":"duplicate",` + valid[1:],
		strings.Replace(valid, `"start":0,`, "", 1), strings.Replace(valid, `"start":0`, `"start":null`, 1),
		strings.Replace(valid, `"start":0`, `"start":0,"START":0`, 1), strings.Replace(valid, `"start":0`, `"start":1`, 1),
		strings.Replace(valid, `"Intro"`, `"\ud800"`, 1), strings.Replace(valid, `"Intro"`, `"Intro","id":"forged"`, 1),
		strings.Replace(valid, `"Intro"`, `"worker"`, 1), strings.Replace(valid, `"First?"`, `" "`, 1),
		strings.Replace(valid, req.SubmissionID, "short", 1), `{"finish":true,` + valid[1:],
	} {
		request(t, s, browserPost(s, "/api/review", bad, nil), 400)
	}
	for _, key := range []string{req.ReviewID, req.DocumentID, req.Instance, req.Revision} {
		request(t, s, browserPost(s, "/api/review", strings.Replace(valid, key, "", 1), nil), 400)
		request(t, s, browserPost(s, "/api/review", strings.Replace(valid, key, rand.Text(), 1), nil), 409)
	}
	atLimit := valid + strings.Repeat(" ", maxRequest-len(valid))
	request(t, s, browserPost(s, "/api/review", atLimit+" ", nil), 413)
	if sidecar(t, s) != before {
		t.Fatal("invalid request published part of a batch")
	}
	request(t, s, browserPost(s, "/api/review", atLimit, nil), 200)
}

func TestPresentationHTTPConcurrentReplayAndFinish(t *testing.T) {
	s := presentationSite(t, nil)
	v := getView(t, s)
	req := batchFor(v)
	race := func(a, b review.Submission) [2]*httptest.ResponseRecorder {
		t.Helper()
		start, done := make(chan struct{}), make(chan struct{})
		var results [2]*httptest.ResponseRecorder
		for i, q := range []review.Submission{a, b} {
			r := browserPost(s, "/api/review", batchBody(t, q), nil)
			results[i] = httptest.NewRecorder()
			go func() {
				<-start
				s.ServeHTTP(results[i], r)
				done <- struct{}{}
			}()
		}
		close(start)
		<-done
		<-done
		return results
	}
	both := race(req, req)
	if both[0].Code != 200 || both[1].Code != 200 || both[0].Body.String() != both[1].Body.String() {
		t.Fatalf("retries returned different outcomes: %s and %s", both[0].Body, both[1].Body)
	}
	first := submitBatch(t, s, req, 200)
	if first.Cursor != 1 || len(getView(t, s).Threads) != 2 {
		t.Fatal("duplicate publication")
	}
	collision := req
	collision.Note = "Changed intent"
	submitBatch(t, s, collision, 409)
	next, finish := req, req
	next.SubmissionID = rand.Text()
	finish.SubmissionID, finish.Finish, finish.Note, finish.Comments = rand.Text(), true, "", nil
	competing := race(next, finish)
	cursor, threads := 2, 2
	if competing[0].Code == 200 {
		cursor, threads = 3, 4
	} else if competing[0].Code != 409 {
		t.Fatalf("unexpected send outcome %d: %s", competing[0].Code, competing[0].Body)
	}
	after := getView(t, s)
	if competing[1].Code != 200 || !after.Presentation.Finished || after.Presentation.Cursor != cursor || len(after.Threads) != threads {
		t.Fatalf("non-atomic send/finish: %s, %s, %+v", competing[0].Body, competing[1].Body, after.Presentation)
	}
	if err := os.WriteFile(s.path, []byte(presentedSource+"!"), 0600); err != nil {
		t.Fatal(err)
	}
	before := sidecar(t, s)
	if got := submitBatch(t, s, req, 200); !reflect.DeepEqual(got, first) {
		t.Fatalf("wrong replay after finish and source edit: %+v", got)
	}
	if got := submitBatch(t, s, finish, 200); got.Cursor != cursor {
		t.Fatalf("finish replayed at %d", got.Cursor)
	}
	submitBatch(t, s, batchFor(getView(t, s)), 409)
	resumed := newHandler(s.path, s.host)
	resumed.presentation = s.presentation
	submitBatch(t, resumed, req, 409)
	req.Instance, first.Instance = resumed.instance, resumed.instance
	if got := submitBatch(t, resumed, req, 200); !reflect.DeepEqual(got, first) || sidecar(t, s) != before {
		t.Fatal("resume replay changed a committed operation")
	}
}

func presentationLease(t *testing.T, s *site) *registry.Lease {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	meta := s.presentation.meta
	lease, err := registry.Prepare(s.path, nil, meta.Title, meta.Author, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lease.Close() })
	// Keep the site's validation hook on the same source and review.
	lease.Store = s.presentation.store
	return lease
}

func TestPresentationCancelDuringActivation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var activating bool
	s := presentationSite(t, func() error {
		if activating {
			// Cancellation after lock acquisition, during the final read.
			cancel()
		}
		return nil
	})
	lease := presentationLease(t, s)
	activating = true
	err := ServePresentation(ctx, lease, PresentationConfig{}, nil, func(string, string, string) error {
		return errors.New("advertised a canceled presentation")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled startup, got %v", err)
	}
	if records, err := registry.List(); err != nil || len(records) != 0 {
		t.Fatalf("registered a canceled presentation: %+v, %v", records, err)
	}
}

func TestPresentationBlockedPorts(t *testing.T) {
	lease := presentationLease(t, presentationSite(t, nil))
	for _, addr := range []string{"127.0.0.1:6000", "localhost:10080", "[::1]:6668", "127.0.0.1:22"} {
		err := ServePresentation(t.Context(), lease, PresentationConfig{Config: Config{Addr: addr}}, nil, func(string, string, string) error {
			t.Errorf("advertised blocked destination %s", addr)
			return errors.New("unexpected readiness")
		})
		if err == nil || !strings.Contains(err.Error(), "browser") {
			t.Errorf("%s: expected browser port diagnostic, got %v", addr, err)
		}
	}
}

func TestPresentationAssignedPort(t *testing.T) {
	for _, port := range []int{0, 77, 4190, 6000, 6566, 6665, 6669, 10080} {
		if checkBrowserPort(port) == nil {
			t.Errorf("allowed browser destination on port %d", port)
		}
	}
	for _, port := range []int{80, 5999, 6001, 6664, 6670, 7331, 10081, 65535} {
		if err := checkBrowserPort(port); err != nil {
			t.Error(err)
		}
	}
}

func TestPresentationHTTPCheckedRejection(t *testing.T) {
	s := presentationSite(t, nil)
	req := batchFor(getView(t, s))
	submitBatch(t, s, req, 200)
	before := sidecar(t, s)
	check := func(q review.Submission, status int, rejected bool) {
		t.Helper()
		w := request(t, s, browserPost(s, "/api/review", batchBody(t, q), nil), status)
		if strings.Contains(w.Body.String(), `"code":"submission_rejected"`) != rejected || sidecar(t, s) != before {
			t.Fatalf("expected checked rejection=%v and unchanged review, got %s", rejected, w.Body)
		}
	}
	other := req
	other.Instance = rand.Text()
	check(other, 409, false)
	other = req
	other.Author = ""
	check(other, 400, false)
	other = req
	other.Note = "Different intent"
	check(other, 409, true)
	other.SubmissionID = rand.Text()
	other.Comments = []review.DraftComment{{Start: 0, Quote: "worker", Body: "Wrong passage"}}
	check(other, 400, true)
}

func TestPresentationHTTPStagingDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	s := presentationSite(t, nil)
	req := batchFor(getView(t, s))
	before := sidecar(t, s)
	dir := filepath.Dir(s.path)
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), http.StatusForbidden)
	if !strings.Contains(w.Body.String(), `"code":"submission_rejected"`) || sidecar(t, s) != before {
		t.Fatalf("expected definite rejection without publication: %s", w.Body)
	}
}

func TestPresentationHTTPStagedFailure(t *testing.T) {
	var dir string
	s := presentationSite(t, func() error {
		if dir != "" {
			stages, err := filepath.Glob(filepath.Join(dir, ".doct-*"))
			if err != nil {
				t.Fatal(err)
			}
			if len(stages) != 0 {
				return errors.New("private path")
			}
		}
		return nil
	})
	dir = filepath.Dir(s.path)
	req := batchFor(getView(t, s))
	before := sidecar(t, s)
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), http.StatusInternalServerError)
	if !strings.Contains(w.Body.String(), `"code":"submission_rejected"`) || strings.Contains(w.Body.String(), "private path") || sidecar(t, s) != before {
		t.Fatalf("expected definite write failure before rename: %s", w.Body)
	}
}

func TestPresentationHTTPReviewCapacity(t *testing.T) {
	s := presentationSite(t, nil)
	req := batchFor(getView(t, s))
	// Leave room for a small batch, but not a larger, otherwise valid note.
	_, err := session.LocalApply(s.path, session.Action{
		Op: "comment", Author: "Ada", Quote: "Intro",
		Body: strings.Repeat("x", review.MaxSharedBytes-(16<<10)),
	})
	if err != nil {
		t.Fatal(err)
	}
	before := sidecar(t, s)
	req.Note = strings.Repeat("n", 32<<10)
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), `"code":"submission_rejected"`) || !strings.Contains(w.Body.String(), review.ErrReviewCapacity.Error()) {
		t.Fatalf("missing checked capacity rejection: %s", w.Body)
	}
	if sidecar(t, s) != before {
		t.Fatal("oversized candidate changed the review")
	}
	req.Note = "Shorter note"
	req.SubmissionID = rand.Text()
	if got := submitBatch(t, s, req, http.StatusOK); got.Cursor != 1 {
		t.Fatal("rejected batch advanced the cursor")
	}
}

func TestPresentationHTTPInterruptedPublication(t *testing.T) {
	var access error
	var published string
	s := presentationSite(t, func() error {
		if published != "" {
			// Revoke after atomic replacement, before confirmation. Externally
			// visible publication, not a count of internal checks, is the barrier.
			data, err := os.ReadFile(published)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), `"deliveries"`) {
				return review.ErrDenied
			}
		}
		return access
	})
	req := batchFor(getView(t, s))
	before := sidecar(t, s)
	for _, tc := range []struct {
		err    error
		status int
	}{{review.ErrBusy, 503}, {review.ErrDenied, 403}, {os.ErrPermission, 403}, {errors.New("private path"), 404}} {
		access = tc.err
		request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), tc.status)
		w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), tc.status)
		if strings.Contains(w.Body.String(), "submission_rejected") {
			t.Fatal("failure before reconciliation ruled out an earlier publication")
		}
	}
	access = nil
	if err := os.WriteFile(s.path+".doct.txn", []byte("pending acceptance"), 0600); err != nil {
		t.Fatal(err)
	}
	submitBatch(t, s, req, 500)
	if marker, err := os.ReadFile(s.path + ".doct.txn"); err != nil || string(marker) != "pending acceptance" || sidecar(t, s) != before {
		t.Fatal("interrupted acceptance or other failure wrote review data")
	}
	if err := os.Remove(s.path + ".doct.txn"); err != nil {
		t.Fatal(err)
	}
	published = s.path + ".doct.json"
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), 500)
	if strings.Contains(w.Body.String(), "submission_rejected") {
		t.Fatal("post-publication error repudiated a committed submission")
	}
	published = ""
	committed := sidecar(t, s)
	if got := submitBatch(t, s, req, 200); got.Cursor != 1 || sidecar(t, s) != committed {
		t.Fatal("lost confirmation caused a second publication")
	}

	// The same operation ID cannot retrieve a receipt from a replaced pair.
	replacement := sidecar(t, presentationSite(t, nil))
	if err := os.WriteFile(s.path+".doct.json", []byte(replacement), 0600); err != nil {
		t.Fatal(err)
	}
	submitBatch(t, s, req, 404)
	if sidecar(t, s) != replacement {
		t.Fatal("replayed against replacement")
	}
}

func TestPresentationHTTPReplacementEndsStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := presentationSite(t, nil)
		events := observePresentation(t, s)
		replacement := sidecar(t, presentationSite(t, nil))
		if err := os.WriteFile(s.path+".doct.json", []byte(replacement), 0600); err != nil {
			t.Fatal(err)
		}
		request(t, s, httptest.NewRequest("GET", s.origin+"/api/events", nil), 404)
		request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 404)
		select {
		case frame, open := <-events:
			if open {
				t.Fatalf("disclosed an event for the replacement: %q", frame)
			}
		case <-time.After(time.Second):
			t.Fatal("stream stayed open after replacement")
		}
	})
}

func TestPresentationHTTPHeldLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := presentationSite(t, nil)
		v := getView(t, s)
		before := sidecar(t, s)
		lock, err := dirlock.Lock(filepath.Dir(s.path))
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		postWhileLocked := func(r *http.Request) <-chan int {
			t.Helper()
			status := make(chan int, 1)
			go func() {
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				status <- w.Code
			}()
			synctest.Wait()
			select {
			case got := <-status:
				t.Fatalf("write bypassed the directory lock: %d", got)
			default:
			}
			return status
		}
		expectStatus := func(status <-chan int, want int, within time.Duration) {
			t.Helper()
			select {
			case got := <-status:
				if got != want {
					t.Fatalf("got HTTP %d, want %d", got, want)
				}
			case <-time.After(within):
				t.Fatalf("still waiting for HTTP %d", want)
			}
		}
		body := batchBody(t, batchFor(v))
		ctx, cancel := context.WithCancel(t.Context())
		batch := postWhileLocked(browserPost(s, "/api/review", body, nil).WithContext(ctx))
		ordinary := postWhileLocked(post(s, `{"op":"highlight","author":"Jo","quote":"Intro","revision":"`+v.Revision+`","instance":"`+v.Instance+`"}`).WithContext(ctx))
		cancel()
		expectStatus(batch, 503, time.Second)
		expectStatus(ordinary, 503, time.Second)
		timed := postWhileLocked(browserPost(s, "/api/review", body, nil))
		expectStatus(timed, 503, 6*time.Second)
		stale := postWhileLocked(browserPost(s, "/api/review", body, nil))
		if err := os.WriteFile(s.path, []byte(presentedSource+"!"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := lock.Close(); err != nil {
			t.Fatal(err)
		}
		expectStatus(stale, 409, time.Second)
		if sidecar(t, s) != before {
			t.Fatal("delayed or canceled request published after an editor save")
		}
	})
}

func TestPresentationServeDrainsFinish(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var marker string
	s := presentationSite(t, func() error {
		if marker != "" {
			data, err := os.ReadFile(marker)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), `"finish": true`) {
				// Trigger the host's stop exactly after commit, while the
				// receipt is still being authorized by the handler.
				cancel()
			}
		}
		return nil
	})
	initial := getView(t, s)
	marker = s.path + ".doct.json"
	lease := presentationLease(t, s)
	for _, addr := range []string{"0.0.0.0:0", "example.org:80", "[::]:0"} {
		if err := ServePresentation(ctx, lease, PresentationConfig{Config: Config{Addr: addr}}, nil, func(string, string, string) error {
			t.Error("advertised a non-loopback presentation")
			return nil
		}); err == nil {
			t.Fatal("accepted non-loopback address")
		}
	}
	rejected := errors.New("activation failed")
	if err := ServePresentation(ctx, lease, PresentationConfig{}, nil, func(string, string, string) error { return rejected }); !errors.Is(err, rejected) {
		t.Fatalf("startup failure: %v", err)
	}
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() {
		done <- ServePresentation(ctx, lease, PresentationConfig{}, nil, func(url, revision, instance string) error {
			if revision != initial.Revision || !strings.HasPrefix(url, "http://127.0.0.1:") {
				return errors.New("incorrect launch snapshot")
			}
			ready <- url
			return nil
		})
	}()
	var url string
	select {
	case url = <-ready:
	case err := <-done:
		t.Fatalf("startup: %v", err)
	case <-ctx.Done():
		t.Fatal("missing readiness")
	}
	// The client remains connected independently of the server's stop signal.
	client, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	v, err := session.Read(client, url)
	if err != nil || v.Presentation == nil || v.Presentation.ReviewID != lease.ReviewID {
		t.Fatalf("cannot read ready presentation: %v", err)
	}
	finish := batchFor(v)
	finish.Finish, finish.Note, finish.Comments = true, "", nil
	got, err := session.SubmitReview(client, url, finish, v.Presentation.Cursor, false)
	if err != nil || !got.Finish || got.Cursor != 1 {
		t.Fatalf("lost receipt on shutdown: %+v, %v", got, err)
	}
	select {
	case err := <-done:
		if err != nil || !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatalf("server did not exit on finish: %v, %v", err, ctx.Err())
		}
	case <-client.Done():
		t.Fatal("shutdown blocked")
	}
	if _, _, err := lease.Store.Read(nil); err != nil {
		t.Fatalf("server closed borrowed descriptors: %v", err)
	}
}
