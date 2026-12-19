//go:build linux || darwin

package e2e

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkSetup(t *testing.T, out, file, status string, changed bool) {
	t.Helper()
	got := decode[map[string]any](t, out)
	if got["path"] != file || got["status"] != status || got["changed"] != changed {
		t.Fatalf("setup: got %s, want path %q, status %q, changed %t", out, file, status, changed)
	}
}

func TestSetupSkillLifecycle(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := draft{dir: localProjectDir(t)}
	t.Setenv("PATH", "")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:0")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:0")
	const skill = ".agents/skills/doct/SKILL.md"
	file := filepath.Join(home.dir, skill)

	empty := boundaryFiles(t, d, home)
	contains(t, d.ok(t, "setup", "--help"), "install", "status", "uninstall", "--skills-dir")
	contains(t, d.reject(t, "setup", "install", "--skills-dir"), "skills-dir")
	checkSetup(t, d.ok(t, "setup", "status", "--json"), file, "absent", false)
	if !maps.Equal(empty, boundaryFiles(t, d, home)) {
		t.Fatal("setup inspection or invalid arguments wrote to the home or working directory")
	}

	checkSetup(t, d.ok(t, "setup", "install", "--json"), file, "current", true)
	bundled := draft{dir: "../skills/doct"}.contents(t, "SKILL.md")
	if home.contents(t, skill) != bundled {
		t.Fatal("installed skill differs from skills/doct/SKILL.md")
	}
	if entries, err := os.ReadDir(home.dir); err != nil || len(entries) != 1 || entries[0].Name() != ".agents" {
		t.Fatalf("expected only the skill tree in an empty home, got %v (%v)", entries, err)
	}
	if err := os.Chtimes(file, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	checkSetup(t, d.ok(t, "setup", "status", "--json"), file, "current", false)
	checkSetup(t, d.ok(t, "setup", "install", "--json"), file, "current", false)
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("inspection or repeat install rewrote the skill: %v (%v)", info, err)
	}

	checkSetup(t, d.ok(t, "setup", "uninstall", "--json"), file, "absent", true)
	checkSetup(t, d.ok(t, "setup", "uninstall", "--json"), file, "absent", false)
	for _, dir := range []string{filepath.Join(home.dir, ".agents/skills"), d.dir} {
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty directory %s after uninstall, got %v (%v)", dir, entries, err)
		}
	}
}

func TestSetupProjectSkill(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := newDraft(t, "Keep one worker.")
	d.ok(t, "comment", path, "--quote", "worker", "--body", "Which one?")
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	prefs := draft{dir: filepath.Join(config, "doct")}
	const parent = ".agents/skills"
	dir := filepath.Join(d.dir, parent)
	other := draft{dir: filepath.Join(dir, "another skill")}
	for _, target := range []draft{prefs, other} {
		if err := os.MkdirAll(target.dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	prefs.writeFixture(t, "settings.json", `{"theme":"light"}`)
	other.writeFixture(t, "SKILL.md", "Another skill\n")
	home.writeFixture(t, ".profile", "# local shell settings\n")
	before := boundaryFiles(t, d, home)

	file := filepath.Join(dir, "doct/SKILL.md")
	out := d.ok(t, "setup", "install", "--skills-dir", parent)
	contains(t, out, file)
	lower := strings.ToLower(out)
	contains(t, lower, "current")
	if !strings.Contains(lower, "reload") && !strings.Contains(lower, "restart") {
		t.Fatalf("missing host reload instructions: %s", out)
	}
	checkSetup(t, d.ok(t, "setup", "status", "--json"), filepath.Join(home.dir, parent, "doct/SKILL.md"), "absent", false)
	checkSetup(t, home.ok(t, "setup", "status", "--skills-dir", dir, "--json"), file, "current", false)
	checkSetup(t, home.ok(t, "setup", "uninstall", "--skills-dir", dir, "--json"), file, "absent", true)
	if !maps.Equal(before, boundaryFiles(t, d, home)) {
		t.Fatal("project setup left files behind or changed the review, settings, profile or another skill")
	}
}

func TestSetupExistingDirectory(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := draft{dir: localProjectDir(t)}
	const parent = "team skills"
	dir := filepath.Join(d.dir, parent, "doct")
	file := filepath.Join(dir, "SKILL.md")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	setup := func(action, status string, changed bool) {
		t.Helper()
		checkSetup(t, d.ok(t, "setup", action, "--skills-dir", parent, "--json"), file, status, changed)
	}
	for _, entry := range []string{"notes", ".keep", ""} {
		if entry != "" {
			d.writeFixture(t, filepath.Join(parent, "doct", entry), "private notes")
		}
		before := boundaryFiles(t, home, d)
		checkDoctor(t, d, file, "absent", "--skills-dir", parent)
		setup("status", "absent", false)
		setup("uninstall", "absent", false)
		if entry != "" {
			err := d.reject(t, "setup", "install", "--skills-dir", parent, "--json")
			contains(t, err, file, "package conflict", "not empty")
			exclude(t, err, "unmanaged", "private notes")
		}
		if !maps.Equal(before, boundaryFiles(t, home, d)) {
			t.Fatal("changed the project or home without installing a skill")
		}
		if entry != "" {
			if err := os.Remove(filepath.Join(dir, entry)); err != nil {
				t.Fatal(err)
			}
		}
	}
	setup("install", "current", true)
	checkDoctor(t, d, file, "current", "--skills-dir", parent)
	setup("status", "current", false)
	setup("install", "current", false)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	checkDoctor(t, d, file, "modified", "--skills-dir", parent)
	setup("status", "modified", false)
}

func TestSetupProtectsUserSkills(t *testing.T) {
	for _, status := range []string{"unmanaged", "modified"} {
		t.Run(status, func(t *testing.T) {
			home := draft{dir: isolatePresentation(t)}
			d := draft{dir: localProjectDir(t)}
			const parent = "team project/host/skills"
			const skill = parent + "/doct/SKILL.md"
			file := filepath.Join(d.dir, skill)
			if status == "unmanaged" {
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				d.writeFixture(t, skill, draft{dir: "../skills/doct"}.contents(t, "SKILL.md"))
			} else {
				checkSetup(t, d.ok(t, "setup", "install", "--skills-dir", parent, "--json"), file, "current", true)
				d.writeFixture(t, skill, d.contents(t, skill)+"\nMy local instructions\n")
			}
			before := boundaryFiles(t, d, home)
			checkSetup(t, d.ok(t, "setup", "status", "--skills-dir", parent, "--json"), file, status, false)
			for _, action := range []string{"install", "uninstall"} {
				d.reject(t, "setup", action, "--skills-dir", parent, "--json")
				if !maps.Equal(before, boundaryFiles(t, d, home)) {
					t.Fatalf("setup %s changed an %s package or unrelated files", action, status)
				}
			}
		})
	}
}
