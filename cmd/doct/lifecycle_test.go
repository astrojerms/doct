//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/presentation"
)

func TestPresentationLifecycleArguments(t *testing.T) {
	home := presentationHome(t)
	var list struct {
		Sessions []presentation.Record `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(invoke(t, "sessions", "--json")), &list); err != nil || list.Sessions == nil || len(list.Sessions) != 0 {
		t.Fatalf("empty catalog: %+v, %v", list, err)
	}
	l, err := presentation.Create("", strings.NewReader("Draft"), "Title", "Lee", true)
	if err != nil {
		t.Fatal(err)
	}
	id := l.ReviewID
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"sessions", id}, {"sessions", "--json", "--json"}, {"archive", "--json"}, {"archive", id, "unexpected"},
		{"promote", id}, {"promote", id, "--json"}, {"promote", id, home + "/saved", "--force"},
		{"cleanup", id, "--all"}, {"cleanup", l.Path},
	} {
		var out bytes.Buffer
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Errorf("unsafe invocation %q: %v, stdout %q", args, err, out.String())
		}
	}
	got := invoke(t, "sessions")
	if !strings.Contains(got, id) || !strings.Contains(got, "temporary") || strings.Contains(got, "archived") || !strings.Contains(got, l.Path) {
		t.Fatalf("invalid args modified the session: %q", got)
	}
}

func TestPresentationSessionListingIsolation(t *testing.T) {
	for _, damage := range []string{"directory link", "record link", "malformed record"} {
		t.Run(damage, func(t *testing.T) {
			presentationHome(t)
			create := func(title string) presentation.Record {
				l, err := presentation.Create("", strings.NewReader("draft"), title, "Lee", true)
				if err != nil {
					t.Fatal(err)
				}
				if err := l.Close(); err != nil {
					t.Fatal(err)
				}
				return l.Record
			}
			bad := create("secret title")
			good := create("intact")
			target := filepath.Dir(bad.Path)
			if damage != "directory link" {
				target = filepath.Join(target, "session.json")
			}
			if damage == "malformed record" {
				if err := os.WriteFile(target, []byte(`{"title":"secret title"`), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Rename(target, target+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target+".old", target); err != nil {
					t.Fatal(err)
				}
			}
			var out, stderr bytes.Buffer
			if err := lifecycle([]string{"sessions", "--json"}, &out, &stderr); err != nil {
				t.Fatal(err)
			}
			if warning := stderr.String(); !strings.Contains(warning, "skipped") || strings.Contains(warning, bad.Title) || strings.Contains(warning, bad.ReviewID) {
				t.Fatalf("missing or unsafe diagnostic: %q", warning)
			}
			var list struct {
				Sessions []presentation.Record `json:"sessions"`
			}
			if err := json.Unmarshal(out.Bytes(), &list); err != nil || len(list.Sessions) != 1 || list.Sessions[0] != good {
				t.Fatalf("expected only intact record, got %q, %v", out.String(), err)
			}
		})
	}
}

func TestPresentationSessionListingEscapesControls(t *testing.T) {
	var out bytes.Buffer
	err := printSession(&out, presentation.Record{ReviewID: "ABC", Title: "\nreview.ready", Author: "\x1b[2J", Path: "/path\r/new", Archived: true})
	if err != nil || strings.Count(out.String(), "\n") != 1 || strings.ContainsAny(out.String(), "\x1b\r") || !strings.Contains(out.String(), "archived") {
		t.Fatalf("unsafe session listing: %q, %v", out.String(), err)
	}
}
