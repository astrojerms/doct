//go:build darwin || linux

package server

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
)

func workspacePrivateFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func workspaceTestPath(t *testing.T, path string) string {
	t.Helper()
	// The platform's temporary directory may itself use an ancestor link.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestWorkspaceProtectedLaunch(t *testing.T) {
	root := workspaceTestPath(t, t.TempDir())
	access := filepath.Join(workspaceTestPath(t, t.TempDir()), "access.json")
	cert, key := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	cert, key = workspaceTestPath(t, cert), workspaceTestPath(t, key)
	config := Config{Addr: "127.0.0.1:0", Access: access, Cert: cert, Key: key}
	person, bot := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	policy := fmt.Sprintf(`{"users":[{"name":"Jo","role":"editor","token":%q,"documents":["A"]}],"agents":[{"name":"sam","token":%q,"grants":[{"document_id":"B","role":"reader"}]}]}`, person, bot)
	manifest := `{"version":1,"documents":[{"path":"missing.md","document_id":"A"},{"path":"other.md","document_id":"B"}]}`
	launch := func(c Config, policy, manifest string, valid bool) {
		t.Helper()
		workspacePrivateFile(t, access, policy)
		workspacePrivateFile(t, filepath.Join(root, project.Filename), manifest)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var origin string
		err := ServeWorkspace(ctx, root, c, func(url string) { origin = url; cancel() })
		if valid {
			if err != nil || !strings.HasPrefix(origin, "https://127.0.0.1:") {
				t.Fatalf("missing reviews prevented protected launch: %v", err)
			}
		} else if err == nil || origin != "" {
			t.Fatal("unsafe workspace advertised a listener")
		}
		for _, secret := range []string{person, bot, access, key} {
			if strings.Contains(origin, secret) || err != nil && strings.Contains(err.Error(), secret) {
				t.Fatal("startup disclosed private data")
			}
		}
	}
	launch(config, policy, manifest, true)
	if _, err := readAccessFor(access, nil); err == nil {
		t.Fatal("single-file access silently ignored workspace restrictions")
	}
	for _, documents := range []string{
		``, `,"documents":[]`, `,"documents":null`, `,"documents":"A"`,
		`,"documents":["A","A"]`, `,"documents":["*"]`, `,"documents":["../A"]`,
		`,"documents":["A"],"documents":["B"]`, `,"documents":["hidden-` + bot + `"]`,
	} {
		launch(config, strings.Replace(policy, `,"documents":["A"]`, documents, 1), manifest, false)
	}
	for _, name := range []string{"Jo", "sam"} {
		launch(config, strings.Replace(policy, `"`+name+`"`, `"`+strings.Repeat("x", 4097)+`"`, 1), manifest, false)
	}
	launch(config, strings.Replace(policy, `"B"`, `"`+strings.Repeat("x", 129)+`"`, 1), manifest, false)
	launch(config, policy, strings.Replace(manifest, "other.md", "private-"+person+"/other.md", 1), false)
	launch(config, policy, strings.Replace(manifest, `"B"`, `"id-`+bot+`"`, 1), false)
	partial := config
	partial.Key = ""
	launch(partial, policy, manifest, false)
	linked := config
	for _, file := range []*string{&linked.Access, &linked.Cert, &linked.Key} {
		original := *file
		*file += ".link"
		if err := os.Symlink(original, *file); err != nil {
			t.Fatal(err)
		}
		launch(linked, policy, manifest, false)
		*file = original
	}
}

