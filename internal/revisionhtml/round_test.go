package revisionhtml

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/revision"
	"golang.org/x/net/html"
)

func roundPageFor(t *testing.T, r Round) (string, *html.Node) {
	t.Helper()
	var page bytes.Buffer
	if err := renderRound(&page, r); err != nil {
		t.Fatal(err)
	}
	out := page.String()
	doc, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	return out, doc
}

func TestRoundReportPrivacyAndNavigation(t *testing.T) {
	before := []byte("# Plan\n\nShip the old plan.\n")
	after := []byte("# Plan\n\nShip the new plan.\n\nMore.\n")
	c := revision.Comparison{
		Meta:       revision.Meta{Path: "/private/author/plan.md", DocumentID: "doc-1"},
		Before:     revision.Side{Selector: "entry-7", Markdown: before},
		After:      revision.Side{Selector: "current", Markdown: after},
		Placements: []revision.Placement{{ThreadID: "thread-9", Quote: "HIDDEN QUOTE"}},
	}
	c.Hunks, c.Inline = revision.Changes(before, after)
	c.Touched = revision.TouchedSections(before, after, c.Inline)
	out, doc := roundPageFor(t, Round{
		Handle: "jo", Baseline: "available", GeneratedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC),
		Comparison: &c, Work: []WorkGroup{{
			ThreadID: "thread-9", Status: "open", Items: []WorkItem{{
				Kind: "awaiting_verification", MessageID: "message-1", AddressID: "evidence-2", SuggestionID: "proposal-3",
			}},
		}},
	})
	for _, secret := range []string{"/private/author", "HIDDEN QUOTE", "doc-1"} {
		if strings.Contains(out, secret) {
			t.Errorf("report discloses %q", secret)
		}
	}
	for _, want := range []string{"thread-9", "message-1", "evidence-2", "proposal-3", "awaiting_verification", "not verified", "entry-7", "2026-12-18T09:00:00Z", "Change 1 · changed"} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	ids, links := map[string]bool{}, []string{}
	var scripts, external int
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "script" {
			scripts++
		}
		for _, a := range n.Attr {
			switch {
			case a.Key == "id":
				ids[a.Val] = true
			case a.Key == "href" && strings.HasPrefix(a.Val, "#"):
				links = append(links, a.Val[1:])
			case a.Key == "href" || a.Key == "src":
				external++
			}
		}
	}
	for _, l := range links {
		if !ids[l] {
			t.Errorf("dangling link #%s", l)
		}
	}
	if !ids["b1"] || !ids["a1"] || scripts != 1 || external != 0 {
		t.Fatalf("anchors %v, %d scripts, %d external", ids, scripts, external)
	}
}

func TestRoundWorkGroups(t *testing.T) {
	// A thread ID can dwarf all the messages it owns. Its contribution to
	// the report must not scale with the number of messages.
	threadID := strings.Repeat("long-id", 1024)
	items := make([]WorkItem, 128)
	for i := range items {
		items[i] = WorkItem{Kind: "needs_response", MessageID: "reply-" + strconv.Itoa(i)}
	}
	r := Round{Baseline: "missing", Work: []WorkGroup{{ThreadID: threadID, Status: "open", Items: items}}}
	var page bytes.Buffer
	if err := renderRound(&page, r); err != nil {
		t.Fatal(err)
	}
	if count := bytes.Count(page.Bytes(), []byte(threadID)); count != 1 {
		t.Errorf("thread ID repeated %d times (%d-byte page)", count, page.Len())
	}
	remaining := page.Bytes()
	for _, item := range items {
		_, tail, found := bytes.Cut(remaining, []byte("<code>"+item.MessageID+"</code>"))
		if !found {
			t.Fatalf("missing or misordered %s", item.MessageID)
		}
		remaining = tail
	}
}

func TestRoundReportMissingBaseline(t *testing.T) {
	out, _ := roundPageFor(t, Round{Handle: "jo", Baseline: "missing", Current: revision.Side{Markdown: []byte("# Now\n")}})
	if !strings.Contains(out, "Nothing to compare against yet") || strings.Contains(out, `id="before"`) || !strings.Contains(out, "No outstanding work") {
		t.Fatal("missing baseline report")
	}
}

func TestWriteRoundExclusive(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "round.html")
	if err := os.WriteFile(dest, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteRound(dest, Round{Baseline: "missing"}); err == nil {
		t.Fatal("replaced an existing file")
	}
	if data, _ := os.ReadFile(dest); string(data) != "keep" {
		t.Fatal("existing file changed")
	}
	if err := WriteRound(filepath.Join(dir, "round.txt"), Round{}); err == nil {
		t.Fatal("accepted non-HTML output")
	}
}
