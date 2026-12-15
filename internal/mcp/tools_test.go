//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
)

func TestRejectInvalidCallsWithoutWriting(t *testing.T) {
	path := document(t)
	const message = `"quote":"é","body":"hello"`
	lines := []string{initialize, ready,
		`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"comment","arguments":{` + message + `}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"comment","arguments":{},"arguments":{` + message + `}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"comment","path":"other.md","arguments":{` + message + `}}}`,
		invoke(3, "comment", `null`), invoke(4, "comment", `[]`),
	}
	for _, extra := range []string{
		`"op":"read"`, `"author":"Eve"`, `"Author":"Eve"`, `"path":"other.md"`, `"role":"editor"`,
		`"agent":true`, `"source_write":true`, `"session":{}`, `"instance":"other"`, `"expected_document_id":"other"`,
		`"assignee":"bot"`, `"revision":""`, `"start":null`, `"start":-1`, `"start":0.5`, `"body":"duplicate"`, `"\u0062ody":"duplicate"`,
	} {
		lines = append(lines, invoke(len(lines), "comment", `{`+message+`,`+extra+`}`))
	}
	lines = append(lines, invoke(50, "comment", `{"quote":"é","body":"\ud800"}`),
		invoke(51, "comment", `{"quote":"é"}`), invoke(52, "comment", `{`+message+`,"revision":"stale"}`))
	r := conversation(t, path, "editor", lines...)
	if len(r) != len(lines)-2 {
		t.Fatalf("unexpected response count: %d", len(r))
	}
	for _, badEnvelope := range r[1:5] {
		badEnvelope.wantError(t, -32602)
	}
	for _, badInput := range r[5:] {
		badInput.content(t, true)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid call created a sidecar: %v", err)
	}
}

func TestReviewRequestInputs(t *testing.T) {
	path := document(t)
	post := invoke(1, "comment", `{"quote":"aaa","body":"review"}`)
	th := toolThread(t, conversation(t, path, "commenter", initialize, ready, post)[1])
	target := fmt.Sprintf(`"id":%q`, th.ID)
	lines := []string{initialize, ready}
	for _, fields := range []string{
		`"body":"what changed?"`, `"assignee":"bot"`, `"body":"   ","assignee":"bot"`,
		`"body":"what changed?","assignee":"@bot"`, `"body":"what changed?","assignee":"bot","author":"other"`,
		`"body":"what changed?","assignee":"bot","request":{"to":"other"}`,
	} {
		lines = append(lines, invoke(len(lines), "request", `{`+target+`,`+fields+`}`))
	}
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range conversation(t, path, "editor", lines...)[1:] {
		r.content(t, true)
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("invalid request changed the review: %v", err)
	}
}