func TestWorkspaceCredentialIsolation(t *testing.T) {
	root := workspaceTestPath(t, t.TempDir())
	token := rand.Text() + rand.Text()
	access := filepath.Join(root, "access.md")
	workspacePrivateFile(t, access, fmt.Sprintf(`{"users":[{"name":"Jo","role":"reader","token":%q,"documents":["A","B","C","D"]}]}`, token))
	cert, key := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	move := func(path, name string) string {
		t.Helper()
		target := filepath.Join(root, name)
		if err := os.Rename(path, target); err != nil {
			t.Fatal(err)
		}
		return target
	}
	cert, key = move(cert, "cert.md"), move(key, "key.md")
	workspacePrivateFile(t, filepath.Join(root, "visible.md"), "public text")
	docs := []project.Document{
		{DocumentID: "A", Path: "access.md"}, {DocumentID: "B", Path: "cert.md"},
		{DocumentID: "C", Path: "key.md"}, {DocumentID: "D", Path: "visible.md"},
	}
	for _, doc := range docs {
		workspacePrivateFile(t, filepath.Join(root, doc.Path+".doct.json"), fmt.Sprintf(`{"version":1,"document_id":%q,"threads":[]}`, doc.DocumentID))
	}
	data, err := json.Marshal(docs)
	if err != nil {
		t.Fatal(err)
	}
	workspacePrivateFile(t, filepath.Join(root, project.Filename), `{"version":1,"documents":`+string(data)+`}`)
	workspace, err := project.Open(root, access, cert, key)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	a, err := readAccessFor(access, workspace)
	if err != nil {
		t.Fatal(err)
	}
	s := newHandler("", "127.0.0.1:7331")
	s.project = workspace
	if err := s.protect(a, ""); err != nil {
		t.Fatal(err)
	}
	get := func(route string, status int) string {
		t.Helper()
		r := bearer(httptest.NewRequest("GET", s.origin+route, nil), token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("unexpected response status: %d", w.Code)
		}
		for _, secret := range []string{token, root, "access.md", "cert.md", "key.md", "PRIVATE KEY", "CERTIFICATE"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("credential or private location leaked through a review")
			}
		}
		return w.Body.String()
	}
	if !strings.Contains(get("/api/workspace", http.StatusOK), "visible.md") {
		t.Fatal("private aliases hid an unrelated authorized review")
	}
	for _, id := range []string{"A", "B", "C"} {
		get("/d/"+id+"/api/document", http.StatusNotFound)
	}
	var view session.View
	if err := json.Unmarshal([]byte(get("/d/D/api/document", http.StatusOK)), &view); err != nil || view.Markdown != "public text" {
		t.Fatal("could not read the non-credential binding")
	}
	// A key moved under an approved label must not become a regular save.
	if err := os.Rename(key, filepath.Join(root, "visible.md")); err != nil {
		t.Fatal(err)
	}
	get("/d/D/api/document", http.StatusUnauthorized)
	get("/api/workspace", http.StatusUnauthorized)
}

func TestWorkspaceGrantRemainsBoundDuringConcurrentRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := serveReviews(t, true)
		var b session.View
		s.call(t, "/d/B/api/document", s.agent, "", 200, &b)
		// Stop the proposer request after authentication but before its JSON
		// arrives. Another request with the same token has a reader grant.
		r := bearer(browserPost(s.site, "/d/B/api/threads", "", nil), s.agent)
		body, writer := io.Pipe()
		r.Body = body
		w := httptest.NewRecorder()
		go func() {
			defer body.Close()
			s.ServeHTTP(w, r)
		}()
		synctest.Wait()
		var a session.View
		s.call(t, "/d/A/api/document", s.agent, "", 200, &a)
		if a.Actor == nil || a.Actor.Role != "reader" {
			t.Fatal("concurrent read inherited proposer authority")
		}
		_, err := fmt.Fprintf(writer, `{"op":"reply","document_id":"B","id":%q,"instance":%q,"revision":%q,"body":"still on B"}`, b.Threads[0].ID, b.Instance, b.Revision)
		writer.Close()
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		var receipt session.Result
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &receipt) != nil ||
			receipt.DocumentID != "B" || receipt.Thread == nil || len(receipt.Thread.Messages) != 2 ||
			receipt.Thread.Messages[1].Body != "still on B" || !receipt.Thread.Messages[1].Agent {
			t.Fatal("another selection changed the in-flight request's grant or destination")
		}
	})
}
