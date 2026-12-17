//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/buildinfo"
)

func TestDoctorArguments(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	t.Setenv("HOME", "")
	for _, args := range [][]string{{"--help"}, {"doctor", "--help"}, {"doctor", "-h"}} {
		usage := invoke(t, args...)
		for _, text := range []string{"doct doctor", "--host codex", "--host claude", "--skills-dir DIR", "--json", "activated"} {
			if !strings.Contains(usage, text) {
				t.Errorf("%q: missing %q in help", args, text)
			}
		}
	}
	t.Setenv("HOME", home)
	for _, args := range [][]string{
		{"doctor", "install"}, {"doctor", "--help", "--json"}, {"doctor", "--json=true"},
		{"doctor", "--json", "--json"}, {"doctor", "--skills-dir", "--json"},
		{"doctor", "--skills-dir=\xff"}, {"doctor", "--skills-dir=.", "--skills-dir=."},
		{"doctor", "--skills-dir=https://secret@example.org/", "--json"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: expected diagnostic only, got %v, %q", args, err, out.String())
		}
	}
	for _, invalid := range []string{"", "relative", home + "/missing/.."} {
		t.Setenv("HOME", invalid)
		for _, cmd := range [][]string{{"doctor"}, {"setup", "install"}} {
			for _, flags := range [][]string{nil, {"--host=codex"}, {"--host", "claude"}} {
				args := append(append(cmd, "--json"), flags...)
				var out bytes.Buffer
				if err := run(args, &out); err == nil || out.Len() != 0 {
					t.Errorf("%q with HOME=%q: got %v, %q", args, invalid, err, out.String())
				}
			}
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("help or invalid arguments wrote to disk: %v, %v", entries, err)
	}
}

func TestDoctorCustomDirectory(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DOCT_TOKEN", "secret-token")
	t.Setenv("DOCT_AUTHOR", "secret-author")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const dir = "-custom '$(echo unsafe)'"
	const flag = "--skills-dir=" + dir
	path := filepath.Join(project, dir, "doct", "SKILL.md")
	version := buildinfo.Version()
	if got := invoke(t, "version"); got != "doct "+version+"\n" {
		t.Fatalf("doct version = %q, expected %q", got, version)
	}
	check := func(status string, advice ...string) {
		t.Helper()
		raw := invoke(t, "doctor", "--json", flag)
		var got map[string]string
		if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got) != 6 || got["executable"] != exe || got["version"] != version ||
			got["path"] != path || got["status"] != status || got["activation"] != "unknown" {
			t.Fatalf("doctor: %s (%v)", raw, err)
		}
		step := got["next_step"]
		if strings.Contains(step, "$(echo") {
			t.Fatalf("directory interpolated into advice: %q", step)
		}
		for _, text := range advice {
			if !strings.Contains(strings.ToLower(step), text) {
				t.Errorf("%s: missing %q in advice %q", status, text, step)
			}
		}
		human := invoke(t, "doctor", flag)
		for _, value := range got {
			if !strings.Contains(human, value) {
				t.Errorf("missing %q in %q", value, human)
			}
		}
		for _, private := range []string{"secret-token", "secret-author", "secret-edit"} {
			if strings.Contains(raw, private) || strings.Contains(human, private) {
				t.Fatal("doctor disclosed environment or file contents")
			}
		}
	}
	check("absent", "doct setup install", "--skills-dir")
	if entries, err := os.ReadDir(project); err != nil || len(entries) != 0 {
		t.Fatalf("doctor created files: %v, %v", entries, err)
	}
	invoke(t, "setup", "install", flag)
	check("current", "host", "reload")
	if err := os.WriteFile(path, []byte("secret-edit"), 0600); err != nil {
		t.Fatal(err)
	}
	check("modified", "inspect", "back up")
	if err := os.Remove(filepath.Join(filepath.Dir(path), ".doct-install")); err != nil {
		t.Fatal(err)
	}
	check("unmanaged", "inspect", "back up")
	if data, err := os.ReadFile(path); err != nil || string(data) != "secret-edit" {
		t.Fatalf("doctor changed the user's skill: %v", err)
	}
}