func TestIdentityAndExplicitDeletion(t *testing.T) {
	path := document(t)
	t.Setenv("DOCT_AUTHOR", "other")
	const post = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"comment","_meta":{"progressToken":1,"author":"other"},"arguments":{"quote":"aa","start":3,"body":"@bot\ncheck"}}}`
	r := conversation(t, path, "commenter", initialize, ready, post, invoke(2, "inbox", `{}`))
	r[1].content(t, false)
	var inbox struct{ Threads []review.Thread }
	if err := json.Unmarshal(r[2].content(t, false), &inbox); err != nil || len(inbox.Threads) != 1 {
		t.Fatalf("wrong inbox: %+v, %v", inbox, err)
	}
	thread := inbox.Threads[0]
	if thread.Author != "bot" || thread.Anchor.Start != 3 || len(thread.Messages) != 1 || thread.Messages[0].Author != "bot" || thread.Messages[0].Body != "@bot\ncheck" {
		t.Fatalf("wrong selection or author: %+v", thread)
	}
	id := fmt.Sprintf(`"id":%q`, thread.ID)
	r = conversation(t, path, "commenter", initialize, ready,
		invoke(1, "suggest", `{`+id+`}`), invoke(2, "suggest", `{`+id+`,"replacement":null}`),
		invoke(3, "reply", `{`+id+`,"body":"checked"}`), invoke(4, "suggest", `{`+id+`,"replacement":""}`))
	r[1].content(t, true)
	r[2].content(t, true)
	r[3].content(t, false)
	r[4].content(t, false)
	file, err := review.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	thread = file.Threads[0]
	if len(thread.Messages) != 2 || thread.Messages[1].Author != "bot" || len(thread.Suggestions) != 1 || thread.Suggestions[0].Author != "bot" || thread.Suggestions[0].Replacement != "" {
		t.Fatalf("unexpected reply or proposal: %+v", thread)
	}
	accept := invoke(1, "accept", fmt.Sprintf(`{"id":%q}`, thread.Suggestions[0].ID))
	conversation(t, path, "commenter", initialize, ready, accept)[1].wantError(t, -32602)
	conversation(t, path, "editor", initialize, ready, accept)[1].content(t, false)
	if got, err := os.ReadFile(path); err != nil || string(got) != "éa\r\n" {
		t.Fatalf("unexpected Markdown after deletion: %q, %v", got, err)
	}
}

func TestRejectFileRedirectsBetweenCalls(t *testing.T) {
	path := document(t)
	other := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(other, []byte("private contents"), 0600); err != nil {
		t.Fatal(err)
	}
	var s server
	if err := s.bind(path); err != nil {
		t.Fatal(err)
	}
	s.tools, _ = toolsFor("reader")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if err := new(server).bind(path); err == nil {
		t.Fatal("accepted a document link at launch")
	}
	args := fields{"name": json.RawMessage(`"read"`)}
	result, rpcErr := s.call(t.Context(), args)
	if rpcErr != nil || result["isError"] != true || strings.Contains(fmt.Sprint(result), "private contents") {
		t.Fatalf("redirected read: %v, %v", result, rpcErr)
	}
}

func TestRelativeScopeKeepsSymlinkParentSemantics(t *testing.T) {
	dir := t.TempDir()
	actual := document(t)
	subdir := filepath.Join(filepath.Dir(actual), "subdir")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(subdir, link); err != nil {
		t.Fatal(err)
	}
	// Both files contain the quote, so a misdirected write would also succeed.
	other := filepath.Join(dir, "plan.md")
	const decoy = "private aaa"
	if err := os.WriteFile(other, []byte(decoy), 0600); err != nil {
		t.Fatal(err)
	}
	checkRead := func(path string) {
		t.Helper()
		r := conversation(t, path, "", initialize, ready, invoke(1, "read", `{}`))
		if !bytes.Contains(r[1].content(t, false), []byte(`"markdown":"éaaa\r\n"`)) {
			t.Errorf("%s read the wrong document: %s", path, r[1].Result)
		}
	}
	t.Chdir(dir)
	checkRead("link/../plan.md")

	t.Chdir(link) // Also sets PWD to the logical directory on Unix.
	const path = "../plan.md"
	checkRead(path)
	conversation(t, path, "commenter", initialize, ready,
		invoke(1, "comment", `{"quote":"aaa","body":"replace"}`))[1].content(t, false)
	if _, err := os.Stat(other + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected sidecar at logical parent: %v", err)
	}
	file, err := review.Load(actual)
	if err != nil || len(file.Threads) != 1 {
		t.Fatalf("missing comment at physical parent: %+v, %v", file, err)
	}
	r := conversation(t, path, "commenter", initialize, ready,
		invoke(1, "suggest", fmt.Sprintf(`{"id":%q,"replacement":"new"}`, file.Threads[0].ID)))
	var proposal struct{ Suggestion struct{ ID string } }
	if err := json.Unmarshal(r[1].content(t, false), &proposal); err != nil {
		t.Fatal(err)
	}
	conversation(t, path, "editor", initialize, ready,
		invoke(1, "accept", fmt.Sprintf(`{"id":%q}`, proposal.Suggestion.ID)))[1].content(t, false)
	for name, want := range map[string]string{actual: "énew\r\n", other: decoy} {
		if got, err := os.ReadFile(name); err != nil || string(got) != want {
			t.Errorf("after acceptance %s = %q, %v; want %q", name, got, err, want)
		}
	}
}
