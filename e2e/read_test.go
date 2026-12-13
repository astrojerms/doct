package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "doct.exe")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/doct")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building doct: %v\n%s", err, out)
	}

	const path = "./draft notes.md"
	const markdown = "# Café\r\n\r\n你好, **world**"

	run := func(t *testing.T, input string, args ...string) (string, string, error) {
		t.Helper()
		dir := t.TempDir()
		file := filepath.Join(dir, path)
		if err := os.WriteFile(file, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		// Make even a same-content rewrite observable.
		stamp := time.Unix(1_000_000_000, 0)
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}

		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader("not the document")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()

		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(entries) != 1 || entries[0].Name() != filepath.Base(file) {
			t.Fatalf("unexpected directory contents: %v", entries)
		}
		info, statErr := entries[0].Info()
		if statErr != nil {
			t.Fatal(statErr)
		}
		contents, readErr := os.ReadFile(file)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(contents) != input || !info.ModTime().Equal(stamp) {
			t.Error("read modified the source file")
		}
		return stdout.String(), stderr.String(), err
	}

	t.Run("original bytes", func(t *testing.T) {
		out, stderr, err := run(t, markdown, "read", path)
		if err != nil || stderr != "" || out != markdown {
			t.Fatalf("read: %v, stderr %q, stdout %q; want %q", err, stderr, out, markdown)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		out, stderr, err := run(t, markdown, "read", "--json", path)
		if err != nil || stderr != "" {
			t.Fatalf("read --json: %v, stderr %q", err, stderr)
		}
		var got map[string]string
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("invalid JSON: %v; stdout %q", err, out)
		}
		want := map[string]string{
			"path":     path,
			"revision": fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(markdown))),
			"markdown": markdown,
		}
		if !maps.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	for _, tc := range []struct {
		name  string
		input string
		args  []string
	}{
		{"missing file", markdown, []string{"read", "missing.md"}},
		{"directory", markdown, []string{"read", "."}},
		{"invalid UTF-8", "# title\n\xff", []string{"read", "--json", path}},
		{"no implicit stdin", markdown, []string{"read"}},
		{"extra path", markdown, []string{"read", path, path}},
		{"unknown flag", markdown, []string{"read", "--unknown", path}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, stderr, err := run(t, tc.input, tc.args...)
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() <= 0 || out != "" || strings.TrimSpace(stderr) == "" {
				t.Fatalf("want nonzero exit and stderr only; got %v, stdout %q, stderr %q", err, out, stderr)
			}
		})
	}
}
