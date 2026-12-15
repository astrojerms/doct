package preferences

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func configPath(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	path, err := preferencePath("author")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAuthorPreferenceLifecycle(t *testing.T) {
	path := configPath(t)
	if got, err := Author(); err != nil || got != "" {
		t.Fatalf("missing preference: got %q, %v", got, err)
	}
	if err := SetAuthor(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading or clearing a missing preference created a directory: %v", err)
	}
	const name = "  Zoë 李  "
	if err := SetAuthor(name); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("author preference readable by other users: %v", info.Mode())
	}
	for _, invalid := range []string{"\xff", " \t\n"} {
		if err := SetAuthor(invalid); err == nil {
			t.Errorf("accepted invalid display name %q", invalid)
		}
	}
	if got, err := Author(); err != nil || got != name {
		t.Fatalf("saved name not preserved: %q, %v", got, err)
	}
	if err := SetAuthor(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleared preference still present: %v", err)
	}
}

func TestAuthorDoesNotFollowLinksOrAcceptCorruptData(t *testing.T) {
	path := configPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if name, err := Author(); err == nil || name != "" {
		t.Fatalf("corrupt preference returned %q, %v", name, err)
	}
	if err := SetAuthor(""); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(other, []byte("not an author"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Skip(err)
	}
	if name, err := Author(); err == nil || name != "" {
		t.Fatalf("linked preference returned %q, %v", name, err)
	}
	if err := SetAuthor("Jo"); err == nil {
		t.Fatal("overwrote a linked preference")
	}
	if target, err := os.Readlink(path); err != nil || target != other {
		t.Fatalf("link changed: %q, %v", target, err)
	}
}
