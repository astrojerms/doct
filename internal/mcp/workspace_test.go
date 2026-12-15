//go:build darwin || linux

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

func twoReviews(t *testing.T) (string, session.Result, session.Result) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, body string) session.Result {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("same source"), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := session.LocalApply(path, session.Action{Op: "comment", Author: "jo", Quote: "same", Body: body})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := create("a.md", "@bot review this"), create("b.md", "@bot private work")
	if err := project.Init(root, []string{"a.md", "b.md"}); err != nil {
		t.Fatal(err)
	}
	return root, a, b
}

func workspaceInput(lines ...string) io.Reader {
	return strings.NewReader(strings.Join(lines, "\n") + "\n")
}

func workspaceConversation(t *testing.T, root, role, allow string, in io.Reader) []reply {
	t.Helper()
	var out bytes.Buffer
	if err := RunWorkspace(t.Context(), root, "bot", role, allow, in, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), root) {
		t.Fatal("disclosed the local workspace path")
	}
	return decodeReplies(t, &out)
}

func TestWorkspaceScopeCannotComeFromToolArguments(t *testing.T) {
	root, a, b := twoReviews(t)
	if err := RunWorkspace(t.Context(), root, strings.Repeat("x", catalog.MaxFieldBytes+1), "reader", a.DocumentID, workspaceInput(initialize), io.Discard); err == nil {
		t.Fatal("accepted oversized launch identity")
	}
	for _, allow := range []string{"", "*", "unknown", "a.md/..", a.DocumentID + ",", a.DocumentID + ",*", a.DocumentID + "," + a.DocumentID} {
		if err := RunWorkspace(t.Context(), root, "bot", "editor", allow, workspaceInput(initialize), io.Discard); err == nil {
			t.Errorf("accepted invalid or empty scope %q", allow)
		}
	}
	args := fmt.Sprintf(`"document_id":%q`, a.DocumentID)
	comment := `"quote":"same","body":"not authorized"`
	r := workspaceConversation(t, root, "", a.DocumentID, workspaceInput(initialize, ready,
		invoke(1, "comment", `{`+args+`,`+comment+`}`),
		invoke(2, "workspace_inbox", `{}`), invoke(3, "workspace_search", `{"query":"source"}`),
		invoke(4, "workspace_inbox", `{"as":"jo"}`),
		invoke(5, "workspace_search", fmt.Sprintf(`{"allow":[%q]}`, b.DocumentID)),
		invoke(6, "tree", `{"offset":0}`), invoke(7, "read", `{}`),
		invoke(8, "read", fmt.Sprintf(`{"document_id":%q}`, b.DocumentID))))
	r[1].wantError(t, -32602)
	for _, result := range r[2:4] {
		var page catalog.Result
		if err := json.Unmarshal(result.content(t, false), &page); err != nil || len(page.Matches) != 1 || page.Matches[0].DocumentID != a.DocumentID || page.HasMore {
			t.Fatalf("unexpected workspace results: %+v, %v", page, err)
		}
	}
	for _, denied := range r[4:] {
		denied.content(t, true)
	}
	lines := []string{initialize, ready}
	for _, extra := range []string{
		`"path":"b.md"`, `"author":"jo"`, `"role":"editor"`, `"access":{"role":"editor"}`,
		`"instance":"other"`, `"session":{}`, `"op":"accept"`, `"allow":[]`, `"expected_document_id":"other"`,
		`"document_id":null`, fmt.Sprintf(`"document_\u0069d":%q`, b.DocumentID),
	} {
		lines = append(lines, invoke(len(lines), "comment", `{`+args+`,`+comment+`,`+extra+`}`))
	}
	lines = append(lines, invoke(len(lines), "comment", fmt.Sprintf(`{"document_id":%q,%s}`, b.DocumentID, comment)))
	for _, denied := range workspaceConversation(t, root, "editor", a.DocumentID, workspaceInput(lines...))[1:] {
		denied.content(t, true)
	}
	for _, file := range []string{"a.md", "b.md"} {
		data, err := os.ReadFile(filepath.Join(root, file+".doct.json"))
		if err != nil || bytes.Contains(data, []byte("not authorized")) {
			t.Fatalf("unexpected review after denied calls: %s, %v", data, err)
		}
	}
}

