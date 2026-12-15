package e2e

import (
	"context"
	"crypto/tls"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func (a accessAPI) workspace(token, endpoint string, post params, status int) string {
	a.t.Helper()
	var body string
	if post != nil {
		body = remoteJSON(a.t, post)
	}
	r := a.newRequest(endpoint, body)
	r.Header.Set("Authorization", "Bearer "+token)
	out := a.read(a.send(r, status))
	exclude(a.t, out, "GrantPrivate", "ForeignPrivate", "BEGIN PRIVATE KEY", "restricted/", a.protected.access, a.protected.key)
	if status >= 400 {
		exclude(a.t, out, "notes.md", "BravoNote", "CharlieNote", `"revision"`, `"instance"`, `"cursor"`)
	}
	return out
}

func TestWorkspaceHTTPSRequiresExplicitScope(t *testing.T) {
	w := newRemoteProject(t)
	user := params{"name": "Sam", "role": "editor", "token": w.editor}
	for _, scope := range [][]string{nil, {}, {"*"}, {"alpha", "alpha"}} {
		if scope != nil {
			user["documents"] = scope
		}
		remoteWrite(t, w.access, remoteJSON(t, params{"users": []params{user}}))
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		cmd := w.workspaceServer(ctx, w.dir, "127.0.0.1:0")
		out, err := cmd.Output()
		cancel()
		w.noSecrets(t, string(out))
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() <= 0 || len(out) != 0 || len(exit.Stderr) == 0 {
			t.Fatalf("invalid human scope %v did not fail before serving", scope)
		}
		w.noSecrets(t, string(exit.Stderr))
	}
}

func TestWorkspaceHTTPSBindings(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	a := w.api(t)
	const doc = "/d/charlie/api/document"
	const write = "/d/charlie/api/threads"
	login := a.send(a.newRequest("/api/login", remoteJSON(t, params{"token": w.bot})), 401)
	a.read(login)
	if len(login.Cookies()) != 0 {
		t.Fatal("agent acquired a browser session")
	}
	foreign := a.bearer(doc, w.editor)
	foreign.Header.Set("Origin", "https://127.0.0.1:1")
	a.read(a.send(foreign, 403))
	a.workspace(w.editor, doc+"?document_id=bravo", nil, 400)
	for _, route := range []string{"/api/document", "/api/events", "/d/notes.md/api/document", "/d/char/api/document", "/d/%63harlie/api/document", "/d/alpha/../charlie/api/document"} {
		a.workspace(w.editor, route, nil, 404)
	}
	for _, q := range []params{{"op": "list", "allow": []string{}}, {"op": "search", "path": "c/notes.md"}, {"op": "inbox", "as": "Sam"}} {
		a.workspace(w.bot, "/api/workspace", q, 400)
	}
	for _, op := range []string{"document", "events", "threads"} {
		var post params
		if op == "threads" {
			post = params{"op": "reply", "id": w.topic, "body": "Denied"}
		}
		unknown := a.workspace(w.bot, "/d/unknown/api/"+op, post, 404)
		if a.workspace(w.bot, "/d/no_grant/api/"+op, post, 404) != unknown || a.workspace(w.writer, "/d/bravo/api/"+op, post, 404) != unknown {
			t.Fatal("denial revealed existence of an ungranted review")
		}
	}
	v := decode[response](t, a.workspace(w.editor, doc, nil, 200))
	other := decode[response](t, a.workspace(w.editor, "/d/bravo/api/document", nil, 200))
	if v.Instance == "" || v.Instance != other.Instance || v.Revision != other.Revision || v.Threads[0].ID != other.Threads[0].ID {
		t.Fatal("expected indistinguishable preconditions except for document identity")
	}
	bravo, charlie := w.contents(t, remoteReview("bravo")), w.contents(t, remoteReview("charlie"))
	mid := v.Threads[0].Messages[0].ID
	for _, p := range []params{
		{"op": "reply", "id": w.topic, "body": "Wrong review"}, {"op": "highlight", "quote": "Ship"},
		{"op": "resolve", "id": w.topic}, {"op": "reattach", "id": w.topic, "quote": "Ship"},
		action(v, "delete", v.Threads[0].control(t, mid)), collaborationAction(t, v, "unassign", w.topic),
	} {
		p["revision"], p["instance"], p["document_id"] = v.Revision, v.Instance, other.DocumentID
		a.workspace(w.editor, write, p, 409)
	}
	post := params{"op": "reply", "id": w.topic, "revision": v.Revision, "instance": v.Instance, "document_id": v.DocumentID, "body": "Bound reply"}
	for _, key := range []string{"document_id", "instance", "revision"} {
		bad := maps.Clone(post)
		delete(bad, key)
		a.workspace(w.editor, write, bad, 400)
		bad[key] = "wrong"
		a.workspace(w.editor, write, bad, 409)
	}
	bad := maps.Clone(post)
	bad["expected_document_id"] = "bravo"
	a.workspace(w.editor, write, bad, 409)
	a.workspace(w.commenter, write, post, 409)
	if bravo != w.contents(t, remoteReview("bravo")) || charlie != w.contents(t, remoteReview("charlie")) {
		t.Fatal("rejected binding changed a review")
	}
	// Give Jo every real precondition for B, including a current proposal.
	// Source-write authority on C still cannot authorize an edit on B.
	p := decode[proposal](t, w.doc(t, w.editor, "bravo", "suggest", w.topic, "--with", "speaker"))
	view := decode[response](t, w.doc(t, w.editor, "bravo", "thread", w.topic))
	guard := view.Thread.control(t, w.topic).Guard
	bravo = w.contents(t, remoteReview("bravo"))
	w.refuse(t, w.writer, "doc", "bravo", "accept", p.Suggestion.ID, "--guard", guard, "--revision", v.Revision)
	if bravo != w.contents(t, remoteReview("bravo")) || w.contents(t, remotePaths["bravo"]) != w.source {
		t.Fatal("source-write permission escaped its document list")
	}
	// Subscribe on both IDs. A change on C must not even invalidate B.
	idle := a.subscribe(a.bearer("/d/bravo/api/events", w.editor))
	live := a.subscribe(a.bearer("/d/charlie/api/events", w.editor))
	r := decode[response](t, a.workspace(w.editor, write, post, 200))
	if r.Instance != v.Instance || r.DocumentID != v.DocumentID || r.Path != v.Path || r.Revision != v.Revision || r.Thread.Messages[1].Author != "Sam" {
		t.Fatal("wrong workspace mutation receipt")
	}
	if !live.Scan() || !strings.HasPrefix(live.Text(), "data:") {
		t.Fatal("missing workspace change event")
	}
	w.limited(t, live.Text())
	event := decode[response](t, strings.TrimPrefix(live.Text(), "data:"))
	if event.DocumentID != v.DocumentID || event.Instance != v.Instance {
		t.Fatal("cross-document or cross-session event")
	}
	if err := os.Remove(filepath.Join(w.dir, remoteReview("bravo"))); err != nil {
		t.Fatal(err)
	}
	idle.closed()
}

func TestWorkspaceRemoteBindingLoss(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	a := w.api(t)
	c := w.tools(t, "proposer")
	cursor := decode[delta](t, c.call(t, "changes", params{"document_id": "charlie"})).Cursor
	const endpoint = "/d/charlie/api/"
	v := decode[response](t, a.workspace(w.bot, endpoint+"document", nil, 200))
	stream := a.subscribe(a.bearer(endpoint+"events", w.bot))
	// B is independently granted; never adopt it in place of C even though
	// the document bytes and discussion IDs are identical.
	file := filepath.Join(w.dir, remoteReview("charlie"))
	replacement := strings.Replace(w.contents(t, remoteReview("bravo")), "BravoNote", "ForeignPrivate", 1)
	remoteWrite(t, file+".new", replacement)
	// Go sends 100 Continue on the server's first body read, after it has
	// authenticated the bot and bound the route, before the writer locks.
	pending := w.api(t)
	pending.client.Transport.(*http.Transport).ExpectContinueTimeout = 5 * time.Second
	post := params{"document_id": "charlie", "instance": v.Instance, "revision": v.Revision, "op": "reply", "id": w.topic, "body": "Stale"}
	req := pending.newRequest(endpoint+"threads", remoteJSON(t, post))
	req.Header.Set("Authorization", "Bearer "+w.bot)
	req.Header.Set("Expect", "100-continue")
	swapped := make(chan error, 1)
	trace := &httptrace.ClientTrace{Got100Continue: func() { swapped <- os.Rename(file+".new", file) }}
	out := pending.read(pending.send(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), 404))
	exclude(t, out, "ForeignPrivate", "BravoNote", "CharlieNote", w.revision, w.topic)
	select {
	case err := <-swapped:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("request did not cross the review replacement")
	}
	stream.closed()
	for _, op := range []string{"events", "document"} {
		a.workspace(w.bot, endpoint+op, nil, 404)
	}
	a.workspace(w.bot, endpoint+"threads", post, 404)
	w.refuse(t, w.writer, "doc", "charlie", "read", "--json")
	w.refuse(t, w.bot, "doc", "charlie", "changes", "--since", cursor, "--json")
	ids := workspaceToolIDs(t, c)
	if !slices.Equal(ids["read"], []string{"alpha", "bravo"}) || ids["suggest"] != nil {
		t.Fatal("MCP retained authority after a substituted review")
	}
	c.denied(t, "changes", params{"document_id": "charlie", "since": cursor})
	c.denied(t, "reply", params{"document_id": "charlie", "id": w.topic, "body": "Stale"})
	if w.contents(t, remoteReview("charlie")) != replacement {
		t.Fatal("stale operation changed substituted review")
	}
	// A symlink to a private credential is not an ordinary editor save.
	stream = a.subscribe(a.bearer("/d/bravo/api/events", w.editor))
	source := filepath.Join(w.dir, remotePaths["bravo"])
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(w.key, source); err != nil {
		t.Fatal(err)
	}
	stream.closed()
	a.workspace(w.editor, "/d/bravo/api/document", nil, 404)
	c.denied(t, "read", params{"document_id": "bravo"})
	tree := decode[remoteCatalog](t, c.call(t, "tree", params{}))
	if len(tree.Documents) != 1 || tree.Documents[0].DocumentID != "alpha" {
		t.Fatal("invalid reviews affected another grant or remained in the tree")
	}
	// A lost document isn't a lost login. Login and logout do not require
	// any particular document to be readable.
	res := a.send(a.newRequest("/api/login", remoteJSON(t, params{"token": w.editor})), 200)
	a.read(res)
	cookie := res.Cookies()[0]
	browser := func(route, body string, status int) string {
		r := a.newRequest(route, body)
		r.AddCookie(cookie)
		return a.read(a.send(r, status))
	}
	browser(endpoint+"document", "", 404)
	contains(t, browser("/d/alpha/api/document", "", 200), "Ask @bot")
	browser("/api/logout", "{}", 200)
	browser("/api/workspace", "", 401)
}

