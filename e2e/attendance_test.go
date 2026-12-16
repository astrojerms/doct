//go:build linux || darwin

package e2e

import (
	"archive/zip"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type attendanceView struct {
	Instance, Revision string
	DocumentID         string `json:"document_id"`
	Actor              params
}

// Keep the inspected binding and the private lease separate. Two tabs can
// start with exactly the same snapshot and cookie, but not share an opt-in.
type attendee struct {
	api                        accessAPI
	token, prefix, name, lease string
	cookie                     *http.Cookie
	view                       attendanceView
}

func (a accessAPI) visitor(token string, cookie *http.Cookie, prefix string) attendee {
	a.t.Helper()
	v := attendee{api: a, token: token, cookie: cookie, prefix: prefix}
	raw := v.call("document", nil, 200)
	noAttendance(a.t, raw)
	v.view = decode[attendanceView](a.t, raw)
	v.name, _ = v.view.Actor["name"].(string)
	return v
}

func openVisitor(t *testing.T, url, name string) attendee {
	t.Helper()
	a := accessAPI{discussionAPI{base: url, client: presentationClient}, t}
	v := a.visitor("", nil, "")
	v.name = name
	return v
}

func (v attendee) call(endpoint string, data params, status int) string {
	a := v.api
	a.t.Helper()
	var body string
	if data != nil {
		body = remoteJSON(a.t, data)
	}
	req := a.newRequest(v.prefix+"/api/"+endpoint, body)
	if v.token != "" {
		req.Header.Set("Authorization", "Bearer "+v.token)
	}
	if v.cookie != nil {
		req.AddCookie(v.cookie)
	}
	if a.protected == nil {
		got := sendPresentation(a.t, req)
		if got.status != status {
			a.t.Fatalf("%s %v: got %d, want %d", endpoint, data["op"], got.status, status)
		}
		return got.text
	}
	res := a.send(req, status)
	if endpoint == "presence" && status == 200 {
		contains(a.t, res.Header.Get("Cache-Control"), "no-store")
	}
	return a.read(res)
}

func (v attendee) body(op string) params {
	p := params{"op": op, "instance": v.view.Instance, "document_id": v.view.DocumentID}
	if op != "join" {
		p["lease"] = v.lease
	} else if v.view.Actor != nil {
		p["expected_actor"] = v.view.Actor
	} else {
		p["name"] = v.name
	}
	return p
}

// Check every public field, including self:false. No per-device IDs, roles,
// counts or another participant's renewal evidence belong in this reply.
func (v *attendee) expect(op string, others ...string) {
	t := v.api.t
	t.Helper()
	got := decode[params](t, v.call("presence", v.body(op), 200))
	if got["instance"] != v.view.Instance || got["document_id"] != v.view.DocumentID {
		t.Fatalf("%s: response for another session or document", op)
	}
	if op == "leave" {
		if len(got) != 2 {
			t.Fatal("leave returned more than the binding")
		}
		return
	}
	lease, _ := got["lease"].(string)
	if len(got) != 4 || lease == "" || op == "refresh" && lease != v.lease {
		t.Fatalf("%s: missing or changed lease, or unexpected fields", op)
	}
	v.lease = lease
	list, _ := got["participants"].([]any)
	var names []string
	self := 0
	for _, item := range list {
		person, _ := item.(map[string]any)
		name, _ := person["name"].(string)
		mine, ok := person["self"].(bool)
		if len(person) != 2 || name == "" || !ok {
			t.Fatal("expected only a display name and a self marker")
		}
		if mine {
			if name != v.name {
				t.Fatal("self marker on the wrong participant")
			}
			self++
		} else {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	slices.Sort(others)
	if self != 1 || !slices.Equal(names, others) {
		t.Fatalf("%s as %s: got %d self entries and %q, want one self and %q", op, v.name, self, names, others)
	}
}

func noAttendance(t *testing.T, raw string, private ...string) {
	t.Helper()
	if strings.Contains(raw, `"participants"`) || strings.Contains(raw, `"lease"`) || strings.Contains(raw, `"presence"`) {
		t.Fatal("unexpected presence fields")
	}
	for _, value := range private {
		if strings.Contains(raw, value) {
			t.Fatal("disclosed participation outside a joined client's list")
		}
	}
}

func (a accessAPI) signIn(token string, prior *http.Cookie) *http.Cookie {
	a.t.Helper()
	req := a.newRequest("/api/login", remoteJSON(a.t, params{"token": token}))
	if prior != nil {
		req.AddCookie(prior)
	}
	res := a.send(req, 200)
	a.read(res)
	return res.Cookies()[0]
}

func TestAttendanceHumanClients(t *testing.T) {
	s := newAccess(t)
	first := s.json(t, "comment", path, "--quote", "Ship", "--body", "Check the date", "--json")
	proposalID := decode[proposal](t, s.ok(t, "suggest", path, first.Thread.ID, "--with", "Hold", "--json")).Suggestion.ID
	s.enableAgents(t, first.DocumentID)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	before := s.contents(t, path+".doct.json")
	observer := a.visitor(s.commenter, nil, "")
	observer.expect("join")
	cookie := a.signIn(s.reader, nil)
	one := a.visitor("", cookie, "")
	two := one
	terminal := a.visitor(s.reader, nil, "")
	one.expect("join", "Mina")
	two.expect("join", "Mina")
	terminal.expect("join", "Mina")
	if one.lease == two.lease || one.lease == terminal.lease || two.lease == terminal.lease {
		t.Fatal("joined clients shared private evidence")
	}
	observer.expect("refresh", "Lee")
	one.call("threads", params{"op": "reply", "id": first.Thread.ID, "revision": one.view.Revision, "instance": one.view.Instance, "body": "Not allowed"}, 403)
	for _, token := range []string{s.observer, s.checker, s.bot} {
		agent := a.visitor(token, nil, "")
		noAttendance(t, agent.call("presence", agent.body("join"), 403), "Mina", "Lee")
	}
	for _, token := range []string{"", accessToken(), s.reader} {
		bad := one
		bad.token = token
		if token != s.reader {
			bad.cookie = nil
		}
		noAttendance(t, bad.call("presence", bad.body("refresh"), 401), "Mina", "Lee", one.lease)
	}
	one.expect("leave")
	two.expect("refresh", "Mina")
	two.expect("leave")
	observer.expect("refresh", "Lee")
	// Signing out a separate browser login is not a principal-wide leave.
	browser := a.visitor("", a.signIn(s.reader, nil), "")
	browser.expect("join", "Mina")
	browser.call("logout", params{"instance": browser.view.Instance}, 200)
	terminal.expect("refresh", "Mina")
	terminal.expect("leave")
	observer.expect("refresh")

	// A replacement login must end even an idle tab's participation. Neither
	// its old cookie nor the new cookie with the old view can resume it.
	one.expect("join", "Mina")
	editorCookie := a.signIn(s.editor, cookie)
	observer.expect("refresh")
	noAttendance(t, one.call("presence", one.body("refresh"), 401), "Mina")
	editor := a.visitor("", editorCookie, "")
	noAttendance(t, editor.call("presence", one.body("refresh"), 409), "Mina")
	editor.expect("join", "Mina")
	observer.expect("refresh", "Sam")
	view := decode[response](t, editor.call("document", nil, 200))
	editor.call("threads", collaborationAction(t, view, "accept", proposalID), 403)
	editor.call("logout", params{"instance": editor.view.Instance}, 200)
	observer.expect("refresh")
	noAttendance(t, editor.call("presence", editor.body("refresh"), 401), "Mina")
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("participating changed the review or granted discussion authority")
	}
	s.check(t, true)
}

func TestAttendanceIdleRevocation(t *testing.T) {
	s := newAccess(t)
	s.start(t, "127.0.0.1")
	a := s.api(t)
	browser := a.visitor("", a.signIn(s.reader, nil), "")
	terminal := a.visitor(s.commenter, nil, "")
	// A separate, idle event stream gives a positive signal of detection.
	// It must close cleanly without a single presence-driven invalidation.
	stream := a.subscribe(a.bearer("/api/events", s.editor))
	browser.expect("join")
	terminal.expect("join", "Lee")
	browser.expect("refresh", "Mina")
	config, err := os.ReadFile(s.access)
	if err != nil {
		t.Fatal(err)
	}
	remoteWrite(t, s.access, strings.Replace(string(config), s.reader, accessToken(), 1))
	stream.closed()
	remoteWrite(t, s.access, string(config))
	for _, v := range []attendee{browser, terminal} {
		for _, op := range []string{"refresh", "join"} {
			noAttendance(t, v.call("presence", v.body(op), 401), "Lee", "Mina", v.lease)
		}
	}
	s.check(t, false)
}

func TestAttendanceWorkspace(t *testing.T) {
	w := newRemoteProject(t)
	w.startWorkspace(t, w.dir)
	a := w.api(t)
	tree := a.workspace(w.editor, "/api/workspace", nil, 200)
	bravo := a.visitor(w.editor, nil, "/d/bravo")
	charlie := a.visitor(w.commenter, nil, "/d/charlie")
	bravo.expect("join")
	charlie.expect("join")
	bravo.expect("refresh")
	// Sam has both grants. Even the source and thread IDs match.
	const other = "/d/charlie/api/presence"
	misrouted := bravo.body("refresh")
	noAttendance(t, a.workspace(w.editor, other, misrouted, 409), "Mina", "Sam")
	misrouted["document_id"] = "charlie"
	noAttendance(t, a.workspace(w.editor, other, misrouted, 409), "Mina", "Sam")
	bravo.expect("refresh")
	charlie.expect("refresh")
	unknown := a.workspace(w.reader, "/d/unknown/api/presence", bravo.body("join"), 404)
	if denied := a.workspace(w.reader, "/d/bravo/api/presence", bravo.body("join"), 404); denied != unknown {
		t.Fatal("ungranted presence revealed an existing document")
	}
	agent := a.visitor(w.bot, nil, "/d/charlie")
	noAttendance(t, agent.call("presence", agent.body("join"), 403), "Mina", "Sam")
	if tree != a.workspace(w.editor, "/api/workspace", nil, 200) {
		t.Fatal("participation changed the workspace tree")
	}
	for _, query := range []params{{"op": "search", "query": "owner"}, {"op": "inbox"}} {
		noAttendance(t, a.workspace(w.editor, "/api/workspace", query, 200), "Mina", bravo.lease, charlie.lease)
	}
	// Substituting another granted review must not move Sam into it or take
	// the independent review offline.
	remoteWrite(t, filepath.Join(w.dir, remoteReview("bravo")), w.contents(t, remoteReview("charlie")))
	noAttendance(t, bravo.call("presence", bravo.body("refresh"), 404), "Mina", "Sam", "CharlieNote")
	charlie.expect("refresh")
}

func TestAttendanceBeforeFirstComment(t *testing.T) {
	d := newDraft(t, "Ship this plan.")
	url := d.serve(t)
	one := openVisitor(t, url, "QuietReader")
	two := openVisitor(t, url, "SecondReader")
	one.expect("join")
	two.expect("join", one.name)
	one.expect("refresh", two.name)
	one.expect("leave")
	two.expect("leave")
	d.check(t, false)
	one.expect("join")
	first := d.json(t, "comment", path, "--quote", "Ship", "--body", "When?", "--json")
	fresh := openVisitor(t, url, "NewReader")
	if one.view.DocumentID != "" || fresh.view.DocumentID != first.DocumentID || first.DocumentID == "" {
		t.Fatal("expected a new review identity on first comment")
	}
	fresh.expect("join")
	noAttendance(t, one.call("presence", one.body("refresh"), 409), fresh.name)
	noAttendance(t, d.contents(t, path+".doct.json"), one.name, two.name, fresh.name, one.lease, fresh.lease)
	d.check(t, true)
}

func TestAttendanceSharing(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "Ship this plan.")
	id := d.json(t, "highlight", path, "--quote", "Ship", "--json").Thread.ID
	d.ok(t, "reply", path, id, "--author", "EarlierAuthor", "--body", "EarlierReply")
	old := d.checkpoint(t)
	before := d.contents(t, path+".doct.json")
	url := d.serve(t)
	reader := openVisitor(t, url, "SilentParticipant")
	reader.expect("join")
	d.edit(t, d.source+"\nTomorrow.\n")
	reader.expect("refresh")
	private := []string{reader.name, reader.lease}
	for _, raw := range []string{
		reader.call("document", nil, 200), d.ok(t, "threads", url, "--json"),
		d.mcp(t, "agent", "reader").call(t, "threads", params{}),
	} {
		noAttendance(t, raw, private...)
		contains(t, raw, "EarlierAuthor", "EarlierReply")
	}
	d.ok(t, "compare", path, old.ID, "current", "--html", "-o", "comparison.html")
	noAttendance(t, d.contents(t, "comparison.html"), private...)
	d.ok(t, "export", path, "--html", "--with-discussions", "-o", "read.html")
	page := d.contents(t, "read.html")
	noAttendance(t, page, private...)
	contains(t, page, "EarlierAuthor", "EarlierReply")
	d.ok(t, "pack", path, "--with-discussions", "-o", "share.doct")
	archive, err := zip.OpenReader(filepath.Join(d.dir, "share.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, file := range archive.File {
		data, err := fs.ReadFile(archive, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		noAttendance(t, file.Name, private...)
		noAttendance(t, string(data), private...)
	}
	d.ok(t, "unpack", "share.doct", "-o", "received")
	recipient := draft{dir: filepath.Join(d.dir, "received")}
	contains(t, recipient.ok(t, "thread", path, id, "--json"), "EarlierAuthor", "EarlierReply")
	other := openVisitor(t, recipient.serve(t), "Recipient")
	other.expect("join")
	noAttendance(t, other.call("presence", reader.body("refresh"), 409), other.name)
	reader.expect("refresh")
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("joining or sharing changed the original review")
	}
}

func TestAttendancePresentation(t *testing.T) {
	store := isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	p := startPresentation(t, d, "", "present", path, "--wait")
	before := d.contents(t, path+".doct.json")
	sessions := d.ok(t, "sessions", "--json")
	reader := openVisitor(t, p.URL, "PresentationReader")
	peer := openVisitor(t, p.URL, "PresentationPeer")
	reader.expect("join")
	peer.expect("join", reader.name)
	reader.expect("refresh", peer.name)
	peer.expect("leave")
	reader.expect("refresh")
	checkHostJSON(t, d.ok(t, "feedback", p.ReviewID, "--json"), params{
		"review_id": p.ReviewID, "document_id": p.DocumentID, "cursor": 0, "finished": false, "events": []hostEvent{},
	})
	if d.contents(t, path+".doct.json") != before || d.ok(t, "sessions", "--json") != sessions {
		t.Fatal("participation changed presentation records")
	}
	// The first event seen by --wait must be real feedback. Interrupt with
	// a participant still joined, then resume on exactly the same URL.
	event := hostDelivery(t, p, 1, "first-real-feedback", "Keep this note", false)
	checkHostJSON(t, string(p.line(t)), event)
	reader.expect("refresh")
	p.kill(t)
	q := startPresentation(t, d, "", "resume", p.ReviewID, "--addr", strings.TrimPrefix(p.URL, "http://"))
	fresh := openVisitor(t, q.URL, "ResumedReader")
	fresh.expect("join")
	noAttendance(t, reader.call("presence", reader.body("refresh"), 409), fresh.name)
	checkHostJSON(t, d.ok(t, "feedback", q.ReviewID, "--json"), params{
		"review_id": q.ReviewID, "document_id": q.DocumentID, "cursor": 1, "finished": false, "events": []hostEvent{event},
	})
	q.stop(t)
	private := []string{reader.name, reader.lease, peer.name, peer.lease, fresh.name, fresh.lease}
	noAttendance(t, d.contents(t, path+".doct.json"), private...)
	if err := filepath.WalkDir(store, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(name)
		noAttendance(t, string(data), private...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	d.check(t, true)
}
