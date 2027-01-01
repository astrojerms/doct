//go:build darwin || linux

package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/dirlock"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func presentationPolicy(t *testing.T, data string) (string, privateOpener) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "access.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := boundfs.Open(dir, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return path, root.OpenPrivate
}

func TestProtectedPresentationAccessPolicy(t *testing.T) {
	token := rand.Text() + rand.Text()
	policy := func(role, more string) string {
		return fmt.Sprintf(`{"users":[{"name":"Jo","role":%q,"token":%q%s}]}`, role, token, more)
	}
	for _, tc := range []struct {
		name, data string
		allowed    bool
	}{
		{"reader", policy("reader", ""), true},
		{"commenter", policy("commenter", ""), true},
		{"finisher", policy("commenter", `,"review_finish":true`), true},
		{"reader finish", policy("reader", `,"review_finish":true`), false},
		{"wrong finish type", policy("commenter", `,"review_finish":"true"`), false},
		{"editor", policy("editor", ""), false},
		{"source write", policy("commenter", `,"source_write":true`), false},
		{"document grants", policy("reader", `,"documents":["draft"]`), false},
		{"agent", fmt.Sprintf(`{"agents":[{"name":"bot","token":%q,"grants":[{"document_id":"draft","role":"reader"}]}]}`, token), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, open := presentationPolicy(t, tc.data)
			_, err := readPresentationAccess(path, open, "desk.example.org")
			if (err == nil) != tc.allowed || err != nil && strings.Contains(err.Error(), token) {
				t.Fatalf("unexpected policy result: %v", err)
			}
		})
	}
	for _, field := range []string{`,"review_finish":true`, `,"review_finish":false`} {
		path, _ := presentationPolicy(t, policy("commenter", field))
		if _, err := readAccessFor(path, nil); err == nil {
			t.Fatal("ordinary serve accepted a presentation-only field")
		}
	}
	path, open := presentationPolicy(t, policy("commenter", ""))
	if _, err := readPresentationAccess(path, open, "title with "+token); err == nil || strings.Contains(err.Error(), token) {
		t.Fatal("did not reject a credential in a public presentation label safely")
	}
}

func protectedPresentationSite(t *testing.T, base *site, policy string) (*site, string) {
	t.Helper()
	path, open := presentationPolicy(t, policy)
	s := newHandler(base.path, "desk.example.org:8443")
	s.presentation = base.presentation
	a, err := readPresentationAccess(path, open, s.host)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.protect(a, s.presentation.store.DocumentID()); err != nil {
		t.Fatal(err)
	}
	return s, path
}

func protectedPresentationView(t *testing.T, s *site, cookie *http.Cookie, token string, source bool) session.View {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, s.origin+"/api/document", nil)
	if cookie != nil {
		r.AddCookie(cookie)
	} else {
		bearer(r, token)
	}
	if source {
		r.Header.Set("Doct-View", "source")
	}
	w := request(t, s, r, http.StatusOK)
	var v session.View
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || v.Actor == nil || v.Instance == "" || v.Markdown != presentedSource ||
		(source && v.Presentation != nil) || (!source && (v.Presentation == nil || v.Presentation.CanFinish == nil || v.Presentation.ReviewerID == "")) {
		t.Fatalf("invalid protected document projection: %s", w.Body)
	}
	return v
}

func protectedSubmission(t *testing.T, s *site, req review.Submission, c *http.Cookie, want int) review.Receipt {
	t.Helper()
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), c), want)
	var receipt review.Receipt
	if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil || (want == http.StatusOK && (receipt.Instance != req.Instance || receipt.SubmissionID != req.SubmissionID)) ||
		(want != http.StatusOK && (receipt.Cursor != 0 || receipt.ThreadIDs != nil)) {
		t.Fatalf("unexpected submission response: %s", w.Body)
	}
	return receipt
}

