package project

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestManifestRejectsAmbiguousConfiguration(t *testing.T) {
	const doc = `{"path":"notes.md","document_id":"notes"}`
	const base = `{"version":1,"documents":[` + doc + `]}`
	for _, bad := range []string{
		`{}`, `null`, `[]`, base + `{}`, base[:len(base)-1],
		`{"version":1,"documents":[]}`, `{"version":1,"documents":null}`,
		`{"version":1,"documents":[null]}`, `{"version":1,"documents":[{}]}`,
		`{"version":1,"documents":[{"path":"notes.md"}]}`,
		`{"version":1,"documents":[{"document_id":"notes"}]}`,
		strings.Replace(base, `"version":1`, `"version":2`, 1),
		strings.Replace(base, `"version":1`, `"version":"1"`, 1),
		strings.Replace(base, `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(base, `"version":1`, `"Version":1`, 1),
		strings.Replace(base, `"path":`, `"path":"old.md","p\u0061th":`, 1),
		strings.Replace(base, `"path":`, `"read":true,"path":`, 1),
		strings.Replace(base, `notes.md`, "\xff.md", 1),
		strings.Replace(base, `notes.md`, `\udc00.md`, 1),
		base + strings.Repeat(" ", maxConfig-len(base)+1),
	} {
		if _, err := decode([]byte(bad)); err == nil {
			t.Fatalf("accepted malformed workspace %.200q", bad)
		}
	}
	for _, field := range []string{
		`"root":"other"`, `"storage":null`, `"storage":""`, `"storage":"PROJECT"`,
		`"storage":"other"`, `"exclude":null`, `"exclude":"notes.md"`,
		`"exclude":[null]`, `"exclude":["a","A"]`, `"exclude":["../private"]`,
	} {
		if _, err := decode([]byte(base[:len(base)-1] + "," + field + "}")); err == nil {
			t.Errorf("accepted invalid setting %s", field)
		}
	}
	if _, err := decode([]byte(base + strings.Repeat(" ", maxConfig-len(base)))); err != nil {
		t.Fatalf("at byte limit: %v", err)
	}
}

func TestWorkspacePathsAndIDs(t *testing.T) {
	for _, bad := range []string{
		"", "a.txt", "a.md/", "notes", "/tmp/n.md", "https://example.com/n.md", `C:\n.md`, `a\b.md`,
		"a/./b.md", "a/../b.md", "x//n.md", ".hidden.md", "x/.git/n.md", ".doct/reviews/n.md",
		"DOCT.WORKSPACE.JSON/n.md", "a.doct.jſon/n.md", "notes.md.DOCT.txn/n.md", "*/n.md", "[ab].md", "a?.md",
		"con.md", "com¹.html", "LPT1 .md", "x./n.md", "x /n.md", "a\nn.md", "a\x00.md", "a\u202e.md",
		strings.Repeat("d/", 32) + "a.md", strings.Repeat("x", 256) + "/a.md", strings.Repeat("x", 243) + ".md",
		strings.Repeat(strings.Repeat("x", 255)+"/", 4) + "a.md",
	} {
		if ValidPath(bad) {
			t.Errorf("accepted invalid path %q", bad)
		}
	}
	for _, name := range []string{
		"Design Notes/λ.MD", "plan/a.MarkDown", "Docs/x.hTm", "outline.HTML",
		strings.Repeat("d/", 31) + "a.md", strings.Repeat("x", 242) + ".md",
	} {
		if !ValidPath(name) {
			t.Errorf("rejected valid path %q", name)
		}
	}
	for _, id := range []string{"", ".hidden", "-x", "r/eview", "*", "é", "a b", "a\n", strings.Repeat("x", 129)} {
		if ValidID(id) {
			t.Errorf("accepted invalid ID %q", id)
		}
	}
	if !ValidID("_0.x-y") || !ValidID(strings.Repeat("A", 128)) {
		t.Fatal("rejected portable review IDs")
	}
}

func TestWorkspaceRejectsCollisionsEvenWhenExcluded(t *testing.T) {
	acute := strings.Repeat("\u0301", 30)
	left, right := "x"+acute+"\u0327", "x\u0327"+acute
	for _, pair := range [][2]Document{
		{{"a.md", "a"}, {"a.md", "b"}},
		{{"a.md", "a"}, {"b.md", "a"}},
		{{"a.md", "a"}, {"b.md", "unsupported id"}},
		{{"a.md", "a"}, {"A.MD", "b"}},
		{{"a.md", "a"}, {"A.MD/b.md", "b"}},
		{{"a.md/b.md", "b"}, {"a.md", "a"}},
		{{"a/b.md", "a"}, {"A/c.md", "b"}},
		{{"ſerver.md", "a"}, {"Server.md", "b"}},
		{{"Cafe\u0301.md", "a"}, {"CAFÉ.md", "b"}},
		{{left + ".md", "a"}, {right + ".md", "b"}},
		{{left + "/a.md", "a"}, {right + "/b.md", "b"}},
		{{left + ".md", "a"}, {right + ".md/b.md", "b"}},
	} {
		data, err := json.Marshal(config{Version: 1, Storage: Adjacent, Documents: pair[:], Exclude: []string{pair[1].Path}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decode(data); err == nil {
			t.Errorf("accepted conflicting bindings %s", data)
		}
	}
}

func TestWorkspaceExclusionsBeforeBinding(t *testing.T) {
	c, err := decode([]byte(`{"version":1,"documents":[
		{"path":"z/notes.md","document_id":"b"},
		{"path":"docs/private.md","document_id":"c"},
		{"path":"docs/Drafts/old.md","document_id":"d"},
		{"path":"docs/draftsmanship.md","document_id":"B"},
		{"path":"docs/ſecret.md","document_id":"s"},
		{"path":"Cafe\u0301/page.htm","document_id":"f"}],
		"exclude":["docs/PRIVATE.md","docs/drafts","docs/secret.md","CAFÉ"]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Document{{"docs/draftsmanship.md", "B"}, {"z/notes.md", "b"}}
	if c.Storage != Adjacent || !slices.Equal(c.Documents, want) {
		t.Fatalf("wrong workspace scope: %+v", c)
	}
}

func TestWorkspaceLongCombiningSequences(t *testing.T) {
	acute := strings.Repeat("\u0301", 30)
	// Each U+0344 decomposes to two marks. Folding Greek capital iota
	// to the lowest rune in its class produces combining U+0345.
	double := strings.Repeat("\u0344", 15)
	capitalIota := strings.Repeat("\u0399", 30)
	for _, tc := range []struct {
		name, included, excluded string
		keep                     bool
	}{
		{"file", "x" + acute + "\u0327.md", "x\u0327" + acute + ".md", false},
		{"directory", "x" + acute + "\u0327/a.md", "X\u0327" + acute, false},
		{"decomposition", "x" + double + "\u0327.md", "x\u0327" + double + ".md", false},
		{"fold", "x" + capitalIota + "\u0327.md", "x\u0327" + capitalIota + ".md", false},
		{"literal joiner", "x" + acute + "\u034f\u0327.md", "x" + acute + "\u0327.md", true},
		{"same class", "x" + acute + "\u0300.md", "x\u0300" + acute + ".md", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := Document{tc.included, "notes"}
			data, err := json.Marshal(config{
				Version: 1, Storage: Adjacent,
				Documents: []Document{doc},
				Exclude:   []string{tc.excluded},
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := decode(data)
			if err != nil {
				t.Fatal(err)
			}
			var want []Document
			if tc.keep {
				want = []Document{doc}
			}
			if !slices.Equal(got.Documents, want) {
				t.Errorf("included %v, want %v", got.Documents, want)
			}
		})
	}
}

func TestWorkspaceEntryLimits(t *testing.T) {
	c := config{Version: 1, Storage: Shared}
	for i := range 257 {
		name := fmt.Sprintf("doc%d", i)
		c.Documents = append(c.Documents, Document{name + ".md", name})
		c.Exclude = append(c.Exclude, name)
	}
	for _, counts := range [][2]int{{256, 256}, {257, 256}, {256, 257}} {
		in := c
		in.Documents, in.Exclude = c.Documents[:counts[0]], c.Exclude[:counts[1]]
		data, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		_, err = decode(data)
		if (err == nil) != (counts == [2]int{256, 256}) {
			t.Errorf("documents, exclusions %v: %v", counts, err)
		}
	}
}