func TestWorkspaceSearchOverflowDirectsToScopedPages(t *testing.T) {
	root, a, _ := twoReviews(t)
	text := "same source " + strings.Repeat("hit ", catalog.PageSize+1)
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	r := workspaceConversation(t, root, "reader", a.DocumentID, workspaceInput(initialize, ready,
		invoke(1, "search", fmt.Sprintf(`{"document_id":%q,"query":"hit"}`, a.DocumentID)),
		invoke(2, "workspace_search", `{"query":"HIT"}`),
		invoke(3, "workspace_search", fmt.Sprintf(`{"query":"hit","offset":%d}`, catalog.PageSize))))
	if !bytes.Contains(r[1].content(t, true), []byte("workspace_search")) {
		t.Fatal("missing paginated search guidance")
	}
	var first, last catalog.Result
	if err := json.Unmarshal(r[2].content(t, false), &first); err != nil || !first.HasMore || len(first.Matches) != catalog.PageSize {
		t.Fatalf("wrong first page: %d matches, has_more=%t, %v", len(first.Matches), first.HasMore, err)
	}
	if err := json.Unmarshal(r[3].content(t, false), &last); err != nil || last.HasMore || len(last.Matches) != 1 ||
		last.Matches[0].DocumentID != a.DocumentID || last.Matches[0].Start != strings.LastIndex(text, "hit") {
		t.Fatalf("wrong continuation: %+v, %v", last, err)
	}
}

// io.MultiReader runs the change after processing the preceding batch and
// before scanning the next one, in the very same stdio session.
type betweenCalls func()

func (change betweenCalls) Read([]byte) (int, error) {
	change()
	return 0, io.EOF
}

func TestWorkspaceDiscoveryRecoversAfterBusyRead(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	var reads atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch reads.Add(1) {
		case 2, 3:
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"error":"private diagnostic"}`)
		default:
			fmt.Fprint(w, `{"instance":"live","documents":[{"path":"a.md","document_id":"A","revision":"r"}],"matches":[]}`)
		}
	}))
	defer origin.Close()
	client, err := workspace.Open(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s := server{workspace: client}
	var out bytes.Buffer
	if err := s.serve(t.Context(), workspaceInput(initialize, ready, list, invoke(3, "tree", `{}`), invoke(4, "tree", `{}`)), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "private diagnostic") {
		t.Fatal("untrusted busy diagnostic disclosed")
	}
	r := decodeReplies(t, &out)
	if r[1].Error == nil || !strings.Contains(r[1].Error.Message, "interrupted") || !bytes.Contains(r[2].content(t, true), []byte("interrupted")) {
		t.Fatalf("temporary contention mistaken for lost access: %+v, %s", r[1].Error, r[2].Result)
	}
	if !bytes.Contains(r[3].content(t, false), []byte(`"document_id":"A"`)) {
		t.Fatal("authorized review missing after contention ended")
	}
}

func TestWorkspaceDiscoveryLosesReplacedBinding(t *testing.T) {
	root, a, b := twoReviews(t)
	aID := fmt.Sprintf(`{"document_id":%q}`, a.DocumentID)
	bID := fmt.Sprintf(`{"document_id":%q}`, b.DocumentID)
	replace := func() {
		other, err := os.ReadFile(filepath.Join(root, "b.md.doct.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "a.md.doct.json"), other, 0600); err != nil {
			t.Fatal(err)
		}
	}
	revoke := func() {
		if err := os.Remove(filepath.Join(root, project.Filename)); err != nil {
			t.Fatal(err)
		}
	}
	r := workspaceConversation(t, root, "editor", a.DocumentID+","+b.DocumentID, io.MultiReader(
		workspaceInput(initialize, ready, list, invoke(3, "read", aID)), betweenCalls(replace),
		workspaceInput(invoke(4, "threads", aID), list, invoke(5, "threads", bID)), betweenCalls(revoke),
		workspaceInput(list, invoke(6, "read", bID))))
	for _, check := range []struct {
		index int
		want  []string
	}{{1, []string{a.DocumentID, b.DocumentID}}, {4, []string{b.DocumentID}}} {
		var listing struct {
			Tools []struct {
				Name        string
				InputSchema struct {
					Required   []string
					Properties map[string]struct{ Enum []string }
				}
			}
		}
		if err := json.Unmarshal(r[check.index].Result, &listing); err != nil {
			t.Fatal(err)
		}
		var foundRead bool
		for _, tool := range listing.Tools {
			if tool.Name == "tree" || strings.HasPrefix(tool.Name, "workspace_") {
				continue
			}
			schema := tool.InputSchema
			if !slices.Contains(schema.Required, "document_id") || !slices.Equal(schema.Properties["document_id"].Enum, check.want) {
				t.Fatalf("unexpected %s discovery after binding change: %+v", tool.Name, schema)
			}
			foundRead = foundRead || tool.Name == "read"
		}
		if !foundRead {
			t.Fatal("lost read access to an eligible document")
		}
	}
	r[2].content(t, false)
	if bytes.Contains(r[3].content(t, true), []byte("private work")) || !bytes.Contains(r[5].content(t, false), []byte("private work")) {
		t.Fatal("replacement review not isolated to its original ID")
	}
	r[6].wantError(t, -32602)
	r[7].content(t, true)
}
