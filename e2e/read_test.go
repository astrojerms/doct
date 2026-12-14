package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"testing"
)

func TestRead(t *testing.T) {
	const markdown = "# Café\r\n\r\n你好, **world**"

	run := func(t *testing.T, args ...string) string {
		t.Helper()
		d := newDraft(t, markdown)
		out := d.ok(t, args...)
		d.check(t, false)
		return out
	}

	t.Run("original bytes", func(t *testing.T) {
		if out := run(t, "read", path); out != markdown {
			t.Fatalf("read: stdout %q; want %q", out, markdown)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		out := run(t, "read", "--json", path)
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
			d := newDraft(t, tc.input)
			d.reject(t, tc.args...)
			d.check(t, false)
		})
	}
}
