package e2e

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Keep raw bodies available: decoding just the displayed fields would miss a
// disclosure in a nested object, an error or an otherwise unused field.
type discussionAPI struct {
	base      string
	client    *http.Client
	protected *accessSession
}

func (a discussionAPI) request(t *testing.T, token string, action params, status int) string {
	t.Helper()
	method, endpoint := http.MethodGet, "/api/document"
	var data []byte
	if action != nil {
		method, endpoint = http.MethodPost, "/api/threads"
		var err error
		data, err = json.Marshal(action)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), method, a.base+endpoint, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if a.protected != nil {
		a.protected.noSecrets(t, text)
	}
	if res.StatusCode != status || status >= 400 && decode[struct{ Error string }](t, text).Error == "" {
		t.Fatalf("%s %s %v: expected %d, got %s: %s", method, endpoint, action["op"], status, res.Status, text)
	}
	return text
}

func (a discussionAPI) snapshot(t *testing.T, token string) response {
	t.Helper()
	return decode[response](t, a.request(t, token, nil, 200))
}

func action(view response, op string, c control) params {
	p := params{"op": op, "id": c.ID, "guard": c.Guard, "revision": view.Revision, "instance": view.Instance}
	switch op {
	case "edit":
		p["body"] = "Correction"
	case "undo":
		p["undo"] = c.Undo
	}
	return p
}

func TestHistoryLiveIntent(t *testing.T) {
	d := newDraft(t, "Use one queue.\n")
	first := d.json(t, "comment", path, "--quote", "one", "--body", "OriginalPrivate", "--json")
	id, mid := first.Thread.ID, first.Thread.Messages[0].ID
	a := discussionAPI{base: d.serve(t), client: &http.Client{Timeout: 10 * time.Second}}
	view := a.snapshot(t, "")
	threadGuard, messageGuard := view.Threads[0].control(t, id), view.Threads[0].control(t, mid)
	before := d.contents(t, path+".doct.json")
	for key, status := range map[string]int{"instance": 409, "guard": 400, "revision": 400} {
		p := action(view, "delete", messageGuard)
		delete(p, key)
		a.request(t, "", p, status)
	}
	p := action(view, "delete", messageGuard)
	p["instance"] = "replaced"
	a.request(t, "", p, 409)
	p = action(view, "edit", messageGuard)
	p["author"] = "Sam"
	a.request(t, "", p, 400)
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("invalid intent changed the review")
	}
	d.ok(t, "reply", path, id, "--body", "Independent")
	before = d.contents(t, path+".doct.json")
	a.request(t, "", action(view, "delete-thread", threadGuard), 409)
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("stale thread deletion changed a concurrent reply")
	}
	out := a.request(t, "", action(view, "edit", messageGuard), 200)
	exclude(t, out, "OriginalPrivate")
	contains(t, out, "Correction", "Independent")
	edit := decode[response](t, out).Thread.control(t, mid)
	before = d.contents(t, path+".doct.json")
	for _, op := range []string{"edit", "delete"} {
		exclude(t, a.request(t, "", action(view, op, messageGuard), 409), "OriginalPrivate")
	}
	p = action(view, "undo", edit)
	delete(p, "undo")
	a.request(t, "", p, 400)
	a.request(t, "", action(view, "purge", edit), 403)
	d.rejectUpdate(t, "purge", a.base, mid)
	d.rejectUpdate(t, "purge", a.base, mid, "--confirm", edit.Guard)
	d.rejectUpdate(t, "edit", a.base, mid, "--guard", messageGuard.Guard, "--body", "Overwritten")
	if d.contents(t, path+".doct.json") != before || edit.Purge {
		t.Fatal("open access exposed purge or changed the correction")
	}
	// Both writers start with one displayed intent and one Markdown revision.
	// Exactly one must win, including when both loaded before either published.
	start := make(chan struct{})
	var writers sync.WaitGroup
	var won [2]bool
	for i, target := range []string{path, a.base} {
		writers.Go(func() {
			<-start
			out, stderr, err := d.run(t, "edit", target, mid, "--body", target, "--guard", edit.Guard, "--revision", first.Revision)
			won[i] = err == nil
			if err == nil && stderr != "" || err != nil && (out != "" || stderr == "") {
				t.Errorf("edit %s: stdout %q stderr %q (%v)", target, out, stderr, err)
			}
		})
	}
	close(start)
	writers.Wait()
	now := d.detail(t, path, id)
	if won[0] == won[1] || won[0] && now.Messages[0].Body != path || won[1] && now.Messages[0].Body != a.base || now.Messages[1].Body != "Independent" {
		t.Fatalf("competing edits: wins %v, result %+v", won, now.Messages)
	}
	d.rejectUpdate(t, "undo", path, mid, "--guard", now.control(t, mid).Guard, "--undo", edit.Undo)
	d.edit(t, "New heading\n"+d.source)
	a.request(t, "", action(view, "delete", now.control(t, mid)), 409)
	d.rejectUpdate(t, "edit", a.base, mid, "--body", "stale", "--guard", now.control(t, mid).Guard, "--revision", first.Revision)
	if got := d.undo(t, a.base, now.control(t, mid)); got.Messages[0].Body != "Correction" || got.control(t, mid).Undo != "" {
		t.Fatalf("undo exposed a previous correction: %+v", got)
	}
	d.check(t, true)
}

