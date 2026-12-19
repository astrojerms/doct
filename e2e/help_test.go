package e2e

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestFocusedHelpIsOffline(t *testing.T) {
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("help contacted the session: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	t.Setenv("DOCT_ORIGIN", trap.URL)
	file := settingsFile(t)
	if err := os.WriteFile(file, []byte("malformed settings\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir() // No source, archive, or workspace to open.
	stdin, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	defer writer.Close() // No input or EOF until every help process exits.
	for _, topic := range []string{"comment", "serve", "present", "mcp", "workspace"} {
		t.Run(topic, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "help", topic)
			cmd.Dir, cmd.Stdin = dir, stdin
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil || stderr.Len() != 0 || !bytes.Contains(out, []byte("  doct "+topic+" ")) {
				t.Fatalf("help %s: %v, stdout %q, stderr %q", topic, err, out, &stderr)
			}
		})
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("help left files in the working directory: %v, %v", entries, err)
	}
}

func TestFocusedHelpDiagnosticsAndLegacyForms(t *testing.T) {
	d := draft{dir: t.TempDir()}
	if got := d.reject(t, "help", "comnent"); !strings.Contains(got, `unknown help topic "comnent"`) || !strings.Contains(got, "doct --help") {
		t.Fatalf("unexpected help diagnostic: %s", got)
	}
	for _, args := range [][]string{{"help"}, {"help", "comment", "extra"}} {
		if got := d.reject(t, args...); !strings.Contains(got, "usage: doct help COMMAND") {
			t.Fatalf("unexpected help usage diagnostic: %s", got)
		}
	}
	if got := d.reject(t, "comment", "--help"); got != "doct: doct comment requires a path\n" {
		t.Fatalf("legacy leaf rejection changed: %q", got)
	}
	if got := d.ok(t, "edit", "--help"); !strings.HasPrefix(got, "Edit and compare local Markdown") || !strings.Contains(got, "  doct checkpoint PATH") {
		t.Fatalf("legacy revision suite help changed: %q", got)
	}
}
