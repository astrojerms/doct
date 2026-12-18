//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

const source = "# Plan\r\n\r\né go *go*"

func newSite(t *testing.T) *site {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return newHandler(path, "127.0.0.1:7331")
}

func request(t *testing.T, s *site, r *http.Request, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: got %d, want %d: %s", r.Method, r.URL.Path, w.Code, status, w.Body)
	}
	if strings.Contains(w.Body.String(), filepath.Dir(s.path)) || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("exposed local information or allowed CORS: %v %s", w.Header(), w.Body)
	}
	if status >= 400 {
		var problem struct{ Error string }
		if json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Error == "" {
			t.Fatalf("missing JSON problem: %s", w.Body)
		}
	}
	return w
}

func post(s *site, body string) *http.Request {
	r := httptest.NewRequest("POST", s.origin+"/api/threads", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	return r
}

func getView(t *testing.T, s *site) session.View {
	t.Helper()
	w := request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 200)
	var v session.View
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestReviewAPI(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	if v.Path != "plan.md" || v.Markdown != source || v.Revision == "" || !strings.Contains(v.HTML, "data-start=") ||
		v.Threads == nil || len(v.Threads) != 0 || v.DocumentID != "" {
		t.Fatalf("unexpected initial view: %+v", v)
	}
	body := `{"op":"comment","author":"Lee","quote":"go","start":17,"body":"why?","revision":"` + v.Revision + `"}`
	r := post(s, body)
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := request(t, s, r, 200)
	var result session.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Revision != v.Revision || result.DocumentID == "" || result.Thread == nil || result.Thread.Location.Start == nil || *result.Thread.Location.Start != 17 {
		t.Fatalf("wrong comment: %+v", result)
	}
	if err := os.WriteFile(s.path, []byte(source+"!"), 0600); err != nil {
		t.Fatal(err)
	}
	request(t, s, post(s, body), 409)
	if after := getView(t, s); len(after.Threads) != 1 || after.Threads[0].ID != result.Thread.ID || after.Revision == v.Revision {
		t.Fatalf("stale write or missing edit: %+v", after)
	}
}

func TestArticleRefreshKeepsCurrentDiscussion(t *testing.T) {
	s := newSite(t)
	read := func(s *site, article string) (*httptest.ResponseRecorder, string) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		if article != "" {
			r.Header.Set("Doct-Article", article)
		}
		r.Header.Set("Doct-Reviewer", "Jo")
		w := request(t, s, r, 200)
		return w, w.Header().Get("Doct-Article")
	}
	w, initial := read(s, "")
	var v session.View
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || initial == "" || v.HTML == "" {
		t.Fatal("missing initial article")
	}
	thread := applyAs(t, s, "", v, session.Action{Op: "comment", Quote: "Plan", Author: "Lee", Body: "First"}, 200)
	w, key := read(s, initial)
	v = session.View{}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || key == "" || key == initial || v.DocumentID == "" || v.HTML == "" {
		t.Fatal("initializing a review did not refresh its article")
	}
	reply := applyAs(t, s, "", v, session.Action{Op: "reply", ID: thread.ID, Author: "Lee", Body: "@Jo **look**"}, 200)
	w, echoed := read(s, key)
	var current struct {
		Markdown      string
		Revision      string
		Threads       []session.Thread
		Work          []session.WorkGroup
		Headings      json.RawMessage               `json:"headings"`
		HTML          json.RawMessage               `json:"html"`
		CommentHTML   map[string]string             `json:"comment_html"`
		Notifications []session.ThreadNotifications `json:"notifications"`
		Inbox         []string                      `json:"inbox"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	if string(current.Headings) != `[{"start":0,"level":1,"label":[[2,6]]}]` {
		t.Fatalf("conditional snapshot lost the Plan heading offsets: %s", current.Headings)
	}
	if echoed != key || current.HTML != nil || current.Markdown != source || current.Revision != v.Revision ||
		len(current.Threads) != 1 || len(current.Threads[0].Messages) != 2 || len(current.Threads[0].Controls) == 0 ||
		len(current.Work) != 1 || len(current.Work[0].Items) != 2 || current.Work[0].Items[1].MessageID != reply.Messages[1].ID ||
		!strings.Contains(current.CommentHTML[reply.Messages[1].ID], "<strong>look</strong>") ||
		len(current.Inbox) != 1 || current.Inbox[0] != thread.ID || len(current.Notifications) != 1 || current.Notifications[0].ThreadID != thread.ID {
		t.Fatalf("conditional snapshot lost current discussion or repeated article: %s", w.Body)
	}
	w, fresh := read(newHandler(s.path, s.host), key)
	var restarted session.View
	if err := json.Unmarshal(w.Body.Bytes(), &restarted); err != nil || fresh == "" || fresh == key || restarted.HTML != v.HTML || restarted.Instance == v.Instance {
		t.Fatal("replacement listener reused an old article")
	}
}

func TestDocumentFormatsOnlyCurrentMessages(t *testing.T) {
	s := newSite(t)
	v := getView(t, s)
	thread := applyAs(t, s, "", v, session.Action{Op: "comment", Quote: "Plan", Author: "Lee", Body: "**initial**"}, 200)
	id := thread.Messages[0].ID
	reply := applyAs(t, s, "", v, session.Action{Op: "reply", ID: thread.ID, Author: "Jo", Body: "`answer`"}, 200)
	replyID := reply.Messages[1].ID
	read := func() map[string]string {
		t.Helper()
		before := sidecar(t, s)
		w := request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 200)
		var doc struct {
			CommentHTML map[string]string `json:"comment_html"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if sidecar(t, s) != before {
			t.Fatal("formatting changed the review")
		}
		return doc.CommentHTML
	}
	if html := read(); !strings.Contains(html[id], "<strong>initial</strong>") || !strings.Contains(html[replyID], "<code>answer</code>") {
		t.Fatalf("missing formatted discussion: %v", html)
	}
	const body = "*current* <button>Delete</button>"
	applyAs(t, s, "", v, session.Action{Op: "edit", ID: replyID, Guard: control(t, getView(t, s), replyID).Guard, Body: body}, 200)
	applyAs(t, s, "", v, session.Action{Op: "delete", ID: id, Guard: control(t, getView(t, s), id).Guard}, 200)
	html := read()
	if len(html) != 1 || !strings.Contains(html[replyID], "<em>current</em> &lt;button&gt;Delete&lt;/button&gt;") || strings.Contains(html[replyID], "answer") {
		t.Fatalf("stale or unsafe discussion: %v", html)
	}
	if got := getView(t, s).Threads[0].Messages[1].Body; got != body {
		t.Fatalf("formatted markup replaced original body: %q", got)
	}
}