func TestProtectedPresentationBrowserIdentity(t *testing.T) {
	noIdentity := func(w *httptest.ResponseRecorder) {
		t.Helper()
		for _, header := range []string{"Doct-Reviewer-ID", "Doct-Listener", "Doct-Login-Order"} {
			if len(w.Header().Values(header)) != 0 {
				t.Fatalf("unexpected %s on response", header)
			}
		}
	}
	ordinary, users := sharedSite(t)
	loginBody := func(token string) string { return fmt.Sprintf(`{"token":%q}`, token) }
	ordinaryLogin := request(t, ordinary, browserPost(ordinary, "/api/login", loginBody(users.reader), nil), http.StatusOK)
	noIdentity(ordinaryLogin)
	read := httptest.NewRequest(http.MethodGet, ordinary.origin+"/api/document", nil)
	ordinaryCookie := ordinaryLogin.Result().Cookies()[0]
	read.AddCookie(ordinaryCookie)
	ordinaryDoc := request(t, ordinary, read, http.StatusOK)
	noIdentity(ordinaryDoc)
	var ordinaryView session.View
	if err := json.Unmarshal(ordinaryDoc.Body.Bytes(), &ordinaryView); err != nil {
		t.Fatal(err)
	}
	noIdentity(request(t, ordinary, browserPost(ordinary, "/api/presence", roomBody(t, ordinaryView, "", ""), ordinaryCookie), http.StatusOK))

	base := presentationSite(t, nil)
	var previous, listener string
	for range 2 {
		// Rotate only the credential, keeping the name, role, review and origin.
		token := rand.Text() + rand.Text()
		policy := fmt.Sprintf(`{"users":[{"name":"Jo","role":"commenter","token":%q}]}`, token)
		s, _ := protectedPresentationSite(t, base, policy)
		w := request(t, s, browserPost(s, "/api/login", loginBody(token), nil), http.StatusOK)
		cookie := w.Result().Cookies()[0]
		id := w.Header().Get("Doct-Reviewer-ID")
		view := protectedPresentationView(t, s, cookie, "", false)
		if id != view.Presentation.ReviewerID || id == previous {
			t.Fatal("login did not identify the credential for this presentation")
		}
		previous = id
		if marker := w.Header().Get("Doct-Listener"); marker == "" || marker == listener || marker == view.Instance {
			t.Fatal("listener marker missing, reused after restart or tied to the browser login")
		} else {
			listener = marker
		}
		checkLogin := func(w *httptest.ResponseRecorder, order string) {
			t.Helper()
			h := w.Header()
			if h.Get("Doct-Reviewer-ID") != id || h.Get("Doct-Listener") != listener || h.Get("Doct-Login-Order") != order {
				t.Fatalf("response did not identify login %s on this listener", order)
			}
		}
		checkLogin(w, "1")
		noIdentity(request(t, s, browserPost(s, "/api/login", loginBody(rand.Text()+rand.Text()), nil), http.StatusUnauthorized))
		second := request(t, s, browserPost(s, "/api/login", loginBody(token), nil), http.StatusOK)
		checkLogin(second, "2")
		doc := func() *http.Request { return httptest.NewRequest(http.MethodGet, s.origin+"/api/document", nil) }
		browser := func() *http.Request {
			r := doc()
			r.AddCookie(cookie)
			return r
		}
		// Two concurrent logins for one credential retain their own order.
		newer := doc()
		newer.AddCookie(second.Result().Cookies()[0])
		checkLogin(request(t, s, newer, http.StatusOK), "2")
		checkLogin(request(t, s, browser(), http.StatusOK), "1")
		source := browser()
		source.Header.Set("Doct-View", "source")
		for _, r := range []*http.Request{source, bearer(doc(), token)} {
			noIdentity(request(t, s, r, http.StatusOK))
		}
		join := func() *http.Request {
			return browserPost(s, "/api/presence", roomBody(t, view, "", ""), cookie)
		}
		checkLogin(request(t, s, join(), http.StatusOK), "1")
		bearerView := protectedPresentationView(t, s, nil, token, false)
		noIdentity(request(t, s, bearer(browserPost(s, "/api/presence", roomBody(t, bearerView, "", ""), nil), token), http.StatusOK))
		if err := os.Rename(s.path, s.path+".saved"); err != nil {
			t.Fatal(err)
		}
		checkLogin(request(t, s, browser(), http.StatusNotFound), "1")
		checkLogin(request(t, s, join(), http.StatusNotFound), "1")
		sourceJoin := join()
		sourceJoin.Header.Set("Doct-View", "source")
		noIdentity(request(t, s, sourceJoin, http.StatusNotFound))
		noIdentity(request(t, s, browserPost(s, "/api/logout", `{}`, cookie), http.StatusOK))
		noIdentity(request(t, s, browser(), http.StatusUnauthorized))
		noIdentity(request(t, s, join(), http.StatusUnauthorized))
		if err := os.Rename(s.path+".saved", s.path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProtectedHTMLArtifactReview(t *testing.T) {
	const prefix = "<p>Café</p>\r\n"
	const original = `<figure data-doct-artifact="flow"><figcaption>Before</figcaption></figure>`
	const changed = `<figure data-doct-artifact="flow"><figcaption>After</figcaption></figure>`
	base := presentationSiteSource(t, nil, "plan.HTM", prefix+original)
	readerToken, commenterToken := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	policy := fmt.Sprintf(`{"users":[{"name":"Ray","role":"reader","token":%q},{"name":"Jo","role":"commenter","token":%q}]}`, readerToken, commenterToken)
	s, _ := protectedPresentationSite(t, base, policy)
	reader, commenter := login(t, s, readerToken, nil), login(t, s, commenterToken, nil)

	read := func(c *http.Cookie, source bool, status int, versions ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, s.origin+"/api/document", nil)
		r.AddCookie(c)
		if source {
			r.Header.Set("Doct-View", "source")
			r.Header.Set(session.TechnicalArtifactsHeader, "1")
		}
		for _, version := range versions {
			r.Header.Add(session.HTMLArtifactsHeader, version)
		}
		return request(t, s, r, status)
	}
	view := func(c *http.Cookie, source bool, versions ...string) session.View {
		t.Helper()
		w := read(c, source, http.StatusOK, versions...)
		var v session.View
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, source := range []bool{false, true} {
		if v := view(commenter, source); v.Markdown != prefix+original || len(v.Artifacts) != 0 {
			t.Fatalf("older reader stopped receiving ordinary HTML: %+v", v)
		}
	}
	cv, rv := view(commenter, false, "1"), view(reader, false, "1")
	target := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "html-figure", Key: "id:flow"}}
	if cv.Presentation == nil || cv.Actor == nil || cv.Actor.Role != "commenter" || rv.Actor == nil || rv.Actor.Role != "reader" ||
		len(cv.Artifacts) != 1 || !reflect.DeepEqual(cv.Artifacts, rv.Artifacts) {
		t.Fatalf("incorrect protected inventory or authority: %+v / %+v", cv, rv)
	}
	entry := cv.Artifacts[0]
	if entry.Target != target || entry.Start != len(prefix) || entry.End != len(prefix+original) ||
		len(entry.Elements) != 0 || entry.Image != (artifact.Image{}) ||
		!strings.Contains(cv.HTML, fmt.Sprintf(`data-doct-html-artifact-start="%d"`, len(prefix))) {
		t.Fatalf("rendered target disagrees with evidence: %+v, %s", entry, cv.HTML)
	}
	req := review.Submission{
		ReviewID: cv.Presentation.ReviewID, DocumentID: cv.DocumentID, Instance: cv.Instance,
		Revision: cv.Revision, SubmissionID: rand.Text(),
		Comments: []review.DraftComment{{Target: target, Start: len(prefix), Quote: original, Body: "Whole figure"}},
	}
	before := sidecar(t, s)
	req.Instance = rv.Instance
	protectedSubmission(t, s, req, reader, http.StatusForbidden)
	req.Instance = cv.Instance
	immediate := browserPost(s, "/api/threads", `{}`, commenter)
	immediate.Header.Set(session.HTMLArtifactsHeader, "1")
	request(t, s, immediate, http.StatusForbidden)
	req.Comments[0].Start--
	protectedSubmission(t, s, req, commenter, http.StatusBadRequest)
	req.Comments[0].Start++
	req.Comments[0].Quote = changed
	protectedSubmission(t, s, req, commenter, http.StatusBadRequest)
	if sidecar(t, s) != before {
		t.Fatal("denied or invalid target altered the review")
	}
	req.Comments[0].Quote = original
	receipt := protectedSubmission(t, s, req, commenter, http.StatusOK)
	file, err := review.Load(s.path)
	if err != nil || file.Version != 10 || len(file.Threads) != 1 || len(file.Deliveries) != 1 ||
		file.Deliveries[0].Items[0].TargetDigest == "" {
		t.Fatalf("committed artifact lost version or delivery evidence: %+v, %v", file, err)
	}
	committed := sidecar(t, s)
	for _, source := range []bool{false, true} {
		for _, versions := range [][]string{nil, {"2"}, {"1", "1"}} {
			w := read(reader, source, http.StatusBadRequest, versions...)
			if w.Header().Get(session.HTMLArtifactsHeader) != "" ||
				strings.Contains(w.Body.String(), receipt.ThreadIDs[0]) {
				t.Fatalf("old client saw unsupported feedback: %s", w.Body)
			}
		}
	}

	const movedPrefix = "<h1>Édité</h1>\r\n" + prefix
	workspacePrivateFile(t, s.path, movedPrefix+changed)
	for _, source := range []bool{false, true} {
		v := view(reader, source, "1")
		if len(v.Threads) != 1 {
			t.Fatalf("lost sent discussion: %+v", v.Threads)
		}
		th := v.Threads[0]
		if v.Revision == cv.Revision || th.ID != receipt.ThreadIDs[0] || th.Target != target ||
			th.Anchor.Start != len(prefix) || th.Anchor.Quote != original || th.OriginalQuote != original ||
			th.Anchor.Revision != cv.Revision || th.CurrentQuote != changed || th.Location.State != "attached" ||
			th.Location.Start == nil || *th.Location.Start != len(movedPrefix) ||
			th.Location.End == nil || *th.Location.End != len(movedPrefix+changed) {
			t.Fatalf("moved HTML evidence changed across projections: %+v", th)
		}
	}
	if replay := protectedSubmission(t, s, req, commenter, http.StatusOK); !reflect.DeepEqual(replay, receipt) || sidecar(t, s) != committed {
		t.Fatal("source edit changed the original submission or exact retry")
	}
}

func TestProtectedPresentationAuthority(t *testing.T) {
	readerToken, commenterToken, finisherToken := rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text()
	policy := func(commenter, finish string) string {
		return fmt.Sprintf(`{"users":[{"name":"Ray","role":"reader","token":%q},{"name":"Jo","role":"commenter","token":%q},{"name":"May","role":"commenter","token":%q%s}]}`, readerToken, commenter, finisherToken, finish)
	}
	const finishGrant = `,"review_finish":true`
	base := presentationSite(t, nil)
	s, _ := protectedPresentationSite(t, base, policy(commenterToken, finishGrant))
	reader, commenter, finisher := login(t, s, readerToken, nil), login(t, s, commenterToken, nil), login(t, s, finisherToken, nil)
	rv := protectedPresentationView(t, s, reader, "", false)
	cv := protectedPresentationView(t, s, commenter, "", false)
	fv := protectedPresentationView(t, s, finisher, "", false)
	source := protectedPresentationView(t, s, nil, commenterToken, true)
	if rv.Actor.Role != "reader" || *rv.Presentation.CanFinish || cv.Actor.Name != "Jo" || *cv.Presentation.CanFinish ||
		fv.Actor.Name != "May" || !*fv.Presentation.CanFinish || source.DocumentID != cv.DocumentID || *source.Actor != *cv.Actor {
		t.Fatal("protected permissions or identity differ from the policy")
	}
	request(t, s, httptest.NewRequest(http.MethodGet, s.origin+"/api/document", nil), http.StatusUnauthorized)
	request(t, s, httptest.NewRequest(http.MethodGet, s.origin+"/api/events", nil), http.StatusUnauthorized)
	request(t, s, browserPost(s, "/api/threads", `{"op":"comment"}`, commenter), http.StatusForbidden)

	before := sidecar(t, s)
	protectedSubmission(t, s, batchFor(rv), reader, http.StatusForbidden)
	req := batchFor(cv)
	for _, tc := range []struct{ host, origin string }{
		{s.host, ""}, {s.host, "https://elsewhere.example.org:8443"}, {"desk.example.org:8444", s.origin},
	} {
		r := bearer(browserPost(s, "/api/review", batchBody(t, req), nil), commenterToken)
		r.Header.Del("Origin")
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		r.Host = tc.host
		request(t, s, r, http.StatusForbidden)
	}
	req.Author = fv.Actor.Name
	protectedSubmission(t, s, req, commenter, http.StatusForbidden)
	if sidecar(t, s) != before {
		t.Fatal("denied writes changed the review")
	}
	req.Author = ""
	body := strings.Replace(batchBody(t, req), `"author":"",`, "", 1)
	w := request(t, s, browserPost(s, "/api/review", body, commenter), http.StatusOK)
	var first review.Receipt
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil || first.Cursor != 1 || len(first.ThreadIDs) != len(req.Comments) {
		t.Fatalf("missing committed batch: %s", w.Body)
	}
	file, err := review.Load(s.path)
	if err != nil || len(file.Deliveries) != 1 || file.Deliveries[0].Author != cv.Actor.Name || file.Threads[0].Messages[0].Author != cv.Actor.Name {
		t.Fatalf("local review did not receive the signed-in reviewer's feedback: %v", err)
	}
	finish := req
	finish.SubmissionID, finish.Note, finish.Comments, finish.Finish = rand.Text(), "", nil, true
	protectedSubmission(t, s, finish, commenter, http.StatusForbidden)
	finish.Instance = fv.Instance
	if got := protectedSubmission(t, s, finish, finisher, http.StatusOK); got.Cursor != 2 || !got.Finish {
		t.Fatal("authorized finish did not deliver a terminal receipt")
	}
	committed := sidecar(t, s)
	// Signing in again revokes the previous live instance, not durable intent.
	relogin := login(t, s, commenterToken, commenter)
	protectedSubmission(t, s, req, commenter, http.StatusUnauthorized)
	current := protectedPresentationView(t, s, relogin, "", false)
	if current.Instance == cv.Instance || current.Presentation.ReviewerID != cv.Presentation.ReviewerID {
		t.Fatal("same-account login did not rotate the live guard while preserving the reviewer ID")
	}
	protectedSubmission(t, s, req, relogin, http.StatusConflict)
	req.Instance, first.Instance = current.Instance, current.Instance
	if got := protectedSubmission(t, s, req, relogin, http.StatusOK); !reflect.DeepEqual(got, first) {
		t.Fatalf("exact retry returned a different receipt: %+v, want %+v", got, first)
	}

	// Restart at the same authority with the same token, then remove the
	// finish grant. The same identity can recover a send but not a finish.
	restarted, _ := protectedPresentationSite(t, base, policy(commenterToken, ""))
	newCommenter := login(t, restarted, commenterToken, nil)
	newView := protectedPresentationView(t, restarted, newCommenter, "", false)
	if newView.Presentation.ReviewerID != cv.Presentation.ReviewerID {
		t.Fatal("listener restart changed the reviewer ID for the same account")
	}
	req.Instance, first.Instance = newView.Instance, newView.Instance
	if got := protectedSubmission(t, restarted, req, newCommenter, http.StatusOK); !reflect.DeepEqual(got, first) {
		t.Fatal("listener restart lost the original receipt")
	}
	newFinisher := login(t, restarted, finisherToken, nil)
	finish.Instance = protectedPresentationView(t, restarted, newFinisher, "", false).Instance
	protectedSubmission(t, restarted, finish, newFinisher, http.StatusForbidden)

	rotated := rand.Text() + rand.Text()
	changed, _ := protectedPresentationSite(t, base, policy(rotated, finishGrant))
	rotatedLogin := login(t, changed, rotated, nil)
	rotatedView := protectedPresentationView(t, changed, rotatedLogin, "", false)
	if rotatedView.Presentation.ReviewerID == cv.Presentation.ReviewerID {
		t.Fatal("token rotation did not change the account binding")
	}
	req.Instance = rotatedView.Instance
	protectedSubmission(t, changed, req, rotatedLogin, http.StatusConflict)
	if sidecar(t, s) != committed {
		t.Fatal("receipt reconciliation or revoked permission changed the committed review")
	}
}

func TestProtectedPresentationRevocationUnderLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		token := rand.Text() + rand.Text()
		policy := fmt.Sprintf(`{"users":[{"name":"Jo","role":"commenter","token":%q}]}`, token)
		s, path := protectedPresentationSite(t, presentationSite(t, nil), policy)
		cookie := login(t, s, token, nil)
		v := protectedPresentationView(t, s, cookie, "", false)
		req := batchFor(v)
		before := sidecar(t, s)
		lock, err := dirlock.Lock(filepath.Dir(s.path))
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		r := browserPost(s, "/api/review", batchBody(t, req), cookie)
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.ServeHTTP(w, r)
		}()
		synctest.Wait()
		if err := os.WriteFile(path, []byte(policy+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := lock.Close(); err != nil {
			t.Fatal(err)
		}
		<-done
		if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), session.SubmissionRejectedCode) || sidecar(t, s) != before {
			t.Fatalf("revoked pending request published or disclosed a result: %d %s", w.Code, w.Body)
		}
		if err := os.WriteFile(path, []byte(policy), 0600); err != nil {
			t.Fatal(err)
		}
		for _, route := range []string{"/api/document", "/api/events"} {
			r := httptest.NewRequest(http.MethodGet, s.origin+route, nil)
			r.AddCookie(cookie)
			request(t, s, r, http.StatusUnauthorized)
		}
	})
}

