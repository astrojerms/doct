//go:build linux || darwin

package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func writeProjectFile(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func projectReview(id string) string {
	return fmt.Sprintf(" {\"version\":1, \"document_id\":%q, \"threads\":[]}\r\n", id)
}

func openProject(t *testing.T, root string, private ...string) *Project {
	t.Helper()
	p, err := Open(root, private...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func TestWorkspaceRejectsPrivateHistory(t *testing.T) {
	for _, tc := range []struct{ root, source string }{
		{"old/doct/rounds", "a.md"},
		{"old/doct", "Passes/a.md"},
		{"old", "doct/revisions/a.md"},
	} {
		root := filepath.Join(projectRoot(t), tc.root)
		writeProjectFile(t, root, tc.source, "source")
		writeProjectFile(t, root, tc.source+".doct.json", projectReview("A"))
		if err := Init(root, []string{tc.source}); err == nil {
			t.Errorf("initialized workspace with %s/%s", tc.root, tc.source)
		}
		writeProjectFile(t, root, Filename, fmt.Sprintf(`{"version":1,"documents":[{"path":%q,"document_id":"A"}]}`, tc.source))
		if p, err := Open(root); err == nil {
			p.Close()
			t.Errorf("opened workspace with %s/%s", tc.root, tc.source)
		}
	}
}

func TestInitOnlyExplicitInitializedReviews(t *testing.T) {
	root := projectRoot(t)
	docs := []Document{{"design/notes.md", "B"}, {"plan/notes.md", "b"}, {"unrelated.md", "other"}}
	for _, d := range docs {
		writeProjectFile(t, root, d.Path, "unchanged\r\n")
		writeProjectFile(t, root, d.Path+".doct.json", projectReview(d.DocumentID))
	}
	if err := Init(root, []string{docs[1].Path, docs[0].Path}); err != nil {
		t.Fatal(err)
	}
	if err := Init(root, []string{"unrelated.md"}); err == nil {
		t.Fatal("overwrote an existing project")
	}
	p := openProject(t, root)
	got := p.Documents()
	if !slices.Equal(got, docs[:2]) {
		t.Fatalf("wrong bindings: %+v", got)
	}
	got[0] = docs[2]
	if !slices.Equal(p.Documents(), docs[:2]) {
		t.Fatal("modifying a catalog result changed the scope")
	}
	for _, id := range []string{"other", "notes.md", docs[0].Path, ""} {
		if _, err := p.Store(id); err == nil {
			t.Errorf("bound unlisted selector %q", id)
		}
	}
	for _, d := range docs {
		for name, want := range map[string]string{d.Path: "unchanged\r\n", d.Path + ".doct.json": projectReview(d.DocumentID)} {
			if b, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(b) != want {
				t.Fatalf("init altered %s: %q (%v)", name, b, err)
			}
		}
	}
}

func TestInitFailureNeverPublishes(t *testing.T) {
	root := projectRoot(t)
	writeProjectFile(t, root, "a.md", "source")
	writeProjectFile(t, root, "a.md.doct.json", projectReview("A"))
	writeProjectFile(t, root, "b.md", "source")
	for _, sidecar := range []string{"", "{", projectReview("A"), projectReview("bad id")} {
		if sidecar != "" {
			writeProjectFile(t, root, "b.md.doct.json", sidecar)
		}
		if err := Init(root, []string{"a.md", "b.md"}); err == nil {
			t.Fatalf("accepted bad second review %q", sidecar)
		}
		if _, err := os.Lstat(filepath.Join(root, Filename)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed init left a configuration: %v", err)
		}
	}
}

const projectPolicy = `{"version":1,"documents":[{"path":"a.md","document_id":"A"}]}`

func TestProjectRevokesExistingStoresUntilReopen(t *testing.T) {
	for _, change := range []string{"same bytes new inode", "same size and mtime", "removed"} {
		t.Run(change, func(t *testing.T) {
			root := projectRoot(t)
			writeProjectFile(t, root, Filename, projectPolicy)
			writeProjectFile(t, root, "a.md", "original text")
			writeProjectFile(t, root, "a.md.doct.json", projectReview("A"))
			p := openProject(t, root)
			s, err := p.Store("A")
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.Read(nil); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(root, Filename)
			backup := name + ".old"
			if change == "same size and mtime" {
				info, err := os.Stat(name)
				if err != nil {
					t.Fatal(err)
				}
				writeProjectFile(t, root, Filename, `{"version":1,"documents":[{"path":"b.md","document_id":"A"}]}`)
				if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Rename(name, backup); err != nil {
					t.Fatal(err)
				}
				if change == "same bytes new inode" {
					writeProjectFile(t, root, Filename, projectPolicy)
				}
			}
			if _, _, err := s.Read(nil); err == nil {
				t.Fatal("issued store still read after workspace drift")
			}
			if change == "same size and mtime" {
				writeProjectFile(t, root, Filename, projectPolicy)
			} else if err := os.Rename(backup, name); err != nil {
				t.Fatal(err)
			}
			if p.Check() == nil || len(p.Documents()) != 0 {
				t.Fatal("restoring a revoked policy revived the running project")
			}
			if _, err := openProject(t, root).Store("A"); err != nil {
				t.Fatalf("cannot reopen restored workspace: %v", err)
			}
		})
	}
}

func TestProjectBindsOnlySelectedParents(t *testing.T) {
	root := projectRoot(t)
	writeProjectFile(t, root, Filename, `{"version":1,"documents":[
		{"path":"allowed/a.md","document_id":"A"},
		{"path":"other/b.md","document_id":"B"},
		{"path":"missing/private.md","document_id":"C"}],"exclude":["MISSING"]}`)
	writeProjectFile(t, root, "allowed/a.md", "first")
	writeProjectFile(t, root, "allowed/a.md.doct.json", projectReview("A"))
	writeProjectFile(t, root, "other/b.md", "other")
	p := openProject(t, root)
	if _, err := p.Store("C"); err == nil {
		t.Fatal("bound excluded document")
	}
	a, err := p.Store("A")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Read(nil); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"allowed", "other"} {
		if err := os.Rename(filepath.Join(root, dir), filepath.Join(root, dir+"-old")); err != nil {
			t.Fatal(err)
		}
	}
	writeProjectFile(t, root, "allowed/a.md", "substitute")
	writeProjectFile(t, root, "allowed/a.md.doct.json", projectReview("A"))
	writeProjectFile(t, root, "other/b.md", "new")
	writeProjectFile(t, root, "other/b.md.doct.json", projectReview("B"))
	if _, _, err := a.Read(nil); err == nil {
		t.Fatal("bound store accepted a replacement parent")
	}
	b, err := p.Store("B")
	if err != nil {
		t.Fatalf("unselected document parent pinned during another binding: %v", err)
	}
	if doc, _, err := b.Read(nil); err != nil || string(doc.Markdown) != "new" {
		t.Fatalf("first authorized use: %q (%v)", doc.Markdown, err)
	}
}

func TestPrivateFilesCannotBeProjectInputs(t *testing.T) {
	root := projectRoot(t)
	writeProjectFile(t, root, Filename, projectPolicy)
	writeProjectFile(t, root, "a.md", "secret")
	writeProjectFile(t, root, "a.md.doct.json", projectReview("A"))
	if p, err := Open(root, filepath.Join(root, Filename)); err == nil {
		p.Close()
		t.Fatal("used a private file as project settings")
	}
	for _, name := range []string{"a.md", "a.md.doct.json"} {
		p := openProject(t, root, filepath.Join(root, name))
		if f, err := p.OpenPrivate(filepath.Join(root, Filename)); err == nil {
			f.Close()
			t.Fatal("credential reader opened an unregistered file")
		}
		s, err := p.Store("A")
		if err == nil {
			_, _, err = s.Read(nil)
		}
		if err == nil {
			t.Errorf("returned private file %s", name)
		}
	}
}
