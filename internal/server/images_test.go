//go:build darwin || linux

package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

const wireframe = `<svg xmlns="http://www.w3.org/2000/svg" width="90" height="40"><rect x="1" y="1" width="88" height="38" fill="#eeddcc"/></svg>`

func TestProtectedImageSnapshot(t *testing.T) {
	t.Run("Markdown", func(t *testing.T) {
		testProtectedImageSnapshot(t, "plan.md",
			"![Panel](wire.svg)\n\n```mermaid\nflowchart LR\nA --> B\n```\n",
			"\n![Nearby](neighbor.svg)", true)
	})
	t.Run("HTML", func(t *testing.T) {
		testProtectedImageSnapshot(t, "plan.HTM",
			`<figure><img src="wire.svg" alt="Panel"><figcaption>Layout</figcaption></figure>`,
			`<img src="neighbor.svg" alt="Nearby">`, false)
	})
}

func testProtectedImageSnapshot(t *testing.T, name, body, neighbor string, markdown bool) {
	t.Helper()
	root := workspaceTestPath(t, t.TempDir())
	path := filepath.Join(root, name)
	image := filepath.Join(root, "wire.svg")
	workspacePrivateFile(t, image, wireframe)
	workspacePrivateFile(t, filepath.Join(root, "unused.svg"), strings.Replace(wireframe, "eeddcc", "ccffee", 1))
	workspacePrivateFile(t, path, body)
	access, users := accessFile(t)
	cert, certKey := keyPair(t, time.Now().Add(time.Hour), x509.ExtKeyUsageServerAuth)
	config := Config{Addr: "127.0.0.1:0", Access: workspaceTestPath(t, access), Cert: workspaceTestPath(t, cert), Key: workspaceTestPath(t, certKey), Assets: []string{"wire.svg", "unused.svg"}}
	pem, err := os.ReadFile(cert)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("invalid loopback certificate")
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}, Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() { done <- Serve(ctx, path, config, func(origin string) { ready <- origin }) }()
	var origin string
	select {
	case err := <-done:
		t.Fatalf("startup: %v", err)
	case origin = <-ready:
	}
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	get := func(route, token, view string, status int, articles ...string) (string, http.Header) {
		t.Helper()
		r, err := http.NewRequest("GET", origin+route, nil)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			bearer(r, token)
		}
		if view != "" {
			r.Header.Set("Doct-View", view)
		}
		for _, article := range articles {
			r.Header.Add("Doct-Article", article)
		}
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status %d, want %d with no-store, read error: %v", route, res.StatusCode, status, err)
		}
		if status != 200 && (strings.Contains(string(data), "data:image") || strings.Contains(string(data), "<svg") || strings.Contains(string(data), "wire.svg")) {
			t.Fatal("error response revealed image data")
		}
		if (status != 200 || view == "source") && res.Header.Get("Doct-Article") != "" {
			t.Fatal("error or source response disclosed an article key")
		}
		return string(data), res.Header
	}
	shell, headers := get("/", "", "", 200)
	policy := headers.Get("Content-Security-Policy")
	if strings.Contains(shell, "wire.svg") || !strings.Contains(policy, "default-src 'none'") || !strings.Contains(policy+";", "; img-src data:;") || strings.Count(policy, "data:") != 1 {
		t.Fatalf("unexpected public shell or policy: %q", policy)
	}
	get("/wire.svg", users.reader, "", 404)
	get("/api/document", "", "", 401)
	read := func(view string, articles ...string) (session.View, string) {
		t.Helper()
		data, headers := get("/api/document", users.reader, view, 200, articles...)
		if strings.Contains(data, "unused.svg") || view == "source" && strings.Contains(data, "data:image/") {
			t.Fatal("snapshot exposed unused grants or included source-only image data")
		}
		dec := json.NewDecoder(strings.NewReader(data))
		if view == "source" {
			dec.DisallowUnknownFields()
		}
		var v session.View
		if err := dec.Decode(&v); err != nil || v.Actor == nil || v.Actor.Role != "reader" {
			t.Fatalf("invalid authenticated snapshot: %v", err)
		}
		return v, headers.Get("Doct-Article")
	}
	first, key := read("")
	if first.Markdown != body || strings.Count(first.HTML, "data:image/svg+xml;base64,") != 1 || markdown != strings.Contains(first.HTML, "<svg") {
		t.Fatal("missing protected illustration or unexpected diagram")
	}
	same, echoed := read("", key)
	if key == "" || echoed != key || same.HTML != "" || same.Markdown != body || same.Revision != first.Revision || same.Instance != first.Instance {
		t.Fatalf("unchanged refresh: key issued=%t, HTML bytes %d -> %d", key != "", len(first.HTML), len(same.HTML))
	}
	for _, values := range [][]string{nil, {key, key}, {key + ", " + key}} {
		if full, got := read("", values...); full.HTML != first.HTML || got != key {
			t.Fatal("missing or ambiguous article key suppressed the image")
		}
	}
	get("/api/document", "", "", 401, key)
	other, headers := get("/api/document", users.editor, "", 200, key)
	if headers.Get("Doct-Article") == key || !strings.Contains(other, "data:image/svg+xml;base64,") {
		t.Fatal("a different credential reused the reader's article")
	}
	plain, _ := read("source", key)
	if plain.Markdown != body || plain.Revision != first.Revision || plain.Instance != first.Instance || plain.HTML != "" {
		t.Fatal("source view mixed rendered assets with the original snapshot")
	}
	if markdown && (len(first.Artifacts) != 2 || first.Artifacts[0].Image.SHA256 == "" || len(first.Artifacts[1].Elements) == 0) ||
		!markdown && len(first.Artifacts) != 0 ||
		!reflect.DeepEqual(plain.Artifacts, first.Artifacts) || !reflect.DeepEqual(same.Artifacts, first.Artifacts) {
		t.Fatal("source or reused article did not preserve available targets")
	}
	workspacePrivateFile(t, image, "not an image anymore")
	workspacePrivateFile(t, filepath.Join(root, "neighbor.svg"), wireframe)
	workspacePrivateFile(t, path, body+neighbor)
	updated, next := read("", key)
	if next == "" || next == key || updated.Revision == first.Revision || strings.Count(updated.HTML, "data:image/") != 1 || !strings.Contains(updated.HTML, "Nearby") {
		t.Fatal("refresh reopened the image or disclosed an ungranted neighbor")
	}
	workspacePrivateFile(t, path, neighbor)
	if removed, _ := read("", next); strings.Contains(removed.HTML, "data:image/") {
		t.Fatal("unreferenced grant survived source update")
	}
	workspacePrivateFile(t, path, body)
	workspacePrivateFile(t, access, "{}")
	get("/api/document", users.reader, "", 401, key)
}