func TestProtectedPresentationRevocationAfterPublication(t *testing.T) {
	token := rand.Text() + rand.Text()
	policy := fmt.Sprintf(`{"users":[{"name":"Jo","role":"commenter","token":%q}]}`, token)
	var path, reviewPath string
	base := presentationSite(t, func() error {
		if reviewPath == "" {
			return nil
		}
		file, err := os.ReadFile(reviewPath)
		if err == nil && strings.Contains(string(file), `"deliveries"`) {
			reviewPath = ""
			return os.WriteFile(path, []byte(policy+"\n"), 0600)
		}
		return err
	})
	s, path := protectedPresentationSite(t, base, policy)
	cookie := login(t, s, token, nil)
	req := batchFor(protectedPresentationView(t, s, cookie, "", false))
	reviewPath = s.path + ".doct.json"
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), cookie), http.StatusUnauthorized)
	committed := sidecar(t, s)
	if !strings.Contains(committed, req.SubmissionID) || strings.Contains(w.Body.String(), session.SubmissionRejectedCode) {
		t.Fatal("late revocation failed to preserve an uncertain, committed operation")
	}
	restarted, _ := protectedPresentationSite(t, base, policy)
	cookie = login(t, restarted, token, nil)
	req.Instance = protectedPresentationView(t, restarted, cookie, "", false).Instance
	got := protectedSubmission(t, restarted, req, cookie, http.StatusOK)
	if got.Cursor != 1 || len(got.ThreadIDs) != len(req.Comments) || sidecar(t, restarted) != committed {
		t.Fatal("authorized recheck did not recover the receipt without publishing again")
	}
}
