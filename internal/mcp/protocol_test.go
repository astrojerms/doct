package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const (
	initialize = `{"jsonrpc":"2.0","id":"hi","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{"roots":{"listChanged":true}},"clientInfo":{"name":"test","version":"1"}}}`
	ready      = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	list       = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

func document(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte("éaaa\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type reply struct {
	JSONRPC string
	ID      json.RawMessage
	Result  json.RawMessage
	Error   *rpcError
}

func conversation(t *testing.T, path, role string, lines ...string) []reply {
	t.Helper()
	var out bytes.Buffer
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	if err := Run(t.Context(), path, "bot", role, in, &out); err != nil {
		t.Fatal(err)
	}
	return decodeReplies(t, &out)
}

func decodeReplies(t *testing.T, out *bytes.Buffer) []reply {
	t.Helper()
	var replies []reply
	for out.Len() > 0 {
		line, err := out.ReadBytes('\n')
		var r reply
		if err != nil || json.Unmarshal(line, &r) != nil || r.JSONRPC != "2.0" || r.ID == nil || (r.Result == nil) == (r.Error == nil) {
			t.Fatalf("invalid JSON-RPC response %q", line)
		}
		replies = append(replies, r)
	}
	return replies
}

func (r reply) wantError(t *testing.T, code int) {
	t.Helper()
	if r.Error == nil || r.Error.Code != code || r.Error.Message == "" {
		t.Fatalf("id %s: want RPC error %d, got %+v, result %s", r.ID, code, r.Error, r.Result)
	}
}

func (r reply) content(t *testing.T, isError bool) []byte {
	t.Helper()
	var result struct {
		Content []struct{ Type, Text string }
		IsError bool
	}
	if json.Unmarshal(r.Result, &result) != nil || len(result.Content) != 1 || result.Content[0].Type != "text" || result.IsError != isError || !json.Valid([]byte(result.Content[0].Text)) {
		t.Fatalf("id %s: want JSON text (isError %t), got %s, error %+v", r.ID, isError, r.Result, r.Error)
	}
	return []byte(result.Content[0].Text)
}

func TestLegacyLifecycle(t *testing.T) {
	r := conversation(t, document(t), "reader",
		`{`, `[]`, `{"jsonrpc":"2.0","id":null,"method":"ping"}`, `{"jsonrpc":"2.0","id":1.25,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, ready, list, initialize, list, ready,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		`{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":"unknown","method":"watch"}`, initialize, list)
	if len(r) != 12 {
		t.Fatalf("got %d replies, want 12 (no notification replies)", len(r))
	}
	for i, code := range []int{-32700, -32600, -32600, -32600, -32602, -32602} {
		r[i].wantError(t, code)
	}
	var info struct {
		ProtocolVersion string
		Capabilities    map[string]json.RawMessage
		ServerInfo      struct{ Name, Version string }
	}
	if string(r[6].ID) != `"hi"` || json.Unmarshal(r[6].Result, &info) != nil || info.ProtocolVersion != "2025-06-18" || info.Capabilities["tools"] == nil || info.ServerInfo.Name != "doct" || info.ServerInfo.Version == "" {
		t.Fatalf("bad negotiation: %s", r[6].Result)
	}
	r[7].wantError(t, -32602)
	if string(r[8].ID) != "9007199254740993" || string(r[8].Result) != "{}" {
		t.Fatalf("bad ping reply: %s => %s", r[8].ID, r[8].Result)
	}
	r[9].wantError(t, -32601)
	r[10].wantError(t, -32602)
	if r[11].Error != nil {
		t.Fatal(r[11].Error)
	}
}

func TestModernRequestsAreSelfContained(t *testing.T) {
	const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	const discover = `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + meta + `}}`
	const read = `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read",` + meta + `}}`
	r := conversation(t, document(t), "reader", read, discover, list,
		strings.Replace(read, "2026-07-28", "2099-01-01", 1),
		strings.Replace(read, "clientCapabilities", "clientInfo", 1))
	if len(r) != 5 || !bytes.Contains(r[0].Result, []byte(`"resultType":"complete"`)) || !bytes.Contains(r[0].content(t, false), []byte(`"markdown":"éaaa\r\n"`)) {
		t.Fatalf("bad direct modern call: %+v", r)
	}
	var discovery struct {
		SupportedVersions []string
		Meta              map[string]json.RawMessage `json:"_meta"`
	}
	if json.Unmarshal(r[1].Result, &discovery) != nil || !slices.Contains(discovery.SupportedVersions, "2026-07-28") || discovery.Meta["io.modelcontextprotocol/serverInfo"] == nil {
		t.Fatalf("bad discovery: %s", r[1].Result)
	}
	r[2].wantError(t, -32602)
	r[3].wantError(t, -32022)
	r[4].wantError(t, -32602)
}

func invoke(id int, name, arguments string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, name, arguments)
}

func TestRoleCatalogAndDirectCalls(t *testing.T) {
	const reads = "read artifacts questions search outline section threads thread inbox changes link summary notifications"
	const comments = reads + " comment reply address suggest complete approve"
	const edits = comments + " request assign unassign resolve reopen accept reject edit delete unhighlight delete_thread trash undo"
	for role, allowed := range map[string]string{"": reads, "reader": reads, "commenter": comments, "editor": edits} {
		t.Run(role, func(t *testing.T) {
			lines := []string{initialize, ready, list}
			want := strings.Fields(allowed)
			for _, name := range strings.Fields(edits + " init reattach highlight watch author purge delete-thread") {
				if !slices.Contains(want, name) {
					lines = append(lines, invoke(len(lines), name, `{}`))
				}
			}
			r := conversation(t, document(t), role, lines...)
			var result struct {
				Tools []struct {
					Name        string
					InputSchema struct {
						Type                 string
						AdditionalProperties *bool
						Properties           map[string]json.RawMessage
						Required             []string
					}
				}
			}
			if len(r) != len(lines)-1 || json.Unmarshal(r[1].Result, &result) != nil || len(result.Tools) != len(want) {
				t.Fatalf("wrong catalog or missing reply for role %q", role)
			}
			for _, tool := range result.Tools {
				i := slices.Index(want, tool.Name)
				s := tool.InputSchema
				if i < 0 || s.Type != "object" || s.AdditionalProperties == nil || *s.AdditionalProperties || (s.Properties["author"] != nil) != (tool.Name == "search") || s.Properties["path"] != nil {
					t.Fatalf("unexpected tool: %+v", tool)
				}
				if tool.Name == "suggest" && (!slices.Contains(s.Required, "replacement") || s.Properties["revision"] == nil) {
					t.Fatalf("incomplete suggestion schema: %+v", s)
				}
				switch tool.Name {
				case "search":
					if len(s.Required) != 0 || len(s.Properties) != 4 || s.Properties["query"] == nil || s.Properties["status"] == nil || s.Properties["assignee"] == nil {
						t.Fatalf("unexpected search filters: %+v", s)
					}
				case "request", "complete", "approve":
					if !slices.Contains(s.Required, "body") || !slices.Contains(s.Required, "id") || s.Properties["guard"] == nil ||
						slices.Contains(s.Required, "assignee") != (tool.Name == "request") || slices.Contains(s.Required, "revision") != (tool.Name != "request") {
						t.Fatalf("incomplete review schema: %+v", s)
					}
				case "address":
					if !slices.Equal(s.Required, []string{"id", "message", "body", "revision", "guard"}) ||
						s.Properties["suggestion"] == nil || s.Properties["start"] == nil || s.Properties["end"] == nil {
						t.Fatalf("incomplete address schema: %+v", s)
					}
				case "edit", "delete", "unhighlight", "delete_thread", "undo":
					if s.Properties["revision"] == nil || !slices.Contains(s.Required, "guard") || !slices.Contains(s.Required, "id") ||
						slices.Contains(s.Required, "undo") != (tool.Name == "undo") || slices.Contains(s.Required, "body") != (tool.Name == "edit") {
						t.Fatalf("incomplete discussion schema: %+v", s)
					}
				}
				want = slices.Delete(want, i, i+1)
			}
			for _, denied := range r[2:] {
				denied.wantError(t, -32602)
			}
		})
	}
}

func TestPinAuthenticatedAgent(t *testing.T) {
	s := server{access: review.Access{Name: "bot", Role: "proposer", Agent: true}}
	agent := &session.Actor{Name: "bot", Role: "commenter", Agent: true}
	current := session.View{Actor: agent, Instance: "first", DocumentID: "review"}
	if err := s.bindAgent(&current); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []session.View{
		{Actor: agent, Instance: "second", DocumentID: "review"},
		{Actor: agent, Instance: "first", DocumentID: "replacement"},
		{Actor: &session.Actor{Name: "bot", Role: "commenter"}, Instance: "first", DocumentID: "review"},
		{Actor: &session.Actor{Name: "Bot", Role: "proposer", Agent: true}, Instance: "first", DocumentID: "review"},
	} {
		if err := s.bindAgent(&replacement); err == nil {
			t.Fatalf("accepted a different principal or target: %+v", replacement)
		}
	}
}

func TestAgentToolsIntersectLaunchAndCurrentRole(t *testing.T) {
	const reads = "read artifacts questions search outline section threads thread inbox changes link summary notifications"
	const comments = reads + " comment reply address complete approve"
	const proposals = comments + " suggest"
	for launch, expected := range map[string]map[string]string{
		"reader":    {"reader": reads, "commenter": reads, "proposer": reads},
		"commenter": {"reader": reads, "commenter": comments, "proposer": comments},
		"proposer":  {"reader": reads, "commenter": comments, "proposer": proposals},
	} {
		s := server{access: review.Access{Name: "bot", Role: launch, Agent: true}}
		for _, grant := range []string{"proposer", "commenter", "reader"} {
			v := session.View{
				Actor:    &session.Actor{Name: "bot", Role: grant, Agent: true},
				Instance: "instance", DocumentID: "review",
			}
			if err := s.bindAgent(&v); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, tool := range s.tools {
				got = append(got, tool.Name)
			}
			want := strings.Fields(expected[grant])
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Fatalf("launch %s with current %s grant: got %v, want %v", launch, grant, got, want)
			}
		}
	}
}

func TestLauncherRestrictions(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	path := document(t)
	for _, tc := range []struct{ path, as, role string }{
		{path, "", "reader"}, {path, "bad label", "reader"}, {path, "bot", "admin"},
		{path, "bot", "proposer"}, {"http://", "bot", "commenter"}, {"https://example.invalid", "bot", "editor"},
		{"https://example.invalid", "bot", "reader"}, {"file://" + path, "bot", "reader"}, {filepath.Dir(path), "bot", "editor"},
	} {
		if err := Run(t.Context(), tc.path, tc.as, tc.role, strings.NewReader(""), io.Discard); err == nil {
			t.Errorf("accepted invalid launcher settings %+v", tc)
		}
	}
}
