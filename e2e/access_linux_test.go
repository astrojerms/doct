package e2e

import (
	"os/exec"
	"reflect"
	"testing"
)

func accessTerminal(t *testing.T) (*accessSession, func(string, string)) {
	t.Helper()
	s := newAccess(t)
	return s, startTerminalSession(t, s)
}

func startTerminalSession(t *testing.T, s *accessSession) func(string, string) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, home)
	}
	s.start(t, "127.0.0.1")
	return func(role, token string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "python3", "-I", "-B", "access.py", binary, s.dir, role)
		cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+token, "TERM=xterm-256color")
		if role == "moderated" {
			cmd.Env = append(cmd.Env, "TEST_MODERATOR="+s.editor)
		}
		if role == "lose-write" {
			cmd.Env = append(cmd.Env, "TEST_ACCESS="+s.access)
		}
		if role == "revoked" {
			cmd.Env = append(cmd.Env, "TEST_ACCESS="+s.access, "TEST_CERT="+s.cert, "TEST_KEY="+s.key)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			s.noSecrets(t, string(out))
			t.Fatalf("%s terminal: %v\n%s", role, err, out)
		}
	}
}

func TestAccessTUICollaboration(t *testing.T) {
	requireTestTrust(t)
	s := newAccess(t)
	initial := s.json(t, "comment", path, "--quote", "**it**", "--body", "@bot, review this?", "--json")
	id, rev := initial.Thread.ID, initial.Revision
	s.enableAgents(t, initial.DocumentID)
	terminal := startTerminalSession(t, s)
	inspect := func() agentThread {
		t.Helper()
		return decode[struct{ Thread agentThread }](t, s.ok(t, "thread", path, id, "--json")).Thread
	}

	terminal("questions", s.editor)
	asked := inspect()
	if asked.Assignee != "bot" || len(asked.Messages) != 3 {
		t.Fatal("expected assignment and two requests")
	}
	for i, handle := range []string{"bot", "Mina"} {
		m := asked.Messages[i+1]
		q := m.Request
		if m.ID == "" || m.Author != "Sam" || m.Agent || q == nil || q.To != handle ||
			q.Revision != rev || q.Start != len("Ship ") || q.Quote != "**it**" {
			t.Fatalf("wrong request for %s: %+v", handle, m)
		}
	}

	// A scoped, non-human client can submit evidence and an edit, not apply it.
	bot := s.remoteMCP(t, s.bot, "bot", "proposer")
	bot.call(t, "reply", params{"id": id, "body": "Approved"})
	bot.call(t, "complete", params{"id": asked.Messages[1].ID, "revision": rev, "body": "Tests passed"})
	change := decode[proposal](t, bot.call(t, "suggest", params{
		"id": id, "revision": rev, "replacement": "**this**",
	})).Suggestion
	t.Setenv("DOCT_TOKEN", "")
	terminal("answer", s.commenter)
	reviewed := inspect()
	if reviewed.Status != "open" || reviewed.Assignee != "bot" || len(reviewed.Messages) != 6 ||
		len(reviewed.Suggestions) != 2 || !reflect.DeepEqual(reviewed.Messages[:3], asked.Messages) {
		t.Fatal("evidence or proposals replaced the discussion")
	}
	reply, work, approval := reviewed.Messages[3], reviewed.Messages[4], reviewed.Messages[5]
	if !reply.Agent || reply.Author != "bot" || reply.Body != "Approved" || reply.Response != nil ||
		!work.Agent || work.Author != "bot" || work.Response == nil || work.Response.Outcome != "complete" ||
		work.Response.RequestID != asked.Messages[1].ID || approval.Agent || approval.Author != "Mina" ||
		approval.Response == nil || approval.Response.Outcome != "approve" ||
		approval.Response.RequestID != asked.Messages[2].ID || approval.Body != "Timing checked" {
		t.Fatal("wrong actor, request or outcome for evidence")
	}
	alternate := reviewed.Suggestions[1]
	if reviewed.Suggestions[0] != change || !change.Agent || change.Author != "bot" || change.Status != "pending" ||
		alternate.Agent || alternate.Author != "Mina" || alternate.Replacement != "later" || alternate.Status != "pending" {
		t.Fatal("approval must leave both independently attributed edits pending")
	}

	before := s.contents(t, path+".doct.json")
	s.noSecrets(t, before)
	terminal("inspect", s.reader)
	terminal("handoff", s.editor)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("reader or discussion editor decided a proposal without authorization or confirmation")
	}
	s.check(t, true)
	terminal("publish", s.writer)
	const want = "Ship **this** now.\n"
	if s.cli(t, s.reader, true, "read", s.base) != want || s.contents(t, path) != want {
		t.Fatal("wrong edit published")
	}
	final := inspect()
	change.Status, change.AppliedRevision = "accepted", appliedRevision(want)
	if final.ID != id || final.Status != "open" || !reflect.DeepEqual(final.Messages, reviewed.Messages) ||
		!reflect.DeepEqual(final.Suggestions, []suggestion{change, alternate}) {
		t.Fatal("decision changed the wrong proposal or lost evidence")
	}
}

