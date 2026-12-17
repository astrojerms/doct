//go:build linux || darwin

package e2e

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkDoctor(t *testing.T, d draft, file, status string, selector ...string) {
	t.Helper()
	args := append([]string{"doctor"}, selector...)
	out := d.ok(t, append(args, "--json")...)
	human := d.ok(t, args...)
	for _, text := range []string{out, human} {
		exclude(t, text, "PrivateSessionToken", "PrivateSkillInstructions", "DOCT_ORIGIN", "DOCT_TOKEN")
	}
	got := decode[map[string]string](t, out)
	// On macOS the path of our temporary executable may traverse /var.
	real, err := filepath.EvalSymlinks(binary)
	if err != nil {
		t.Fatal(err)
	}
	exe, next := got["executable"], got["next_step"]
	if len(got) != 6 || (exe != binary && exe != real) || got["version"] != binaryVersion || got["path"] != file ||
		got["status"] != status || got["activation"] != "unknown" || next == "" {
		t.Fatalf("doctor %q: want running copy, %s at %q and unknown activation, got %s", selector, status, file, out)
	}
	contains(t, human, exe, binaryVersion, file, status, next)
	contains(t, strings.ToLower(human), "activation: unknown")
	advice := strings.ToLower(next)
	switch status {
	case "absent", "outdated":
		contains(t, advice, "doct setup install", "this executable")
		if len(selector) != 0 && selector[0] == "--host" {
			contains(t, advice, "--host "+selector[1])
		}
		if status == "outdated" {
			contains(t, advice, "refresh")
		}
	case "current":
		contains(t, advice, "host", "reload")
	case "unmanaged", "modified":
		contains(t, advice, "inspect", "back up")
		exclude(t, advice, "setup install", "setup uninstall", "--force")
	}
}

