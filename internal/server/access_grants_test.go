//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
)

func TestPrivateGrantValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.json")
	human, bot := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	user := fmt.Sprintf(`{"name":"Jo","role":"editor","source_write":true,"token":%q}`, human)
	agent := fmt.Sprintf(`{"name":"bot.one","token":%q,"grants":[{"document_id":"one","role":"commenter"},{"document_id":"two","role":"reader"}]}`, bot)
	mixed := fmt.Sprintf(`{"users":[%s],"agents":[%s]}`, user, agent)
	load := func(data string, valid bool) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readAccessFor(path, nil)
		if (err == nil) != valid || err != nil && (strings.Contains(err.Error(), human) || strings.Contains(err.Error(), bot)) {
			t.Fatal("incorrect access validation or unsafe diagnostic")
		}
	}
	load(mixed, true)
	load(`{"agents":[`+agent+`]}`, true)
	load(`{"agents":[],"users":[]}`, false)
	for _, pair := range [][2]string{
		{`"editor"`, `"commenter"`}, {`"editor"`, `"reader"`}, {`"editor"`, `"proposer"`},
		{`true`, `"true"`}, {`true`, `null`}, {`"bot.one"`, `"jo"`}, {`"Jo"`, `"` + bot + `"`},
		{`"bot.one"`, `"bot one"`}, {`"bot.one"`, `"@bot"`}, {bot, human}, {bot, bot[:31]},
		{`"bot.one"`, `"bot-` + human + `-name"`}, {`"two"`, `"other-` + bot + `"`},
		{`"grants"`, `"source_write":false,"grants"`}, {`"grants"`, `"role":"reader","grants"`},
		{`"grants"`, `"grants":[],"grants"`}, {`"grants"`, `"` + bot + `"`},
		{`"reader"`, `"editor"`}, {`"reader"`, `"reader","source_write":true`},
		{`"two"`, `"one"`}, {`"two"`, `""`}, {`"two"`, `"*"`}, {`"two"`, `" one"`},
		{`"two"`, `"../one"`}, {`"two"`, `"one?"`}, {`"two"`, `null`},
		{agent, agent + `,` + strings.Replace(agent, bot, rand.Text()+rand.Text(), 1)},
		{agent, agent + `,` + strings.Replace(agent, "bot.one", "bot.two", 1)},
	} {
		load(strings.Replace(mixed, pair[0], pair[1], 1), false)
	}
	for _, grants := range []string{"", `,"grants":[]`, `,"grants":[{}]`, `,"grants":null`} {
		load(fmt.Sprintf(`{"agents":[{"name":"bot","token":%q%s}]}`, bot, grants), false)
	}
}

