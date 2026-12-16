package e2e

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var binary, binaryVersion string

// os.UserConfigDir uses a different variable on each supported platform.
var configEnv = [...]string{"HOME", "XDG_CONFIG_HOME", "AppData"}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doct-e2e-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	binary = filepath.Join(dir, "doct.exe")
	if out, err := exec.Command("go", "build", "-o", binary, "../cmd/doct").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("building doct: %v\n%s", err, out))
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		panic(fmt.Sprintf("reading doct build info: %v", err))
	}
	binaryVersion = info.Main.Version
	if binaryVersion == "" || binaryVersion == "(devel)" {
		binaryVersion = "devel"
	}
	// Build with the usual Go caches, then isolate all child processes from
	// the developer's preferences and live-session credentials.
	for _, key := range configEnv {
		if err := os.Setenv(key, dir); err != nil {
			panic(err)
		}
	}
	for _, key := range []string{"DOCT_AUTHOR", "DOCT_ORIGIN", "DOCT_TOKEN"} {
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
	m.Run()
}

func TestVersion(t *testing.T) {
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("version contacted a session")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	t.Setenv("DOCT_ORIGIN", trap.URL)
	t.Setenv("DOCT_TOKEN", "")

	d := draft{dir: t.TempDir()}
	want := "doct " + binaryVersion + "\n"
	for _, arg := range []string{"version", "--version"} {
		if got := d.ok(t, arg); got != want {
			t.Fatalf("doct %s: stdout %q, want %q", arg, got, want)
		}
	}
	if entries, err := os.ReadDir(d.dir); err != nil || len(entries) != 0 {
		t.Fatalf("expected an empty directory after version: %v, %v", entries, err)
	}

	d.edit(t, "# Draft\n")
	d.reject(t, "version", path)
	d.reject(t, "--version", "--json")
	d.reject(t, "version", "--version")
	d.reject(t, "--version", "init", path)
	d.reject(t, "version", trap.URL)
	d.check(t, false)
}

const path = "./draft notes.md"

// Make even a same-content rewrite observable.
var stamp = time.Unix(1_000_000_000, 0)

type draft struct {
	dir, source string
}

func localProjectDir(t *testing.T) string {
	t.Helper()
	// The platform temp directory itself can be reached through /var on
	// macOS. Select a real root unless the test deliberately supplies a link.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func newDraft(t *testing.T, source string) draft {
	t.Helper()
	d := draft{dir: localProjectDir(t)}
	d.edit(t, source)
	return d
}

func (d *draft) edit(t *testing.T, source string) {
	t.Helper()
	file := filepath.Join(d.dir, path)
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	d.source = source
}

func (d draft) check(t *testing.T, wantReview bool) {
	t.Helper()
	file := filepath.Join(d.dir, path)
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != d.source || !info.ModTime().Equal(stamp) {
		t.Error("doct modified the source file")
	}
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	if wantReview {
		if len(entries) != 2 || entries[1].Name() != filepath.Base(file)+".doct.json" {
			t.Fatalf("expected only Markdown and its review, got %v", entries)
		}
	} else if len(entries) != 1 || entries[0].Name() != filepath.Base(file) {
		t.Fatalf("expected only Markdown, got %v", entries)
	}
}

func (d draft) run(t *testing.T, args ...string) (string, string, error) {
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = d.dir
	cmd.Env = append(cmd.Environ(), "DOCT_AUTHOR=Alex")
	cmd.Stdin = strings.NewReader("not the document")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (d draft) ok(t *testing.T, args ...string) string {
	t.Helper()
	out, stderr, err := d.run(t, args...)
	if err != nil || stderr != "" {
		t.Fatalf("doct %q: %v, stderr %q", args, err, stderr)
	}
	return out
}

func (d draft) reject(t *testing.T, args ...string) string {
	t.Helper()
	out, stderr, err := d.run(t, args...)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() <= 0 || out != "" || strings.TrimSpace(stderr) == "" {
		t.Fatalf("doct %q: want nonzero exit and stderr only; got %v, stdout %q, stderr %q", args, err, out, stderr)
	}
	return stderr
}