func TestHistoryProtectedOwnership(t *testing.T) {
	s := newAccess(t)
	legacy := s.json(t, "comment", path, "--quote", "Ship", "--body", "Legacy", "--author", "Mina", "--json")
	id := legacy.Thread.ID
	s.ok(t, "reply", s.serve(t), id, "--body", "Open", "--author", "Mina")
	s.start(t, "127.0.0.1")
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: s.roots}}}
	defer client.CloseIdleConnections()
	a := discussionAPI{base: s.base, client: client, protected: s}
	owner := a.snapshot(t, s.commenter)
	out := a.request(t, s.commenter, params{"op": "reply", "id": id, "body": "VerifiedPrivate", "author": "Sam", "revision": owner.Revision, "instance": owner.Instance}, 200)
	th := decode[response](t, out).Thread
	mid := th.Messages[2].ID
	if th.Messages[2].Author != "Mina" || !th.control(t, mid).Manage || th.control(t, id).Manage {
		t.Fatalf("wrong authority for verified contribution: %+v", th)
	}
	before := s.contents(t, path+".doct.json")
	s.noSecrets(t, before)
	stored := decode[struct {
		Version int
		History []struct{ Target, Owner string }
	}](t, before)
	var proof string
	for _, h := range stored.History {
		if h.Target == mid {
			proof = h.Owner
		}
	}
	if stored.Version != 2 || proof == "" {
		t.Fatal("verified reply did not record private v2 ownership")
	}
	exclude(t, out, proof)
	reader := a.snapshot(t, s.reader)
	for _, m := range th.Messages[:2] {
		if th.control(t, m.ID).Manage {
			t.Fatal("display name established ownership")
		}
		for _, op := range []string{"edit", "delete"} {
			a.request(t, s.commenter, action(owner, op, th.control(t, m.ID)), 403)
		}
	}
	for _, op := range []string{"unhighlight", "delete-thread"} {
		a.request(t, s.commenter, action(owner, op, th.control(t, id)), 403)
	}
	a.request(t, s.reader, action(reader, "edit", th.control(t, mid)), 403)
	if reader.Threads[0].control(t, mid).Manage || s.contents(t, path+".doct.json") != before {
		t.Fatal("protected role exceeded its authority")
	}
	out = a.request(t, s.commenter, action(owner, "edit", th.control(t, mid)), 200)
	exclude(t, out, proof, "VerifiedPrivate")
	edit := decode[response](t, out).Thread.control(t, mid)
	if edit.Undo == "" || edit.Purge {
		t.Fatalf("wrong self-edit controls: %+v", edit)
	}
	a.request(t, s.commenter, action(owner, "undo", edit), 200)
	th = a.snapshot(t, s.commenter).Threads[0]
	if th.Messages[2].Body != "VerifiedPrivate" {
		t.Fatal("commenter could not restore their own message")
	}
	t.Run("URL", func(t *testing.T) {
		requireTestTrust(t)
		link := decode[response](t, s.cli(t, s.reader, true, "link", s.base, mid, "--json")).Link
		checkMessageLink(t, link, s.base, legacy.DocumentID, id, mid)
		s.cli(t, s.reader, false, "edit", s.base, mid, "--guard", th.control(t, mid).Guard, "--body", "bad")
		s.cli(t, s.editor, false, "purge", s.base, mid)
	})
	// A second HTTPS authority uses the same source, sidecar, account and
	// token. Neither the name nor the shared secret alone proves ownership.
	s.start(t, "127.0.0.1")
	other := discussionAPI{base: s.base, client: client, protected: s}
	foreign := other.snapshot(t, s.commenter)
	if foreign.Threads[0].control(t, mid).Manage {
		t.Fatal("ownership crossed authorities")
	}
	other.request(t, s.commenter, action(foreign, "delete", th.control(t, mid)), 403)
	editor := a.snapshot(t, s.editor)
	out = a.request(t, s.editor, action(editor, "delete", th.control(t, mid)), 200)
	exclude(t, out, proof, "VerifiedPrivate")
	deleted := decode[response](t, out).Thread.control(t, mid)
	if deleted.Undo == "" || deleted.Purge {
		t.Fatalf("wrong moderator controls: %+v", deleted)
	}
	before = s.contents(t, path+".doct.json")
	for _, token := range []string{s.reader, s.commenter} {
		out = a.request(t, token, nil, 200)
		exclude(t, out, proof, "VerifiedPrivate", deleted.Undo)
		v := decode[response](t, out)
		a.request(t, token, action(v, "undo", deleted), 403)
	}
	a.request(t, s.editor, action(editor, "purge", deleted), 403)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("unauthorized restore or purge changed the sidecar")
	}
	a.request(t, s.editor, action(editor, "undo", deleted), 200)
	s.check(t, true)
}

