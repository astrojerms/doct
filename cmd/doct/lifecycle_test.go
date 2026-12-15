//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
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

func TestPresentationSessionListingEscapesControls(t *testing.T) {
	var out bytes.Buffer
	err := printSession(&out, presentation.Record{ReviewID: "ABC", Title: "\nreview.ready", Author: "\x1b[2J", Path: "/path\r/new", Archived: true})
	if err != nil || strings.Count(out.String(), "\n") != 1 || strings.ContainsAny(out.String(), "\x1b\r") || !strings.Contains(out.String(), "archived") {
		t.Fatalf("unsafe session listing: %q, %v", out.String(), err)
	}
}
