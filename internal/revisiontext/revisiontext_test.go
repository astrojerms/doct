package revisiontext_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/revisiontext"
)

func checkReport(t *testing.T, got string, want ...string) {
	t.Helper()
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "\n") {
		t.Fatal("report must be complete UTF-8 lines")
	}
	for _, r := range got {
		if r != '\n' && !unicode.IsPrint(r) {
			t.Fatalf("unsafe output %U", r)
		}
	}
	for _, part := range want {
		if !strings.Contains(got, part) {
			t.Errorf("missing %.120q in %.1000q", part, got)
		}
	}
}

func TestShowDistinguishesBytesAndLineEndings(t *testing.T) {
	v := revision.Version{
		Selector: "saved\x1b[2J", Revision: "sha256:first",
		Markdown: "# Café \"界\"\r\n\n\t\\t  \n\x1b]8;;link\a\u009b\u202e\u2028\rEnd",
	}
	checkReport(t, revisiontext.Show(v), `Markdown: saved\x1b[2J`, "sha256:first", "--json",
		"# Café \"界\" [CRLF]\n [LF]\n"+`\t\\t\x20\x20 [LF]`+"\n"+`\x1b]8;;link\a\u009b\u202e\u2028\rEnd [no final newline]`)
	v.Markdown = ""
	checkReport(t, revisiontext.Show(v), "empty Markdown")
	v.Markdown = "\n"
	if got := revisiontext.Show(v); !strings.HasSuffix(got, "\n [LF]\n") || strings.Contains(got, "empty Markdown") {
		t.Fatalf("blank line reported as empty or unterminated: %q", got)
	}
}

func TestSafeDoesNotConfuseLiteralEscapesWithControls(t *testing.T) {
	if got, want := revisiontext.Safe("\\n\n\x00\x7f\u0085\u2066\u2029\xff"), `\\n\n\x00\x7f\u0085\u2066\u2029\xff`; got != want {
		t.Fatalf("unsafe or ambiguous field: got %q, want %q", got, want)
	}
}

func TestCompareLongStatementAndWhitespaceInContext(t *testing.T) {
	statement := `queue["` + strings.Repeat("x", 70000) + `"] --> `
	c := revision.Comparison{
		Meta:   revision.Meta{DocumentID: "doc", Revision: "unselected"},
		Before: revision.Side{Selector: "second", Revision: "sha256:2"},
		After:  revision.Side{Selector: "first", Revision: "sha256:1"},
		Hunks: []revision.Hunk{{Before: 41, After: 39, Blocks: []revision.Block{
			{Kind: "context", Text: "```mermaid\nflowchart LR\n"},
			{Kind: "remove", Text: statement + "cache\n```  \r\n"},
			{Kind: "add", Text: statement + "worker\n```"},
		}}},
	}
	got := revisiontext.Compare(c)
	checkReport(t, got, "Before (-): second\n  Revision: sha256:2\nAfter (+): first\n  Revision: sha256:1",
		"Before line 41 / After line 39", "  ```mermaid [LF]\n  flowchart LR [LF]\n"+
			"- "+statement+"cache [LF]\n- ```\\x20\\x20 [CRLF]\n"+
			"+ "+statement+"worker [LF]\n+ ``` [no final newline]\n", "doct show PATH VERSION")
	if strings.Contains(got, "unselected") {
		t.Fatal("compared an unselected revision")
	}
}