func TestRejectCommentAfterServerRestart(t *testing.T) {
	first, second := newSite(t), newSite(t) // Identical plan.md files at the same URL, neither initialized.
	comment := func(v session.View) *http.Request {
		return post(second, `{"op":"comment","author":"Lee","quote":"Plan","body":"why?","revision":"`+
			v.Revision+`","instance":"`+v.Instance+`"}`)
	}
	old := getView(t, first)
	// The POST can reach the replacement server before the browser reconnects.
	request(t, second, comment(old), 409)
	if _, err := os.Stat(second.path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected review after stale comment: %v", err)
	}
	current := getView(t, second)
	if current.Instance == "" || current.Instance == old.Instance || current.Revision != old.Revision {
		t.Fatalf("expected a new instance with the same revision: %q -> %q", old.Instance, current.Instance)
	}
	request(t, second, comment(current), 200)
}

func TestBrowserBoundary(t *testing.T) {
	s := newSite(t)
	v, err := session.LocalView(s.path)
	if err != nil {
		t.Fatal(err)
	}
	init := `{"op":"init","revision":"` + v.Revision + `"}`
	for _, tc := range []struct{ header, value string }{
		{"Host", "foreign.test:7331"}, {"Host", "127.0.0.1:8080"},
		{"Origin", "null"}, {"Origin", "https://foreign.test"}, {"Origin", "http://127.0.0.1:8000"},
		{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"},
	} {
		for _, r := range []*http.Request{post(s, init), httptest.NewRequest("GET", s.origin+"/api/document", nil)} {
			if tc.header == "Host" {
				r.Host = tc.value
			} else {
				r.Header.Set(tc.header, tc.value)
			}
			request(t, s, r, 403)
		}
	}
	r := post(s, init)
	r.Header.Add("Origin", s.origin)
	r.Header.Add("Origin", "https://foreign.test")
	request(t, s, r, 403)
	r = post(s, init)
	r.Header.Set("Content-Type", "text/plain")
	request(t, s, r, 415)
	request(t, s, post(s, strings.Repeat(" ", maxRequest)+init), 413)
	for _, body := range []string{
		`{"op":"init"}`, init + `{}`, `{"revision":"` + v.Revision + `","op":"highlight","quote":"Plan"}`,
		`{"op":"init","op":"init","revision":"` + v.Revision + `"}`,
		`{"op":"init","path":"other.md","revision":"` + v.Revision + `"}`,
		`{"op":"highlight","quote":"Plan","author":"\ud800","revision":"` + v.Revision + `"}`,
	} {
		request(t, s, post(s, body), 400)
	}
	if _, err := os.Stat(s.path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected review after rejected requests: %v", err)
	}
	if err := os.WriteFile(s.path+".doct.json", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	request(t, s, httptest.NewRequest("GET", s.origin+"/api/document", nil), 500)
	request(t, s, post(s, init), 500)
}

func TestOnlyEmbeddedFiles(t *testing.T) {
	s := newSite(t)
	protected, _ := sharedSite(t)
	for _, path := range []string{"/", "/index.html", "/app.js", "/reader.js", "/drafts.js", "/room.js", "/collaboration.js", "/presentation.js", "/recovery.js", "/conversation.js", "/rounds.js", "/inline.js", "/style.css", "/rich.js", "/rich.css"} {
		w := request(t, s, httptest.NewRequest("GET", s.origin+path, nil), 200)
		policy := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(policy, "default-src 'none'") || w.Body.Len() == 0 {
			t.Fatalf("missing content or CSP for %s", path)
		}
		if path == "/" || path == "/index.html" {
			if !strings.Contains(policy+";", "; img-src data:;") || strings.Count(policy, "data:") != 1 {
				t.Fatalf("expected data-only image policy for reconnectable %s: %s", path, policy)
			}
		}
		if strings.HasSuffix(path, ".js") {
			if w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" ||
				w.Header().Get("X-Content-Type-Options") != "nosniff" ||
				w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" ||
				w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unsafe script response for %s: %v", path, w.Header())
			}
			r := httptest.NewRequest("GET", s.origin+path, nil)
			r.Header.Set("Origin", "https://foreign.test")
			request(t, s, r, 403)
			request(t, s, httptest.NewRequest("POST", s.origin+path, nil), 405)
			request(t, protected, httptest.NewRequest("GET", protected.origin+path, nil), 200)
			request(t, protected, httptest.NewRequest("GET", protected.origin+path+"?token=secret", nil), 400)
		}
	}
	for _, path := range []string{"/plan.md", "/../plan.md", "/web/index.html", "/api/document/plan.md", "/web/room.js", "/other.js"} {
		request(t, s, httptest.NewRequest("GET", s.origin+path, nil), 404)
	}
	request(t, s, httptest.NewRequest("GET", s.origin+"/api/threads", nil), 405)
}

func TestLoopbackOnly(t *testing.T) {
	s := newSite(t)
	for _, addr := range []string{":0", "0.0.0.0:0", "[::]:0", "192.0.2.1:0", "foreign.test:0"} {
		ctx, cancel := context.WithCancel(t.Context())
		err := Serve(ctx, s.path, Config{Addr: addr}, func(url string) {
			t.Errorf("advertised %s for %s", url, addr)
			cancel()
		})
		cancel()
		if err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Errorf("%s: expected loopback restriction, got %v", addr, err)
		}
	}
}

func TestEventsReconcileTransientSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSite(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r := httptest.NewRequestWithContext(ctx, "GET", s.origin+"/api/events", nil)
		w := httptest.NewRecorder()
		go s.ServeHTTP(w, r)
		expectEvent := func() {
			t.Helper()
			synctest.Wait()
			data, rest, ok := strings.Cut(w.Body.String(), "\n\n")
			if !ok || !strings.HasPrefix(data, "data:") || rest != "" {
				t.Fatalf("expected a snapshot notification, got %q", w.Body)
			}
			w.Body.Reset()
		}
		expectEvent() // The watcher's baseline is established before this event.

		// The GET succeeds during an edit that starts and ends between polls.
		if err := os.WriteFile(s.path, []byte("temporary"), 0600); err != nil {
			t.Fatal(err)
		}
		if v := getView(t, s); v.Markdown != "temporary" {
			t.Fatalf("missed transient snapshot: %q", v.Markdown)
		}
		if err := os.WriteFile(s.path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(15 * time.Second)
		expectEvent()
		if v := getView(t, s); v.Markdown != source {
			t.Fatalf("still stale after refresh: %q", v.Markdown)
		}
	})
}

func TestSharedEventsAndReconnect(t *testing.T) {
	s := newSite(t)
	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string)
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, s.path, Config{Addr: "127.0.0.1:0"}, func(url string) { ready <- url }) }()
	var base string
	select {
	case err := <-done:
		cancel()
		t.Fatalf("serve: %v", err)
	case base = <-ready:
	}
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
	client := &http.Client{Timeout: 5 * time.Second}
	connect := func() (next func(), closeStream func()) {
		t.Helper()
		res, err := client.Get(base + "/api/events")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("unexpected event response: %s, %v", res.Status, res.Header)
		}
		scanner := bufio.NewScanner(res.Body)
		next = func() {
			t.Helper()
			if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "data:") || !scanner.Scan() || scanner.Text() != "" {
				t.Fatalf("expected default event, got %q (%v)", scanner.Text(), scanner.Err())
			}
		}
		next()
		return next, func() { res.Body.Close() }
	}
	first, disconnect := connect()
	second, _ := connect()
	edited := strings.Replace(source, "Plan", "Note", 1)
	if err := os.WriteFile(s.path+".new", []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(s.path+".new", s.path); err != nil {
		t.Fatal(err)
	}
	first()
	second()
	disconnect()
	init, err := session.LocalApply(s.path, session.Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	second()
	connect()
	v, err := session.Read(t.Context(), base)
	if err != nil || v.DocumentID != init.DocumentID || v.Markdown != edited {
		t.Fatalf("missed external edit: %+v, %v", v, err)
	}
}
