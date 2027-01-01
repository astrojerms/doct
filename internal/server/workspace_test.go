//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Both public documents have the same source, basename and initial thread
// IDs. No change of revision or thread ID can rescue a misrouted operation.
type serverWorkspace struct {
	*site
	root, human, agent string
}

func serveReviews(t *testing.T, protected bool) serverWorkspace {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(root, "a/notes.md")
	write(first, source)
	doc, err := session.LocalApply(first, session.Action{Op: "comment", Author: "Lee", Quote: "Plan", Body: "Why, @sam?"})
	if err != nil {
		t.Fatal(err)
	}
	review, err := os.ReadFile(first + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"a/notes.md", "b/notes.md", "private/notes.md"}
	for i, id := range []string{"A", "B", "Restricted"} {
		path := filepath.Join(root, paths[i])
		text := source
		if i == 2 {
			text += "\nConfidential"
		}
		if path != first {
			write(path, text)
		}
		write(path+".doct.json", strings.Replace(string(review), doc.DocumentID, id, 1))
	}
	if err := project.Init(root, paths); err != nil {
		t.Fatal(err)
	}
	// request also checks for leaked filesystem paths relative to s.path.
	s := serverWorkspace{site: newHandler(root, "127.0.0.1:7331"), root: root}
	var private []string
	if protected {
		s.human, s.agent = rand.Text()+rand.Text(), rand.Text()+rand.Text()
		private = []string{filepath.Join(filepath.Dir(root), "access.json")}
		write(private[0], fmt.Sprintf(`{"users":[{"name":"Jo","role":"editor","documents":["A"],"token":%q}],
			"agents":[{"name":"sam","token":%q,"grants":[{"document_id":"A","role":"reader"},{"document_id":"B","role":"proposer"}]}]}`, s.human, s.agent))
	}
	s.project, err = project.Open(root, private...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.project.Close() })
	if protected {
		a, err := readAccessFor(private[0], s.project)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.protect(a, ""); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s serverWorkspace) call(t *testing.T, path, token, body string, status int, out any) string {
	t.Helper()
	r := httptest.NewRequest("GET", s.origin+path, nil)
	if strings.HasSuffix(path, "/api/events") {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		r = r.WithContext(ctx)
	}
	if body != "" {
		r = browserPost(s.site, path, body, nil)
	}
	if token != "" {
		bearer(r, token)
	}
	w := request(t, s.site, r, status)
	data := w.Body.String()
	if s.access != nil {
		for _, secret := range []string{s.human, s.agent, "Restricted", "private/notes.md", "Confidential"} {
			if strings.Contains(data, secret) {
				t.Fatal("workspace returned private data")
			}
		}
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

func TestWorkspaceHTTPRoutesAndSchema(t *testing.T) {
	s := serveReviews(t, false)
	for _, path := range []string{"/", "/index.html"} {
		w := request(t, s.site, httptest.NewRequest("GET", s.origin+path, nil), 200)
		if !strings.Contains(w.Body.String(), "data-workspace") {
			t.Fatal("workspace opened as single document")
		}
		policy := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(policy, "default-src 'none'") || !strings.HasSuffix(policy, "; img-src data:") || strings.Count(policy, "data:") != 1 {
			t.Fatalf("workspace shell must allow only data images: %s", policy)
		}
	}
	for _, path := range []string{
		"/api/document", "/api/events", "/d/A/api/workspace", "/d/A/api/login", "/d/A/app.js",
		"/d/%41/api/document", "/d/A%2Fapi/document", "/d/A/api/%64ocument", "/d/../A/api/document",
		"/d/A//api/document", "/d/a/api/document", "/d/notes.md/api/document", "/d/A/api/document/",
		"/d/a/notes.md/api/document", "/a/notes.md", "/doct.workspace.json",
	} {
		s.call(t, path, "", "", 404, nil)
	}
	s.call(t, "/api/threads", "", `{}`, 404, nil)
	s.call(t, "/api/workspace?query=Plan", "", "", 400, nil)
	s.call(t, "/d/A/api/document?", "", "", 400, nil)
	s.call(t, "/d/A/api/threads", "", "", 405, nil)
	s.call(t, "/d/A/api/document", "", `{}`, 405, nil)
	for _, body := range []string{
		`{}`, `{"op":"list","path":"a/notes.md"}`, `{"op":"list","offset":0}`,
		`{"op":"search","as":""}`, `{"op":"inbox","as":"sam","query":""}`,
		`{"op":"list","allow":[]}`, `{"op":"list","allow":null}`, `{"op":"list","allow":["*"]}`,
		`{"op":"list","allow":["A","A"]}`, `{"op":"list","allow":["A"],"allow":["B"]}`,
		`{"op":"search","offset":-1}`, `{"op":"inbox"}`, `{"op":"search","query":"` + strings.Repeat("a", 4097) + `"}`,
	} {
		s.call(t, "/api/workspace", "", body, 400, nil)
	}
	cross := browserPost(s.site, "/api/workspace", `{"op":"list"}`, nil)
	cross.Header.Set("Origin", "https://attacker.invalid")
	request(t, s.site, cross, 403)
	var view struct {
		session.View
		Headings json.RawMessage `json:"headings"`
	}
	s.call(t, "/d/A/api/document", "", "", 200, &view)
	if string(view.Headings) != `[{"start":0,"level":1,"label":[[2,6]]}]` {
		t.Fatalf("workspace lost the Plan heading offsets: %s", view.Headings)
	}
	if view.Path != "a/notes.md" || view.DocumentID != "A" || view.Instance == "" || !strings.Contains(view.HTML, "data-start=") {
		t.Fatalf("incorrect workspace document: %+v", view)
	}
	r := httptest.NewRequest("GET", s.origin+"/d/A/api/document", nil)
	r.Header.Set("Doct-View", "source")
	w := request(t, s.site, r, 200)
	if policy := w.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'none'") || strings.Contains(policy, "img-src") {
		t.Fatalf("workspace source response should block images: %s", policy)
	}
	var plain session.View
	if err := json.Unmarshal(w.Body.Bytes(), &plain); err != nil || plain.HTML != "" || plain.Markdown != source || plain.Instance != view.Instance || plain.DocumentID != "A" {
		t.Fatalf("incorrect source-only response: %v", err)
	}
	if plain.Work != nil || len(view.Work) != 1 || strings.Contains(w.Body.String(), `"headings"`) {
		t.Fatal("legacy source view gained rendered fields or browser lost work")
	}
	r.Header.Set("Doct-Work", "1")
	w = request(t, s.site, r, 200)
	var current session.View
	if err := json.Unmarshal(w.Body.Bytes(), &current); err != nil || len(current.Work) != 1 ||
		current.Work[0].ThreadID != view.Work[0].ThreadID || strings.Contains(w.Body.String(), `"headings"`) {
		t.Fatalf("negotiated source view missing work: %v", err)
	}
}

func TestWorkspaceOpaqueWorkIDs(t *testing.T) {
	s := serveReviews(t, false)
	path := filepath.Join(s.root, "a/notes.md")
	file, err := review.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	th := &file.Threads[0]
	q, err := file.Request(th, th.Anchor, "Jo", "Lee", "Check")
	if err != nil {
		t.Fatal(err)
	}
	// Scale the 14 MiB request ID down by 1024. In the original projection
	// the four escaped copies alone occupied 336 MiB.
	id := strings.Repeat("&", 14<<10)
	q.ID = id
	save := func() {
		t.Helper()
		var data strings.Builder
		enc := json.NewEncoder(&data)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(file); err != nil {
			t.Fatal(err)
		}
		// Literal line separators are valid UTF-8 JSON on disk.
		raw := strings.ReplaceAll(data.String(), `\u2028`, "\u2028")
		if len(raw) > 16<<10 {
			t.Fatalf("scaled review exceeds 16 KiB: %d", len(raw))
		}
		if err := os.WriteFile(path+".doct.json", []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	get := func() (session.View, int) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/d/A/api/document", nil)
		r.Header.Set("Doct-View", "source")
		r.Header.Set("Doct-Work", "1")
		w := request(t, s.site, r, 200)
		var v session.View
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || len(v.Work) != 1 || len(v.Threads) != 1 {
			t.Fatalf("invalid negotiated snapshot: %v", err)
		}
		return v, w.Body.Len()
	}
	save()
	v, size := get()
	item := v.Work[0].Items[1]
	if v.Threads[0].Messages[1].ID != id || v.Threads[0].Controls[2].ID != id || item.RequestID != id || item.MessageID != id {
		t.Fatal("request ID changed in projection")
	}
	if size > 4*len(id)+4<<10 {
		t.Errorf("14 KiB opaque request ID inflated response to %d bytes", size)
	}

	// An address linked to a pending suggestion contributes seven copies
	// including the control, two reverse links and two work references.
	q.ID = "request"
	suggestion := review.Suggestion{ID: "suggestion", Author: "Lee", CreatedAt: q.CreatedAt, Status: "pending", Anchor: th.Anchor, Replacement: "Next"}
	th.Suggestions = []review.Suggestion{suggestion}
	report, err := file.Address(th, "Jo", false, "Reported", q.ID, th.Anchor.Revision, review.AddressLink{SuggestionID: suggestion.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	report.ID = "a" + strings.Repeat("\u2028", 4600)
	save()
	if err := os.WriteFile(path, []byte(source+strings.Repeat("\x01", (16<<10)-len(source))), 0600); err != nil {
		t.Fatal(err)
	}
	v, size = get()
	if v.Threads[0].AddressState[report.ID] != review.AddressCurrent || v.Threads[0].Controls[3].ID != report.ID ||
		v.Threads[0].AddressedBy["request"][0] != report.ID || v.Threads[0].AddressedBy[suggestion.ID][0] != report.ID ||
		v.Work[0].Items[2].AddressID != report.ID || v.Work[0].Items[4].AddressedBy[0] != report.ID {
		t.Fatal("lost evidence ID in projection")
	}
	if size > 6*(16<<10)+7*2*len(report.ID)+8<<10 {
		t.Errorf("unexpected address or source expansion: %d bytes", size)
	}
}

func TestWorkspaceHTTPInspectedTarget(t *testing.T) {
	s := serveReviews(t, false)
	var a, b session.View
	s.call(t, "/d/A/api/document", "", "", 200, &a)
	s.call(t, "/d/B/api/document", "", "", 200, &b)
	thread := a.Threads[0].ID
	if b.Threads[0].ID != thread || b.Revision != a.Revision || b.Instance != a.Instance {
		t.Fatal("expected indistinguishable targets except for document identity")
	}
	route := "/d/B/api/threads"
	for _, op := range []string{"resolve", "reopen", "reattach", "comment", "reply", "highlight", "edit", "assign", "suggest"} {
		body := fmt.Sprintf(`{"op":%q,"id":%q,"document_id":"A","revision":%q,"instance":%q}`, op, thread, a.Revision, a.Instance)
		s.call(t, route, "", body, 409, nil)
	}
	fields := fmt.Sprintf(`"op":"reply","author":"Sam","id":%q,"body":"Received","revision":%q`, thread, b.Revision)
	body := fmt.Sprintf(`{%s,"document_id":"B","instance":%q}`, fields, b.Instance)
	s.call(t, route, "", `{`+fields+`,"document_id":"B"}`, 400, nil)
	s.call(t, route, "", fmt.Sprintf(`{%s,"instance":%q}`, fields, b.Instance), 400, nil)
	s.call(t, route, "", strings.Replace(body, b.Instance, "other", 1), 409, nil)
	s.call(t, route, "", strings.Replace(body, b.Revision, "old", 1), 409, nil)
	s.call(t, route, "", strings.Replace(body, "{", `{"expected_document_id":"A",`, 1), 409, nil)
	s.call(t, route, "", strings.Replace(body, "{", `{"document_id":"B",`, 1), 400, nil)
	for _, op := range []string{"accept", "init", "purge"} {
		s.call(t, route, "", fmt.Sprintf(`{"op":%q,"document_id":"B","revision":%q,"instance":%q}`, op, b.Revision, b.Instance), 403, nil)
	}
	var result session.Result
	s.call(t, route, "", body, 200, &result)
	if result.DocumentID != "B" || result.Path != b.Path || result.Instance != b.Instance || result.Revision != b.Revision || result.Thread == nil || len(result.Thread.Messages) != 2 {
		t.Fatalf("misbound receipt: %+v", result)
	}
	s.call(t, "/d/A/api/document", "", "", 200, &a)
	s.call(t, "/d/B/api/document", "", "", 200, &b)
	if len(a.Threads) != 1 || len(b.Threads) != 1 || len(a.Threads[0].Messages) != 1 || b.Threads[0].Messages[1].Body != "Received" || b.Threads[0].Status != "open" {
		t.Fatal("write crossed workspace targets")
	}
}

// Generate an actual exhausted snapshot race, then use the store validator to
// put that exact failure at a chosen delivery boundary without timing sleeps.
func contendedBinding(t *testing.T, s serverWorkspace, v session.View, busy func() bool) binding {
	t.Helper()
	request := bearer(httptest.NewRequest("GET", s.origin+"/d/A/api/document", nil), s.human)
	b, err := s.bindWorkspace(s.access.authenticate(request), v.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	var checks int
	_, _, conflict := b.store.Read(func(id string) error {
		checks++
		if checks == 1 || checks == 3 {
			_, err := session.LocalApply(filepath.Join(s.root, v.Path), session.Action{
				Op: "reply", ID: v.Threads[0].ID, Author: "Lee", Body: "concurrent reply",
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
	if conflict == nil {
		t.Fatal("published an unchecked snapshot")
	}
	root, err := boundfs.Open(s.root, s.access.policy.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	b.store, err = review.NewStore(root, v.Path, v.DocumentID, false, func() error {
		if busy() {
			return conflict
		}
		return s.project.Check()
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWorkspaceHTTPPublicationContention(t *testing.T) {
	s := serveReviews(t, true)
	var v session.View
	s.call(t, "/d/A/api/document", s.human, "", 200, &v)
	file := filepath.Join(s.root, v.Path+".doct.json")
	busy := false
	b := contendedBinding(t, s, v, func() bool {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return busy || strings.Contains(string(data), "my pending reply")
	})
	requireBusy := func(w *httptest.ResponseRecorder) {
		t.Helper()
		var problem struct{ Error string }
		if w.Code != 503 || json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Error != "document busy" {
			t.Errorf("contention returned %d: %s", w.Code, w.Body)
		}
	}
	busy = true
	w := httptest.NewRecorder()
	b.serve(w, httptest.NewRequest("GET", s.origin+"/d/A/api/document", nil), "/api/document")
	requireBusy(w)
	w = httptest.NewRecorder()
	b.respond(w, v)
	requireBusy(w)

	reply := fmt.Sprintf(`{"op":"reply","id":%q,"body":"my pending reply","document_id":"A","revision":%q,"instance":%q}`, v.Threads[0].ID, v.Revision, v.Instance)
	post := func() {
		t.Helper()
		w := httptest.NewRecorder()
		b.apply(w, browserPost(s.site, "/d/A/api/threads", reply, nil))
		requireBusy(w)
	}
	post()
	s.call(t, "/d/A/api/document", s.human, "", 200, &v)
	if len(v.Threads[0].Messages) != 3 {
		t.Fatal("write proceeded on an unvalidated binding")
	}
	busy = false
	post() // Only the response check races after this commit.
	s.call(t, "/d/A/api/document", s.human, "", 200, &v)
	if m := v.Threads[0].Messages; len(m) != 4 || m[3].Body != "my pending reply" {
		t.Fatal("lost or replayed a committed reply")
	}
}

// Allow inspection between events without racing the live handler. Count
// even unflushed bytes when checking that a busy delivery disclosed nothing.
type workspaceStreamRecorder struct {
	*httptest.ResponseRecorder
	mu sync.Mutex
}

func (w *workspaceStreamRecorder) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ResponseRecorder.Write(p)
}

func (w *workspaceStreamRecorder) WriteString(s string) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ResponseRecorder.WriteString(s)
}

func (w *workspaceStreamRecorder) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ResponseRecorder.Flush()
}

func (w *workspaceStreamRecorder) takeEvents() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	events, flushed := w.Body.String(), w.Flushed
	w.Body.Reset()
	w.Flushed = false
	return events, flushed
}

func TestWorkspaceHTTPStreamPublicationContention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := serveReviews(t, true)
		var v session.View
		s.call(t, "/d/A/api/document", s.human, "", 200, &v)
		var busy atomic.Bool
		b := contendedBinding(t, s, v, busy.Load)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r := bearer(httptest.NewRequestWithContext(ctx, "GET", s.origin+"/d/A/api/events", nil), s.human)
		// Use an established watch. A second listener must validate delivery
		// independently of the feed's own successful reads.
		go s.ServeHTTP(httptest.NewRecorder(), r)
		synctest.Wait()
		busy.Store(true)
		initial := httptest.NewRecorder()
		initialDone := make(chan struct{})
		go func() {
			defer close(initialDone)
			b.events(initial, r)
		}()
		synctest.Wait()
		select {
		case <-initialDone:
		default:
			t.Fatal("busy subscription failed to return a status")
		}
		if initial.Code != 503 || initial.Flushed || strings.Contains(initial.Body.String(), v.Instance) {
			t.Errorf("busy subscription returned %d: %s", initial.Code, initial.Body)
		}
		busy.Store(false)
		w := &workspaceStreamRecorder{ResponseRecorder: httptest.NewRecorder()}
		done := make(chan struct{})
		go func() {
			defer close(done)
			b.events(w, r)
		}()
		synctest.Wait()
		if event, flushed := w.takeEvents(); !flushed || !strings.Contains(event, v.Instance) || !strings.Contains(event, `"document_id":"A"`) {
			t.Fatal("expected a validated initial event")
		}
		busy.Store(true)
		workspacePrivateFile(t, filepath.Join(s.root, v.Path), "replacement text")
		time.Sleep(time.Second)
		synctest.Wait()
		if event, _ := w.takeEvents(); event != "" {
			t.Fatal("published event without validating binding")
		}
		busy.Store(false)
		time.Sleep(time.Second)
		synctest.Wait()
		if event, flushed := w.takeEvents(); !flushed || !strings.Contains(event, v.Instance) || !strings.Contains(event, `"document_id":"A"`) {
			t.Fatal("lost pending invalidation after publication contention")
		}
		busy.Store(true)
		workspacePrivateFile(t, filepath.Join(s.root, v.Path), "another change")
		time.Sleep(time.Second)
		synctest.Wait()
		if err := os.Remove(s.access.policy.path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case <-done:
			if event, _ := w.takeEvents(); event != "" {
				t.Fatal("disclosed pending event after revocation")
			}
		default:
			t.Fatal("publication contention masked revocation")
		}
	})
}

func TestWorkspaceHTTPWriteFailureKeepsReadableBinding(t *testing.T) {
	s := serveReviews(t, true)
	var v session.View
	s.call(t, "/d/A/api/document", s.human, "", 200, &v)
	reply := fmt.Sprintf(`{"op":"reply","id":%q,"body":"unsent","document_id":"A","expected_document_id":"A","revision":%q,"instance":%q}`, v.Threads[0].ID, v.Revision, v.Instance)
	path := filepath.Join(s.root, v.Path)

	// An interrupted acceptance blocks writes but still allows inspection.
	workspacePrivateFile(t, path+".doct.txn", "interrupted")
	var problem struct{ Error string }
	s.call(t, "/d/A/api/threads", s.human, reply, 500, &problem)
	if problem.Error != "cannot update review" {
		t.Fatal("write failure exposed storage details")
	}
	var after session.View
	s.call(t, "/d/A/api/document", s.human, "", 200, &after)
	if after.Instance != v.Instance || after.DocumentID != v.DocumentID || len(after.Threads[0].Messages) != 1 {
		t.Fatal("failed reply changed the review or session")
	}

	if err := os.Remove(path + ".doct.txn"); err != nil {
		t.Fatal(err)
	}
	s.call(t, "/d/A/api/threads", s.human, reply, 200, nil)

	// The same request must not treat an unreadable binding as a save error.
	workspacePrivateFile(t, path, "\xff")
	s.call(t, "/d/A/api/threads", s.human, reply, 404, nil)
	workspacePrivateFile(t, path, source)
	if err := os.Remove(path + ".doct.json"); err != nil {
		t.Fatal(err)
	}
	s.call(t, "/d/A/api/threads", s.human, reply, 404, nil)
}

func TestWorkspaceHTTPPermissionsBeforeReads(t *testing.T) {
	s := serveReviews(t, true)
	s.call(t, "/api/workspace", "", "", 401, nil)
	var tree catalog.Result
	s.call(t, "/api/workspace", s.human, "", 200, &tree)
	if len(tree.Documents) != 1 || tree.Documents[0].DocumentID != "A" || tree.Actor == nil || tree.Actor.Name != "Jo" {
		t.Fatal("wrong human scope")
	}
	for _, op := range []string{"list", "search", "inbox"} {
		var res catalog.Result
		body := fmt.Sprintf(`{"op":%q,"allow":["A","Restricted"]}`, op)
		s.call(t, "/api/workspace", s.agent, body, 200, &res)
		if res.Actor == nil || !res.Actor.Agent || res.Actor.Name != "sam" || res.Actor.Role != "" || res.Instance == "" {
			t.Fatal("wrong aggregate agent identity")
		}
		if op == "list" {
			if len(res.Documents) != 1 || res.Documents[0].DocumentID != "A" || res.Documents[0].Open != 1 {
				t.Fatal("unscoped list")
			}
		} else if len(res.Matches) != 1 || res.Matches[0].DocumentID != "A" || res.HasMore {
			t.Fatalf("unscoped %s", op)
		}
	}
	s.call(t, "/api/workspace", s.agent, `{"op":"inbox","as":"Jo"}`, 400, nil)
	// The omitted B directory must not have been pinned by any query.
	// Replace it before the first authorized read and verify the new data.
	b := filepath.Join(s.root, "b")
	if err := os.Rename(b, b+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b, 0700); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"/notes.md", "/notes.md.doct.json"} {
		if err := os.Rename(b+".old"+suffix, b+suffix); err != nil {
			t.Fatal(err)
		}
	}
	var all catalog.Result
	s.call(t, "/api/workspace", s.agent, "", 200, &all)
	if len(all.Documents) != 2 || all.Documents[0].Actor.Role != "reader" || all.Documents[1].Actor.Role != "proposer" {
		t.Fatal("mixed grants lost or an out-of-scope parent was pinned")
	}
	for _, endpoint := range []string{"document", "events", "threads"} {
		body := ""
		if endpoint == "threads" {
			body = `{}`
		}
		denied := s.call(t, "/d/Restricted/api/"+endpoint, s.agent, body, 404, nil)
		absent := s.call(t, "/d/Missing/api/"+endpoint, s.agent, body, 404, nil)
		if denied != absent {
			t.Fatal("different diagnostics reveal existence")
		}
	}
	var view session.View
	s.call(t, "/d/B/api/document", s.agent, "", 200, &view)
	if view.Actor.Role != "proposer" || view.Instance != all.Instance {
		t.Fatal("misbound per-document grant")
	}
	post := fmt.Sprintf(`{"op":"reply","id":%q,"author":"Jo","body":"answer","revision":%q,"instance":%q,"document_id":"B"}`, view.Threads[0].ID, view.Revision, view.Instance)
	var receipt session.Result
	s.call(t, "/d/B/api/threads", s.agent, post, 200, &receipt)
	if m := receipt.Thread.Messages[1]; m.Author != "sam" || !m.Agent {
		t.Fatal("protected authorship bypassed")
	}
	s.call(t, "/d/A/api/threads", s.agent, strings.Replace(post, `"B"`, `"A"`, 1), 403, nil)
	s.call(t, "/d/B/api/threads", s.human, post, 404, nil)
	cookie := login(t, s.site, s.human, nil)
	if err := os.Remove(filepath.Join(s.root, "a/notes.md")); err != nil {
		t.Fatal(err)
	}
	s.call(t, "/d/A/api/document", s.human, "", 404, nil)
	r := httptest.NewRequest("GET", s.origin+"/api/workspace", nil)
	r.AddCookie(cookie)
	w := request(t, s.site, r, 200)
	var empty catalog.Result
	if json.Unmarshal(w.Body.Bytes(), &empty) != nil || empty.Documents == nil || len(empty.Documents) != 0 || empty.Actor == nil || empty.Actor.Name != "Jo" || empty.Instance == "" {
		t.Fatal("losing one review invalidated the browser identity")
	}
	request(t, s.site, browserPost(s.site, "/api/logout", fmt.Sprintf(`{"instance":%q}`, empty.Instance), cookie), 200)
	request(t, s.site, r, 401)
}

func TestWorkspaceHTTPStreamAndPendingWrite(t *testing.T) {
	for _, change := range []string{"policy", "manifest", "review"} {
		t.Run(change, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := serveReviews(t, true)
				var v session.View
				s.call(t, "/d/B/api/document", s.agent, "", 200, &v)
				stream := bearer(httptest.NewRequestWithContext(t.Context(), "GET", s.origin+"/d/B/api/events", nil), s.agent)
				checkClosed := eventClosure(t, s.site, stream)
				body, writer := io.Pipe()
				defer body.Close()
				post := bearer(browserPost(s.site, "/d/B/api/threads", "", nil), s.agent)
				post.Body = body
				w := httptest.NewRecorder()
				go s.ServeHTTP(w, post)
				synctest.Wait()
				status := 401
				file := filepath.Join(s.root, "b/notes.md.doct.json")
				switch change {
				case "review":
					status = 404
					data, err := os.ReadFile(filepath.Join(s.root, "a/notes.md.doct.json"))
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, data, 0600); err != nil {
						t.Fatal(err)
					}
					// A second listener can join an established feed before
					// its next poll. Even the initial event must be denied.
					s.call(t, "/d/B/api/events", s.agent, "", 404, nil)
				case "policy", "manifest":
					path := s.access.policy.path
					if change == "manifest" {
						path = filepath.Join(s.root, project.Filename)
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				time.Sleep(time.Second)
				checkClosed()
				fmt.Fprintf(writer, `{"op":"reply","id":%q,"body":"private reply","document_id":"B","instance":%q,"revision":%q}`, v.Threads[0].ID, v.Instance, v.Revision)
				writer.Close()
				synctest.Wait()
				data, err := os.ReadFile(file)
				if err != nil || strings.Contains(string(data), "private reply") || w.Code != status || strings.Contains(w.Body.String(), v.Revision) {
					t.Fatalf("write or disclosure after %s lost: %d", change, w.Code)
				}
				s.call(t, "/d/B/api/events", s.agent, "", status, nil)
			})
		})
	}
}

func TestWorkspaceHTTPEventsStayOnTheirReview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := serveReviews(t, false)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		connect := func(id string) *httptest.ResponseRecorder {
			t.Helper()
			w := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(ctx, "GET", s.origin+"/d/"+id+"/api/events", nil)
			go s.ServeHTTP(w, r)
			synctest.Wait()
			var event session.View
			if !w.Flushed || json.Unmarshal([]byte(strings.TrimPrefix(w.Body.String(), "data: ")), &event) != nil || event.DocumentID != id || event.Instance != s.instance {
				t.Fatalf("invalid event binding: %s", w.Body)
			}
			w.Body.Reset()
			return w
		}
		a, b := connect("A"), connect("B")
		if err := os.WriteFile(filepath.Join(s.root, "a/notes.md"), []byte("new text"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if !strings.Contains(a.Body.String(), `"document_id":"A"`) || strings.Contains(a.Body.String(), "new text") || b.Body.Len() != 0 {
			t.Fatal("document change crossed event streams")
		}
		cancel()
		synctest.Wait()
	})
}