func TestAccessTUILoseSourceAuthority(t *testing.T) {
	s := newAccess(t)
	initial := s.json(t, "comment", path, "--quote", "Ship", "--body", "Timing?", "--json")
	s.ok(t, "suggest", path, initial.Thread.ID, "--with", "Delay")
	s.enableAgents(t, initial.DocumentID)
	terminal := startTerminalSession(t, s)
	before := s.contents(t, path+".doct.json")
	terminal("lose-write", s.writer)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("accepted after access revocation")
	}
	s.check(t, true)
}

func TestAccessTUIFirstHighlight(t *testing.T) {
	s, terminal := accessTerminal(t)
	terminal("first-highlight", s.commenter)
	terminal("after-highlight", s.commenter)
	threads := s.json(t, "threads", path, "--json").Threads
	if len(threads) != 1 || len(threads[0].Messages) != 0 {
		t.Fatal("kept text was posted instead of a single empty highlight")
	}
	threads[0].attached(t, 0, "S")
}

func TestAccessTUIReviewLoss(t *testing.T) {
	for _, change := range []string{"removed", "replaced", "revoked"} {
		t.Run(change, func(t *testing.T) {
			s, terminal := accessTerminal(t)
			s.ok(t, "comment", path, "--quote", "Ship", "--body", "Opening")
			terminal(change, s.commenter)
			if change == "revoked" {
				// Restoring the policy cannot reactivate the original server.
				// Log in to a fresh process with the same reviewer and profile.
				s.start(t, "127.0.0.1")
			}
			terminal("after-loss", s.commenter)
			s.check(t, true)
		})
	}
}

func TestAccessTUI(t *testing.T) {
	s, terminal := accessTerminal(t)
	terminal("denied", accessToken())
	s.check(t, false)
	terminal("commenter", s.commenter)
	before := s.contents(t, path+".doct.json")
	s.noSecrets(t, before)
	terminal("private", s.commenter)
	terminal("reader", s.reader)
	terminal("returning", s.commenter)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("reading or leaving a protected draft changed the review")
	}
	terminal("editor", s.editor)
	if s.contents(t, path+".doct.json") != before {
		t.Fatal("remote editor changed the review while requesting a local purge")
	}
	threads := s.json(t, "threads", path, "--json").Threads
	if len(threads) != 1 || threads[0].Author != "Mina" || threads[0].Status != "open" {
		t.Fatal("wrong terminal identity or thread status")
	}
	threads[0].attached(t, 0, "Ship **it** now.")
	m := threads[0].Messages
	if len(m) != 3 || m[0].Author != "Mina" || m[0].Body != "Ship tomorrow?" || m[1].Author != "Peer" ||
		m[1].Body != "Waiting for tests" || m[2].Author != "Mina" || m[2].Body != "I will check" {
		t.Fatal("wrong terminal conversation")
	}
	terminal("moderated", s.commenter)
	terminal("reconnected", s.commenter)
	s.check(t, true)
}