func TestHistoryCurrentProjection(t *testing.T) {
	const old, newer = "SupersededPrivate", "WithdrawnPrivate"
	d := newDraft(t, "Queue here.")
	first := d.json(t, "comment", path, "--quote", "Queue", "--body", "Visible", "--json")
	id := first.Thread.ID
	d.ok(t, "assign", path, id, "--to", "lee")
	th := d.json(t, "reply", path, id, "--body", old+" @sam", "--json").Thread
	mid := th.Messages[1].ID
	reader := d.mcp(t, "sam", "reader")
	if len(decode[response](t, reader.call(t, "inbox", params{})).Threads) != 1 {
		t.Fatal("missing initial mention")
	}
	a := discussionAPI{base: d.serve(t), client: &http.Client{Timeout: 10 * time.Second}}
	stream, err := a.client.Get(a.base + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	scanner := bufio.NewScanner(stream.Body)
	event := func() {
		t.Helper()
		data := false
		for scanner.Scan() {
			line := scanner.Text()
			exclude(t, line, old, newer)
			if line == "" && data {
				return
			}
			data = data || strings.HasPrefix(line, "data:")
		}
		t.Fatalf("missing event: %v", scanner.Err())
	}
	event()
	_, next := d.stream(t, "watch", path, "--json")
	cursor := decode[delta](t, next()).Cursor
	// Check both a connected observer and a reader resuming the prior cursor.
	observe := func(hidden, unmarked, withdrawn bool, private ...string) {
		t.Helper()
		event()
		snapshot := a.request(t, "", nil, 200)
		exclude(t, snapshot, private...)
		visible := decode[response](t, snapshot).Threads
		var nextCursor string
		for _, out := range []string{next(), d.ok(t, "changes", path, "--since", cursor, "--json"), reader.call(t, "changes", params{"since": cursor})} {
			exclude(t, out, private...)
			change := decode[delta](t, out)
			raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(change.Cursor, "v1."))
			if err != nil || change.Cursor == cursor || change.Revision != first.Revision || len(change.Sections) != 0 {
				t.Fatalf("invalid review-only delta: %+v", change)
			}
			exclude(t, string(raw), old, newer)
			if nextCursor == "" {
				nextCursor = change.Cursor
			}
			if hidden {
				if len(visible) != 0 || len(change.Threads) != 0 || !slices.Equal(change.RemovedThreads, []string{id}) {
					t.Fatalf("missing removal: %+v", change)
				}
				continue
			}
			if len(change.RemovedThreads) != 0 || len(change.Threads) != 1 || len(visible) != 1 || change.Threads[0].ID != id ||
				change.Threads[0].Unhighlighted != unmarked || change.Threads[0].Messages[1].Deleted != withdrawn || !slices.Equal(change.Threads[0].Messages, visible[0].Messages) {
				t.Fatalf("inconsistent visible change: %+v", change)
			}
		}
		cursor = nextCursor
	}
	inbox := func(name string, want bool) {
		t.Helper()
		threads := d.json(t, "inbox", path, "--as", name, "--json").Threads
		if want && (len(threads) != 1 || threads[0].ID != id) || !want && len(threads) != 0 {
			t.Fatalf("wrong %s inbox: %+v", name, threads)
		}
	}
	d.ok(t, "edit", path, mid, "--guard", th.control(t, mid).Guard, "--body", newer+" @jo")
	observe(false, false, false, old)
	inbox("jo", true)
	if len(decode[response](t, reader.call(t, "inbox", params{})).Threads) != 0 {
		t.Fatal("MCP retained superseded mention")
	}
	d.ok(t, "delete", a.base, mid, "--guard", d.detail(t, path, id).control(t, mid).Guard)
	observe(false, false, true, old, newer)
	inbox("jo", false)
	inbox("lee", true)
	d.ok(t, "unhighlight", path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	observe(false, true, true, old, newer)
	d.ok(t, "delete-thread", path, id, "--guard", d.detail(t, path, id).control(t, id).Guard)
	observe(true, true, true, old, newer, "Visible")
	inbox("lee", false)
	d.rejectUpdate(t, "reply", a.base, id, "--body", "hidden")
	d.reject(t, "link", path, first.Thread.Messages[0].ID)
	d.reject(t, "thread", a.base, id)
	d.undo(t, a.base, decode[response](t, d.ok(t, "trash", a.base, "--json")).recovery(t, id))
	observe(false, true, true, old, newer)
	inbox("lee", true)
	for _, out := range []string{d.ok(t, "thread", path, id), d.ok(t, "inbox", path, "--as", "lee", "--json"), reader.call(t, "thread", params{"id": id}), reader.call(t, "threads", params{})} {
		exclude(t, out, old, newer)
	}
	d.check(t, true)
}
