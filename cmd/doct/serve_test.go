package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
)

func TestServeRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{
		{"serve"}, {"serve", ""}, {"serve", "-"}, {"serve", "\xff"},
		{"serve", "http://localhost:7331"}, {"serve", "a.md", "b.md"},
		{"serve", "a.md", "--addr"}, {"serve", "a.md", "--addr="},
		{"serve", "a.md", "--addr", ""}, {"serve", "a.md", "--json"},
		{"serve", "a.md", "--addr", "127.0.0.1:0", "--addr", "127.0.0.1:0"},
		{"serve", "a.md", "--access", "--cert", "cert.pem"},
		{"serve", "a.md", "--access=users", "--access", "others"},
		{"serve", "a.md", "--access=users", "--cert=cert", "--key="},
		{"serve", "a.md", "--cert", "\xff"}, {"serve", "a.md", "--token", "secret"},
		{"serve", "a.md", "--asset"}, {"serve", "a.md", "--asset="},
		{"serve", "a.md", "--asset", "--addr=127.0.0.1:0"}, {"serve", "a.md", "--asset", "-"},
		{"serve", "a.md", "--asset=\xff"}, {"serve", "--asset", "img.png", "a.md"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || !strings.Contains(err.Error(), "usage: doct serve") || out.Len() != 0 {
			t.Errorf("args %q: want usage error and no output, got %v, %q", args, err, out.Bytes())
		}
	}
}

func TestWorkspaceRejectsAssetsBeforeOpeningProject(t *testing.T) {
	for _, flags := range [][]string{{"--asset", "private.png"}, {"--asset=private.png"}} {
		var out bytes.Buffer
		err := run(append([]string{"workspace", t.TempDir(), "serve"}, flags...), &out)
		if err == nil || !strings.Contains(err.Error(), "usage: doct workspace") || strings.Contains(err.Error(), "private.png") || out.Len() != 0 {
			t.Fatalf("expected a workspace usage error without disclosure, got %v, %q", err, out.String())
		}
	}
}

func TestServeStopsIfURLCannotBePrinted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := run([]string{"serve", path, "--addr=127.0.0.1:0"}, w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("want closed pipe error, got %v", err)
	}
}

func TestSessionCommands(t *testing.T) {
	const source = "# Café\r\n\r\nAsk twice: why why?"
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, path, server.Config{Addr: "127.0.0.1:0"}, func(base string) { ready <- base })
	}()
	var target string
	select {
	case err := <-done:
		t.Fatalf("server stopped before startup: %v", err)
	case base := <-ready:
		target = base + "/"
	}
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()

	var out bytes.Buffer
	invoke := func(args ...string) {
		t.Helper()
		out.Reset()
		if err := run(args, &out); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
	invoke("read", target)
	if out.String() != source {
		t.Fatalf("plain output: %q", out.Bytes())
	}
	invoke("read", "--json", target)
	var snapshot map[string]string
	if err := json.Unmarshal(out.Bytes(), &snapshot); err != nil || len(snapshot) != 3 ||
		snapshot["path"] != target || snapshot["markdown"] != source || snapshot["revision"] == "" {
		t.Fatalf("unexpected read result: %v, %s", err, out.Bytes())
	}

	t.Setenv("DOCT_AUTHOR", "Ada")
	start := strings.LastIndex(source, "why")
	invoke("comment", target, "--quote", "why", "--start", strconv.Itoa(start), "--body", "Explain?", "--json")
	var added agentops.ReviewResult
	if err := json.Unmarshal(out.Bytes(), &added); err != nil || added.Path != target || added.Revision != snapshot["revision"] ||
		added.Thread == nil || added.Thread.Author != "Ada" || added.Thread.Location.Start == nil || *added.Thread.Location.Start != start {
		t.Fatalf("unexpected comment: %v, %s", err, out.Bytes())
	}
	invoke("reattach-candidates", target, added.Thread.ID, "--json")
	var candidates placementPage
	if err := json.Unmarshal(out.Bytes(), &candidates); err != nil || candidates.Path != target ||
		candidates.DocumentID != added.DocumentID || candidates.Revision != snapshot["revision"] ||
		candidates.Instance == "" || len(candidates.Candidates) != 2 || candidates.Candidates[1].Start != start {
		t.Fatalf("unexpected live candidates: %v, %s", err, out.Bytes())
	}
	invoke("reply", path, added.Thread.ID, "--body", "Because.")
	invoke("thread", target, added.Thread.ID, "--json")
	var detail agentops.ReviewResult
	if err := json.Unmarshal(out.Bytes(), &detail); err != nil || detail.Thread == nil || len(detail.Thread.Messages) != 2 ||
		detail.Thread.Messages[1].Body != "Because." || detail.DocumentID != added.DocumentID {
		t.Fatalf("unexpected discussion: %v, %s", err, out.Bytes())
	}
	out.Reset()
	err := run([]string{"resolve", target, added.Thread.ID, "--revision", "stale"}, &out)
	if !errors.Is(err, session.ErrStale) || out.Len() != 0 {
		t.Fatalf("expected stale error and empty stdout, got %v, %q", err, out.Bytes())
	}
	invoke("threads", target, "--resolved", "--json")
	var filtered agentops.ReviewResult
	if err := json.Unmarshal(out.Bytes(), &filtered); err != nil || filtered.Path != target || filtered.Threads == nil || len(filtered.Threads) != 0 {
		t.Fatalf("unexpected resolved threads: %v, %s", err, out.Bytes())
	}
}