func startProtected(t *testing.T, s *site, config string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "access.json")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := readAccessFor(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := session.LocalView(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.protect(a, v.DocumentID); err != nil {
		t.Fatal(err)
	}
}

func TestScopedAgentAndHumanAuthority(t *testing.T) {
	s := newSite(t)
	initial, err := session.LocalApply(s.path, session.Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	id := initial.DocumentID
	reader, commenter, proposer := rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text()
	editor, writer := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	startProtected(t, s, fmt.Sprintf(`{"users":[
		{"name":"Eve","token":%q,"role":"editor"},
		{"name":"Pat","token":%q,"role":"editor","source_write":true}],
		"agents":[
		{"name":"lookup","token":%q,"grants":[{"document_id":"other","role":"proposer"},{"document_id":%q,"role":"reader"}]},
		{"name":"bot","token":%q,"grants":[{"document_id":%q,"role":"commenter"}]},
		{"name":"suggest","token":%q,"grants":[{"document_id":%q,"role":"proposer"}]}]}`,
		editor, writer, reader, id, commenter, id, proposer, id))
	for _, tc := range []struct{ token, name, role string }{
		{reader, "lookup", "reader"}, {commenter, "bot", "commenter"}, {proposer, "suggest", "proposer"},
	} {
		v := snapshot(t, s, tc.token, nil)
		if v.DocumentID != id || *v.Actor != (session.Actor{Name: tc.name, Role: tc.role, Agent: true}) {
			t.Fatal("incorrect document or authenticated agent grant")
		}
		loginAttempt := browserPost(s, "/api/login", fmt.Sprintf(`{"token":%q}`, tc.token), nil)
		w := request(t, s, loginAttempt, 401)
		if len(w.Result().Cookies()) != 0 || strings.Contains(w.Body.String(), tc.token) {
			t.Fatal("agent token acquired a login or was disclosed")
		}
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: tc.token})
		request(t, s, r, 401)
	}
	view := func(token string) session.View { return snapshot(t, s, token, nil) }
	add := session.Action{Op: "comment", Author: "Eve", Quote: "Plan", Body: "Why?"}
	applyAs(t, s, reader, view(reader), add, 403)
	thread := applyAs(t, s, commenter, view(commenter), add, 200)
	if thread.Author != "bot" || !thread.Messages[0].Agent || thread.Messages[0].Author != "bot" || thread.Controls[1].Manage {
		t.Fatal("agent could impersonate a human or moderate its own contribution")
	}
	replacement := ""
	proposal := session.Action{Op: "suggest", ID: thread.ID, Guard: thread.Controls[0].Guard, ExpectedDocumentID: &id, Replacement: &replacement}
	applyAs(t, s, commenter, view(commenter), proposal, 403)
	thread = applyAs(t, s, proposer, view(proposer), proposal, 200)
	if len(thread.Suggestions) != 1 || !thread.Suggestions[0].Agent || thread.Suggestions[0].Author != "suggest" {
		t.Fatal("missing proposer attribution")
	}
	decision := session.Action{Op: "accept", ID: thread.Suggestions[0].ID, Guard: thread.Controls[0].Guard, ExpectedDocumentID: &id}
	before := sidecar(t, s)
	for _, token := range []string{reader, commenter, proposer, editor} {
		v := view(token)
		if v.Actor.SourceWrite {
			t.Fatal("source permission was implied by a role")
		}
		applyAs(t, s, token, v, decision, 403)
	}
	for _, op := range []string{"init", "highlight", "assign", "unassign", "request", "resolve", "reopen", "reattach", "delete-thread", "purge"} {
		applyAs(t, s, proposer, view(proposer), session.Action{Op: op}, 403)
	}
	applyAs(t, s, commenter, view(commenter), session.Action{Op: "delete", ID: thread.Messages[0].ID, Guard: thread.Controls[1].Guard}, 403)
	reject := decision
	reject.Op = "reject"
	applyAs(t, s, proposer, view(proposer), reject, 403)
	if sidecar(t, s) != before || view(writer).Markdown != source {
		t.Fatal("denied decision or moderation changed files")
	}
	cookie := login(t, s, writer, nil)
	v := snapshot(t, s, "", cookie)
	if !v.Actor.SourceWrite || v.Actor.Agent || v.Actor.Name != "Pat" || !view(writer).Actor.SourceWrite {
		t.Fatal("missing human editor opt-in")
	}
	decision.Instance, decision.Revision = v.Instance, v.Revision
	body, err := json.Marshal(decision)
	if err != nil {
		t.Fatal(err)
	}
	request(t, s, browserPost(s, "/api/threads", string(body), cookie), 200)
	after, err := session.LocalView(s.path)
	if err != nil || after.Markdown != strings.Replace(source, "Plan", "", 1) || after.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatal("explicit source authority did not publish the selected deletion")
	}
}

func TestAgentGrantPinnedAtStartup(t *testing.T) {
	s := newSite(t)
	token := rand.Text() + rand.Text()
	config := fmt.Sprintf(`{"agents":[{"name":"bot","token":%q,"grants":[{"document_id":"one","role":"reader"},{"document_id":"two","role":"proposer"}]}]}`, token)
	startProtected(t, s, config)
	denied := func() {
		t.Helper()
		w := request(t, s, bearer(httptest.NewRequest("GET", s.origin+"/api/document", nil), token), 401)
		if strings.Contains(w.Body.String(), "Plan") {
			t.Fatal("protected source returned to an out-of-scope agent")
		}
	}
	install := func(id string) {
		t.Helper()
		data := fmt.Sprintf(`{"version":1,"document_id":%q,"threads":[]}`, id)
		if err := os.WriteFile(s.path+".doct.json", []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	denied()
	install("one")
	denied() // no implicit activation on initialization
	s = newHandler(s.path, s.host)
	startProtected(t, s, config)
	v := snapshot(t, s, token, nil)
	if v.Actor.Role != "reader" {
		t.Fatal("active grant inherited privileges from another review")
	}
	install("two")
	denied() // no grant switching on a replacement, even to another listed ID
	s = newHandler(s.path, s.host)
	startProtected(t, s, config)
	if snapshot(t, s, token, nil).Actor.Role != "proposer" {
		t.Fatal("restart did not select the matching grant")
	}
	if err := os.Remove(s.path + ".doct.json"); err != nil {
		t.Fatal(err)
	}
	denied()
}
