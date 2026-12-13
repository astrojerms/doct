package document

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name     string
		markdown string
		revision string
	}{
		{"empty", "", "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"BOM and CRLF", "\ufeff# café\r\n\r\nquote > ©", "sha256:63a3db9b1a59b2ab149653ac3881bc0bf017b396f70b9ec2ebbb8095e5b3e514"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "notes.md")
			if err := os.WriteFile(path, []byte(tc.markdown), 0600); err != nil {
				t.Fatal(err)
			}
			doc, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if doc.Path != path || string(doc.Markdown) != tc.markdown {
				t.Fatalf("read path %q, markdown %q; want %q, %q", doc.Path, doc.Markdown, path, tc.markdown)
			}
			if got := doc.Revision(); got != tc.revision {
				t.Errorf("revision = %q, want %q", got, tc.revision)
			}
		})
	}
}

func TestReadErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	if _, err := Read(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v, want not found", err)
	}
	if _, err := Read(dir); err == nil || !strings.Contains(err.Error(), filepath.Base(dir)) {
		t.Errorf("directory: expected error naming %q, got %v", dir, err)
	}
	if err := os.WriteFile(path, []byte("# valid prefix\n\xe2\x82"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil || !strings.Contains(err.Error(), "UTF-8") || !strings.Contains(err.Error(), "notes.md") {
		t.Errorf("truncated character: expected UTF-8 error naming notes.md, got %v", err)
	}
}
