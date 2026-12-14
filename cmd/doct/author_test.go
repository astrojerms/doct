package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

func isolatePreferences(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	t.Setenv("DOCT_AUTHOR", "")
}

func TestSavedTerminalAuthor(t *testing.T) {
	isolatePreferences(t)
	t.Chdir(t.TempDir())
	const path = "review.md"
	if err := os.WriteFile(path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(want string, flags ...string) {
		t.Helper()
		args := append([]string{"author", "--json"}, flags...)
		var got map[string]string
		if err := json.Unmarshal([]byte(invoke(t, args...)), &got); err != nil {
			t.Fatal(err)
		}
		if name, ok := got["author"]; !ok || name != want {
			t.Fatalf("%q returned %v, want saved author %q", args, got, want)
		}
	}
	check("")
	const saved = "Åsa\x1b[2J"
	check(saved, "--set", saved)
	if got := invoke(t, "author"); !strings.Contains(got, strconv.Quote(saved)) || strings.ContainsRune(got, '\x1b') {
		t.Fatalf("unsafe or incomplete display name: %q", got)
	}
	for _, bad := range [][]string{
		{"author", "--clear", "--set", "new"}, {"author", "--set=Jo", "--clear"},
		{"author", "--clear", "--clear"}, {"author", "--set"}, {"author", "--set="},
		{"author", "--set", " "}, {"author", "--set", "\xff"}, {"author", "--set=A", "--set=B"},
		{"author", path, "--clear"}, {"author", "--author", "new"},
	} {
		var out bytes.Buffer
		if err := run(bad, &out); err == nil || out.Len() != 0 {
			t.Fatalf("%q: expected error and empty stdout, got %v, %q", bad, err, out.String())
		}
	}
	t.Setenv("DOCT_AUTHOR", "environment")
	check(saved)
	comment := func(want string, flags ...string) {
		t.Helper()
		args := append([]string{"comment", path, "--quote=notes", "--body=OK"}, flags...)
		th := discussionResult(t, args...).Thread
		if th.Author != want || th.Messages[0].Author != want {
			t.Fatalf("comment author %q, %q; want %q", th.Author, th.Messages[0].Author, want)
		}
	}
	comment("explicit", "--author=explicit")
	comment("environment")
	t.Setenv("DOCT_AUTHOR", "")
	comment(saved)
	check("Lin", "--set=Lin")
	comment("Lin")
	check("", "--clear")
	check("")
	comment("local")
}
