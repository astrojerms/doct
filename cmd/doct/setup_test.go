package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetupArguments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	for _, args := range [][]string{{"--help"}, {"setup", "--help"}, {"setup", "-h"}} {
		usage := invoke(t, args...)
		for _, text := range []string{"doct setup install", "doct setup status", "doct setup uninstall", "--skills-dir DIR", "$HOME/.agents/skills"} {
			if !strings.Contains(usage, text) {
				t.Errorf("%q: missing %q in help", args, text)
			}
		}
	}
	for _, args := range [][]string{
		{"setup"}, {"setup", "cleanup"}, {"setup", "--json"}, {"setup", "--help", "install"},
		{"setup", "install", "status"}, {"setup", "install", "--force"},
		{"setup", "install", "--json", "--json"}, {"setup", "uninstall", "--json=true"},
		{"setup", "install", "--skills-dir"}, {"setup", "install", "--skills-dir="},
		{"setup", "install", "--skills-dir", " "}, {"setup", "install", "--skills-dir=\xff"},
		{"setup", "install", "--skills-dir", "--json"}, {"setup", "install", "--skills-dir", "-h"},
		{"setup", "install", "--skills-dir", "https://example.org"},
		{"setup", "install", "--skills-dir=A", "--skills-dir", "B"},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: expected error and empty stdout, got %v, %q", args, err, out.String())
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("help or invalid arguments touched the home directory: %v, %v", entries, err)
	}
}

func TestSetupUnsupportedPlatform(t *testing.T) {
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		t.Skip("setup is supported on this platform")
	}
	dir := t.TempDir()
	for _, action := range []string{"install", "status", "uninstall"} {
		var out bytes.Buffer
		err := run([]string{"setup", action, "--skills-dir", dir, "--json"}, &out)
		if err == nil || out.Len() != 0 || diagnostic(err) == "" {
			t.Fatalf("unsupported setup %s: %v, stdout %q", action, err, out.String())
		}
	}
}

func TestSetupCustomDirectory(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("setup requires Linux or macOS")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("DOCT_AUTHOR", " ")
	t.Chdir(home)
	const dir = "host skills"
	path := filepath.Join(home, dir, "doct", "SKILL.md")
	out := invoke(t, "setup", "install", "--json", "--skills-dir="+dir)
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 3 || got["path"] != path || got["status"] != "current" || got["changed"] != true {
		t.Fatalf("install: %q, %v", out, err)
	}
	if err := os.WriteFile(path, []byte("my changes"), 0600); err != nil {
		t.Fatal(err)
	}
	status := invoke(t, "setup", "status", "--skills-dir", dir)
	if !strings.Contains(status, path) || !strings.Contains(status, "modified") || !strings.Contains(strings.ToLower(status), "reload") {
		t.Fatalf("missing path, state or reload guidance: %q", status)
	}
	var stdout bytes.Buffer
	err = run([]string{"setup", "uninstall", "--skills-dir", dir, "--json"}, &stdout)
	if err == nil || stdout.Len() != 0 || diagnostic(err) == "" {
		t.Fatalf("uninstall modified package: %v, stdout %q", err, stdout.String())
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "my changes" {
		t.Fatalf("modified skill not preserved: %q, %v", content, err)
	}
}