func TestDoctorHostSkills(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := draft{dir: localProjectDir(t)}
	// Only the absolute binary under test should run, even with another doct
	// first on PATH and an agent host and session apparently available.
	bin := localProjectDir(t)
	for _, name := range []string{"doct", "codex", "claude"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n: > \"$HOME/unexpected\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("offline skill command contacted a session")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	t.Setenv("DOCT_ORIGIN", trap.URL)
	t.Setenv("DOCT_TOKEN", "PrivateSessionToken")

	codex := filepath.Join(home.dir, ".agents/skills/doct/SKILL.md")
	claude := filepath.Join(home.dir, ".claude/skills/doct/SKILL.md")
	empty := boundaryFiles(t, home, d)
	contains(t, d.ok(t, "doctor", "--help"), "--host", "codex", "claude", "--skills-dir", "--json")
	checkDoctor(t, d, codex, "absent")
	checkDoctor(t, d, codex, "absent", "--host", "codex")
	checkDoctor(t, d, claude, "absent", "--host", "claude")
	if !maps.Equal(empty, boundaryFiles(t, home, d)) {
		t.Fatal("doctor wrote to the home or project before installation")
	}

	checkSetup(t, d.ok(t, "setup", "install", "--host", "codex", "--json"), codex, "current", true)
	checkSetup(t, d.ok(t, "setup", "status", "--json"), codex, "current", false)
	checkDoctor(t, d, codex, "current", "--host", "codex")
	checkSetup(t, d.ok(t, "setup", "install", "--host", "claude", "--json"), claude, "current", true)
	installed := boundaryFiles(t, home, d)

	// Simulate an intact older managed copy, not just an edited skill.
	pkg := draft{dir: filepath.Dir(claude)}
	const old = "PrivateSkillInstructions from an earlier release\n"
	pkg.writeFixture(t, "SKILL.md", old)
	pkg.writeFixture(t, ".doct-install", fmt.Sprintf("doct skill v1 sha256:%x\n", sha256.Sum256([]byte(old))))
	before := boundaryFiles(t, home, d)
	checkDoctor(t, d, claude, "outdated", "--host", "claude")
	checkSetup(t, d.ok(t, "setup", "status", "--host=claude", "--json"), claude, "outdated", false)
	checkDoctor(t, d, codex, "current")
	if !maps.Equal(before, boundaryFiles(t, home, d)) {
		t.Fatal("diagnosis changed an installation or wrote unrelated files")
	}
	checkSetup(t, d.ok(t, "setup", "install", "--host", "claude", "--json"), claude, "current", true)
	if !maps.Equal(installed, boundaryFiles(t, home, d)) {
		t.Fatal("refresh did not restore exactly the bundled skill and receipt")
	}
	if err := os.Chtimes(claude, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	checkDoctor(t, d, claude, "current", "--host", "claude")
	checkDoctor(t, d, claude, "current", "--skills-dir", filepath.Dir(pkg.dir))
	checkSetup(t, d.ok(t, "setup", "install", "--host", "claude", "--json"), claude, "current", false)
	if info, err := os.Stat(claude); err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("diagnosis or repeat install rewrote the refreshed skill: %v (%v)", info, err)
	}
	for _, changed := range []bool{true, false} {
		checkSetup(t, d.ok(t, "setup", "uninstall", "--host", "claude", "--json"), claude, "absent", changed)
	}
	home.absentLocal(t, ".claude/skills/doct", "unexpected")
	checkSetup(t, d.ok(t, "setup", "status", "--host", "codex", "--json"), codex, "current", false)
	checkSetup(t, d.ok(t, "setup", "uninstall", "--host", "codex", "--json"), codex, "absent", true)
	home.absentLocal(t, ".agents/skills/doct", "unexpected")
}

func TestDoctorProtectsUserSkills(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := newDraft(t, "Keep the project.")
	d.ok(t, "comment", path, "--quote", "project", "--body", "Keep this too.")
	d.ok(t, "setup", "install", "--host", "claude")
	const edited = ".claude/skills/doct/SKILL.md"
	const manual = ".agents/skills/doct/SKILL.md"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(home.dir, manual)), 0700); err != nil {
		t.Fatal(err)
	}
	home.writeFixture(t, manual, home.contents(t, edited)) // Identical bytes, no receipt.
	home.writeFixture(t, edited, "PrivateSkillInstructions\n")
	t.Setenv("DOCT_TOKEN", "PrivateSessionToken")
	before := boundaryFiles(t, home, d)
	for _, tc := range []struct{ host, skill, status string }{
		{"codex", manual, "unmanaged"}, {"claude", edited, "modified"},
	} {
		file := filepath.Join(home.dir, tc.skill)
		checkDoctor(t, d, file, tc.status, "--host", tc.host)
		checkSetup(t, d.ok(t, "setup", "status", "--host", tc.host, "--json"), file, tc.status, false)
		for _, action := range []string{"install", "uninstall"} {
			d.reject(t, "setup", action, "--host", tc.host, "--json")
			if !maps.Equal(before, boundaryFiles(t, home, d)) {
				t.Fatalf("%s changed protected files for %s", action, tc.host)
			}
		}
	}
	if err := os.Symlink(filepath.Join(home.dir, ".agents/skills"), filepath.Join(d.dir, "linked")); err != nil {
		t.Fatal(err)
	}
	before = boundaryFiles(t, home, d)
	exclude(t, d.reject(t, "doctor", "--skills-dir", "linked", "--json"), "PrivateSessionToken", "PrivateSkillInstructions")
	if !maps.Equal(before, boundaryFiles(t, home, d)) {
		t.Fatal("failed inspection changed the project or installations")
	}
}

func TestDoctorSelectors(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := draft{dir: localProjectDir(t)}
	empty := boundaryFiles(t, home, d)
	parent := filepath.Join(home.dir, ".agents/skills")
	reject := func(selector ...string) {
		t.Helper()
		d.reject(t, append([]string{"doctor", "--json"}, selector...)...)
		d.reject(t, append([]string{"setup", "install", "--json"}, selector...)...)
	}
	reject("--host")
	reject("--host=")
	reject("--host", "Claude")
	reject("--host", "other")
	reject("--host", "codex", "--host=codex")
	reject("--host", "codex", "--skills-dir", parent)
	reject("--skills-dir", parent, "--host", "codex")
	reject("--skills-dir", parent, "--skills-dir", parent)
	for _, value := range []string{"relative", ""} {
		t.Setenv("HOME", value)
		reject()
		reject("--host", "codex")
		reject("--host", "claude")
	}
	if !maps.Equal(empty, boundaryFiles(t, home, d)) {
		t.Fatal("bad selectors or invalid HOME created files")
	}

	const project = "team skills"
	file := filepath.Join(d.dir, project, "doct/SKILL.md")
	checkSetup(t, d.ok(t, "setup", "install", "--skills-dir", project, "--json"), file, "current", true)
	checkDoctor(t, d, file, "current", "--skills-dir", project)
	checkSetup(t, d.ok(t, "setup", "uninstall", "--skills-dir", project, "--json"), file, "absent", true)
}
