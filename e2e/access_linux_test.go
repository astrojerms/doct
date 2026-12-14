package e2e

import (
	"os/exec"
	"testing"
)

func accessTerminal(t *testing.T) (*accessSession, func(string, string)) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, home)
	}
	s := newAccess(t)
	s.start(t, "127.0.0.1")
	terminal := func(role, token string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "python3", "-I", "access.py", binary, s.dir, role)
		cmd.Env = append(cmd.Environ(), "DOCT_TOKEN="+token, "TERM=xterm-256color")
		if role == "moderated" {
			cmd.Env = append(cmd.Env, "TEST_MODERATOR="+s.editor)
		}
		if role == "revoked" {
			cmd.Env = append(cmd.Env, "TEST_ACCESS="+s.access, "TEST_CERT="+s.cert, "TEST_KEY="+s.key)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			s.noSecrets(t, string(out))
			t.Fatalf("%s terminal: %v\n%s", role, err, out)
		}
	}
	return s, terminal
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
	s, terminal := accessTerminal(t)
	s.ok(t, "comment", path, "--quote", "Ship", "--body", "Opening")
	for _, change := range []string{"removed", "replaced", "revoked"} {
		terminal(change, s.commenter)
		terminal("after-loss", s.commenter)
	}
	s.check(t, true)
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
