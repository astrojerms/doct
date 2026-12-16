package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func settingsFile(t *testing.T) string {
	t.Helper()
	privatePreferences(t)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "doct")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "settings.json")
}

func TestServeSavedAddressAndOverride(t *testing.T) {
	file := settingsFile(t)
	d := newDraft(t, "Review these notes.")
	if err := os.WriteFile(file, []byte(`{"addr":"localhost:0","confirm":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	// A saved port of zero must allow independent simultaneous sessions,
	// not fall back to the same built-in port on every invocation.
	base := d.serveWith(t)
	second := d.serveWith(t)
	if second == base || d.ok(t, "read", second) != d.source {
		t.Fatal("saved loopback address did not create an independent session")
	}
	// A port we still hold cannot be bound again. An explicit option must
	// take precedence without rewriting the saved preference.
	busy := `{"addr":"` + strings.TrimPrefix(base, "http://") + `","hide_resolved":true}`
	if err := os.WriteFile(file, []byte(busy), 0600); err != nil {
		t.Fatal(err)
	}
	override := d.serve(t)
	if override == base || d.ok(t, "read", override) != d.source {
		t.Fatal("explicit --addr did not override the saved port")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != busy {
		t.Fatalf("serve modified saved settings: %q, %v", data, err)
	}
	d.check(t, false)
}

func TestServePreferenceCannotEnableSharing(t *testing.T) {
	file := settingsFile(t)
	s := newAccess(t)
	refuse := func(body, want string, flags ...string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, append([]string{"serve", path}, flags...)...)
		cmd.Dir = s.dir
		out, err := cmd.Output()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() <= 0 || len(out) != 0 {
			t.Fatalf("expected refusal before announcing a URL: %v", err)
		}
		s.noSecrets(t, string(exit.Stderr))
		contains(t, string(exit.Stderr), want)
	}
	const local = `{"addr":"127.0.0.1:0"}`
	refuse(local, "--access, --cert and --key", "--access", s.access)
	refuse(local, "loopback", "--addr=192.0.2.1:443")
	refuse(`{"addr":"192.0.2.1:443"}`, "loopback", "--access", s.access, "--cert", s.cert, "--key", s.key)
	refuse(`{"addr":"localhost:0","theme":""}`, "theme must be system, light or dark")
	refuse(`{"addr":"localhost:0","token":"`+s.reader+`"}`, "settings.json")
	// An explicit address ignores even a broken default. Serving and reading
	// must not depend on hidden credentials or require changing the profile.
	base := s.serve(t)
	if s.ok(t, "read", base) != s.source {
		t.Fatal("explicit listener did not serve the requested document")
	}
	s.check(t, false)
}