func TestWorkspaceRemoteRevocation(t *testing.T) {
	for _, which := range []string{"policy", "project", "replacement"} {
		t.Run(which, func(t *testing.T) {
			w := newRemoteProject(t)
			stop := w.serveWorkspaceAt(t, w.dir, "127.0.0.1:0")
			a := w.api(t)
			login := a.send(a.newRequest("/api/login", remoteJSON(t, params{"token": w.editor})), 200)
			a.read(login)
			cookie := login.Cookies()[0]
			browser := func(route string) *http.Request {
				req := a.newRequest(route, "")
				req.AddCookie(cookie)
				return req
			}
			c := w.tools(t, "proposer")
			workspaceToolIDs(t, c)
			// Unlike c, this client will see no denial before the restart.
			idle := w.tools(t, "proposer")
			const endpoint = "/d/charlie/api/"
			v := decode[response](t, a.workspace(w.bot, endpoint+"document", nil, 200))
			post := params{"document_id": "charlie", "instance": v.Instance, "revision": v.Revision, "op": "reply", "id": w.topic, "body": "Too late"}
			before := w.contents(t, remoteReview("charlie"))
			agent := a.subscribe(a.bearer(endpoint+"events", w.bot))
			human := a.subscribe(browser("/d/alpha/api/events"))
			file := w.access
			if which != "policy" {
				file = filepath.Join(w.dir, "doct.workspace.json")
			}
			original, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			switch which {
			case "policy":
				// Withdraw only the grant on C, preserving size, timestamp,
				// human permissions and all document bytes.
				remoteWrite(t, file, strings.Replace(string(original), `"document_id":"charlie"`, `"document_id":"retired"`, 1))
			case "project":
				remoteWrite(t, file, strings.Replace(string(original), "c/notes.md", "x/notes.md", 1))
			case "replacement":
				remoteWrite(t, file+".new", string(original))
				if err := os.Rename(file+".new", file); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			// No intervening request or document event can drive revocation.
			agent.closed()
			human.closed()
			remoteWrite(t, file, string(original))
			if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			a.read(a.send(browser("/api/workspace"), 401))
			a.workspace(w.bot, endpoint+"events", nil, 401)
			a.workspace(w.bot, endpoint+"threads", post, 401)
			w.refuse(t, w.editor, "list", "--json")
			w.refuse(t, w.bot, "doc", "charlie", "read", "--json")
			if list := c.request(t, "tools/list", params{}); list.Error == nil || len(list.Result.Tools) != 0 || discoverAgent(t, c).Error == nil {
				t.Fatal("tool discovery survived workspace revocation")
			}
			c.denied(t, "tree", params{})
			c.denied(t, "read", params{"document_id": "charlie"})
			c.denied(t, "reply", params{"document_id": "charlie", "id": w.topic, "body": "Revoked"})
			stop()
			w.serveWorkspaceAt(t, w.dir, strings.TrimPrefix(w.base, "https://"))
			fresh := w.api(t)
			if got := decode[response](t, fresh.workspace(w.bot, endpoint+"document", nil, 200)); got.Instance == v.Instance || got.Instance == "" {
				t.Fatal("restart reused the old agent instance")
			}
			fresh.workspace(w.bot, endpoint+"threads", post, 409)
			idle.denied(t, "reply", params{"document_id": "charlie", "id": w.topic, "body": "Wrong instance"})
			idle.denied(t, "read", params{"document_id": "charlie"})
			if discoverAgent(t, idle).Error == nil {
				t.Fatal("MCP silently adopted a replacement server")
			}
			if before != w.contents(t, remoteReview("charlie")) {
				t.Fatal("old workspace binding committed a write")
			}
		})
	}
}

func TestWorkspaceRemoteOrigin(t *testing.T) {
	w := newRemoteProject(t)
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("workspace client followed a redirect or contacted open HTTP")
	}))
	defer trap.Close()
	pair, err := tls.LoadX509KeyPair(w.cert, w.key)
	if err != nil {
		t.Fatal(err)
	}
	var seen atomic.Int32
	redirect := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/api/workspace" || r.Header.Get("Authorization") != "Bearer "+w.bot {
			t.Error("unexpected endpoint or credential")
		}
		seen.Add(1)
		http.Redirect(rw, r, trap.URL, http.StatusTemporaryRedirect)
	}))
	redirect.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	redirect.StartTLS()
	defer redirect.Close()
	t.Setenv("DOCT_ORIGIN", redirect.URL)
	w.base = trap.URL
	w.refuse(t, w.bot, "mcp", "--as", "bot", "--allow", remoteScope)
	w.base = redirect.URL + "/d/alpha"
	w.refuse(t, w.bot, "list", "--json")
	w.base = redirect.URL
	w.refuse(t, w.bot, "search", "--query", "Sensitive text", "--json")
	w.refuse(t, w.bot, "mcp", "--as", "bot", "--allow", remoteScope)
	t.Setenv("DOCT_ORIGIN", "https://"+trap.Listener.Addr().String())
	w.refuse(t, w.bot, "list", "--json")
	if seen.Load() != 2 {
		t.Fatal("expected only one request each from CLI and MCP to the trusted origin")
	}
}