func TestCompareCurrentPlacementsAndImageOnlyChanges(t *testing.T) {
	attached := func(start, end int) anchor.Location {
		return anchor.Location{State: "attached", Start: &start, End: &end}
	}
	lost := anchor.Location{State: "detached", Reason: "image mismatch\r\x1b[K"}
	uncertain := anchor.Location{State: "ambiguous", Reason: "competing matches"}
	c := revision.Comparison{
		Before: revision.Side{Selector: "one", Markdown: []byte("![a](a.png)")},
		After:  revision.Side{Selector: "two", Markdown: []byte("![a](a.png)")},
		ImageChanges: []revision.ImageChange{
			{Path: "a.png", Change: "changed", Before: "digest1", After: "digest2"},
			{Path: "bad\npath", Change: "unavailable", Before: "absent", After: "unavailable"},
		},
		ImageChangesLimited: true,
		Placements: []revision.Placement{
			{ThreadID: "reference", Status: "resolved", Kind: "artifact", Change: "unchanged", Unhighlighted: true,
				Before: attached(0, 11), After: attached(0, 11), Quote: "![a](a.png)"},
			{ThreadID: "pixels", Status: "open", Kind: "region", Change: "lost", Before: attached(0, 11), After: lost,
				Target: artifact.Target{Kind: "region", Artifact: artifact.Ref{Kind: "image", Key: "id:panel"},
					Image: artifact.Image{Path: "a.png", SHA256: "digest1"}, Rect: artifact.Rect{X: 2, Width: 100, Height: 200}}},
			{ThreadID: "uncertain\nname", Status: "open", Kind: "text", Change: "ambiguous", Before: uncertain, After: uncertain},
		},
	}
	checkReport(t, revisiontext.Compare(c), "Markdown unchanged", "changed: \"a.png\"\n  Before: digest1\n  After:  digest2",
		`unavailable: "bad\npath"`, "After:  unavailable", "Additional local image references not listed",
		"Current discussions", `Thread "reference": unchanged (artifact, resolved, unhighlighted)`, `Selection: "![a](a.png)"`,
		`Thread "pixels": lost`, "image id:panel region x=2 y=0 width=100 height=200", `Before: attached at bytes [0, 11) "![a](a.png)"`,
		`After: detached — image mismatch\r\x1b[K`, `Thread "uncertain\nname": ambiguous`, "After: ambiguous — competing matches\n", "doct thread PATH ID")
}

// A round can compare a file before it has a review, where doct show fails.
func TestCompareWithoutReviewOffersNoShowCommand(t *testing.T) {
	c := revision.Comparison{
		Before: revision.Side{Selector: "entry", Revision: "sha256:1", Markdown: []byte("queue")},
		After:  revision.Side{Selector: "current", Revision: "sha256:2", Markdown: []byte("next")},
		Hunks: []revision.Hunk{{Before: 1, After: 1, Blocks: []revision.Block{
			{Kind: "remove", Text: "queue"}, {Kind: "add", Text: "next"},
		}}},
	}
	got := revisiontext.Compare(c)
	checkReport(t, got, "Before (-): entry", "- queue [no final newline]", "+ next [no final newline]")
	if strings.Contains(got, "doct show") || strings.Contains(got, "restore") {
		t.Fatalf("comparison without a review offers a command that needs one:\n%s", got)
	}
	c.DocumentID = "doc"
	checkReport(t, revisiontext.Compare(c), "Inspect either source: doct show PATH VERSION")
}

func TestCompareDiskAndDraftDoesNotSuggestSelectingDraftOnDisk(t *testing.T) {
	old, next, end := 0, 5, 10
	c := revision.Comparison{
		Before: revision.Side{Selector: "current", Markdown: []byte("queue")},
		After:  revision.Side{Selector: "draft", Markdown: []byte("new: queue")},
		Hunks: []revision.Hunk{{Before: 1, After: 1, Blocks: []revision.Block{
			{Kind: "remove", Text: "queue"}, {Kind: "add", Text: "new: queue"},
		}}},
		Placements: []revision.Placement{{ThreadID: "question", Kind: "text", Status: "open", Change: "moved", Quote: "queue",
			Before: anchor.Location{State: "attached", Start: &old, End: &next},
			After:  anchor.Location{State: "attached", Start: &next, End: &end},
		}},
	}
	checkReport(t, revisiontext.Compare(c), "Before (-): current", "After (+): draft", "- queue [no final newline]", "+ new: queue [no final newline]",
		`Thread "question": moved`, "Before: attached at bytes [0, 5)\n  After: attached at bytes [5, 10)", "Return to the editor for the draft", "doct show PATH current")
}