func TestImageGrantAdmission(t *testing.T) {
	ws := serveReviews(t, false)
	workspacePrivateFile(t, filepath.Join(ws.root, "a/wire.svg"), wireframe)
	workspacePrivateFile(t, filepath.Join(ws.root, "a/notes.md"), "![Panel](wire.svg)\n\n```mermaid\ngraph LR\nA --> B\n```")
	var v session.View
	ws.call(t, "/d/A/api/document", "", "", 200, &v)
	if !strings.Contains(v.HTML, "<svg") || strings.Contains(v.HTML, "data:image/") || !strings.Contains(v.HTML, "Panel") {
		t.Fatal("workspace must render diagrams without access to adjacent files")
	}
	for _, path := range []string{"/a/wire.svg", "/d/A/wire.svg"} {
		ws.call(t, path, "", "", http.StatusNotFound, nil)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := func(string) { cancel(); t.Error("advertised a listener with invalid grants") }
	config := Config{Addr: "127.0.0.1:0", Assets: []string{"a/wire.svg"}}
	if err := ServeWorkspace(ctx, ws.root, config, ready); err == nil || !strings.Contains(err.Error(), "asset") {
		t.Fatal("workspace accepted image grants")
	}
	config.Assets = []string{"wire.svg", "private-missing.svg"}
	if err := Serve(ctx, filepath.Join(ws.root, "a/notes.md"), config, ready); err == nil || strings.Contains(err.Error(), "private-missing") || !strings.Contains(err.Error(), "asset") {
		t.Fatal("invalid grant did not fail privately")
	}
}
