package exporthtml

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/session"
	"golang.org/x/net/html"
)

func readingCopy(t *testing.T, name string, discussions bool, grants ...string) []byte {
	t.Helper()
	if err := Export("plan.md", name, discussions, grants); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestExportFindsMovedTechnicalValueInCurrentPreview(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "plan.md"
	const fence = "<!-- id: chart -->\r\n~~~chart-csv\r\nid,label,value\r\n"
	const chosen = "serverB,Shared label,-2"
	const other = "serverA,Shared label,3"
	const closeFence = "\r\n~~~\r\n"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(fence + other + "\r\n" + chosen + closeFence)
	view, err := session.LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	target := view.Artifacts[0].Elements[1].Target
	_, err = session.LocalApply(path, session.Action{
		Op: "comment", Author: "Jo", Body: "Check the negative value", Target: target,
		Revision: view.Revision, ExpectedDocumentID: &view.DocumentID,
	})
	if err != nil {
		t.Fatal(err)
	}

	const prefix = "# Moved\r\n\r\n"
	write(prefix + fence + chosen + "\r\n" + other + closeFence)
	page := readingCopy(t, "technical.html", true)
	var member, card *html.Node
	for n := range parse(t, page).Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for _, a := range n.Attr {
			switch {
			case n.Data == "li" && a.Key == "data-element" && a.Val == "0":
				member = n
			case n.Data == "section" && a.Key == "class" && a.Val == "card":
				card = n
			}
		}
	}
	if member == nil || !strings.Contains(text(member), "Shared label: -2") || card == nil ||
		!strings.Contains(text(card), chosen) || strings.Contains(text(card), other) {
		t.Fatal("export lost the selected chart value or mixed its source with a neighboring row")
	}
	host := len(prefix) + strings.Index(fence, "~~~chart-csv")
	if !bytes.Contains(page, fmt.Appendf(nil, `data-kind="chart-value" data-parent="code" data-host="%d"`, host)) ||
		!bytes.Contains(page, []byte(`data-member="0"`)) {
		t.Fatal("export did not bind the discussion to the current preview member")
	}
}

func TestExportMovedAndUnplacedTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "plan.md"
	const flow = "```mermaid\nflowchart LR\n%% id: dispatch\nA[Run] --> B[Run]\n```\n"
	const code = "```go\nreturn done\n```\n"
	const secret = "```mermaid\nflowchart LR\n%% id: privateGraph\nPrivate[Hidden choice] --> Z\n```\n"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(flow + "\n" + code + "\n" + secret)
	view, err := session.LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(a session.Action) *session.Thread {
		t.Helper()
		if a.Op == "comment" {
			a.Revision = view.Revision
			a.ExpectedDocumentID = &view.DocumentID
		}
		result, err := session.LocalApply(path, a)
		if err != nil {
			t.Fatal(err)
		}
		view.DocumentID = result.DocumentID
		return result.Thread
	}
	comment := func(target artifact.Target, body string) *session.Thread {
		t.Helper()
		return apply(session.Action{Op: "comment", Author: "Jo", Target: target, Body: body})
	}
	var edge artifact.Target
	for _, member := range view.Artifacts[0].Elements {
		if member.Kind == "edge" {
			edge = member.Target
		}
	}
	const body = `Check </script><img src="https://invalid.test" onerror="unsafe()">`
	discussion := comment(edge, body)
	unmarked := comment(view.Artifacts[1].Target, "Kept without a mark")
	apply(session.Action{Op: "unhighlight", ID: unmarked.ID, Guard: unmarked.Controls[0].Guard})
	hidden := comment(view.Artifacts[2].Target, "Private comment")
	apply(session.Action{Op: "delete-thread", ID: hidden.ID, Guard: hidden.Controls[0].Guard})

	const moved = "```mermaid\nflowchart TD\n%% id: dispatch\nA[Start] --> B[Finish here]\n```\n"
	const prefix = "# Après\n\n" + code + "\n"
	for _, tc := range []struct{ name, diagrams, state string }{
		{"moved", moved, "attached"},
		{"duplicate", moved + "\n" + moved, "ambiguous"},
		{"missing", "A[Run] --> B[Run]\n", "detached"},
	} {
		write(prefix + tc.diagrams)
		current, err := session.LocalView(path)
		if err != nil {
			t.Fatal(err)
		}
		page := readingCopy(t, tc.name+".html", true)
		for _, private := range []string{"Private comment", "privateGraph", "Hidden choice", hidden.Target.Artifact.Key, view.DocumentID, discussion.ID, discussion.Controls[0].Guard, "<img src="} {
			if private != "" && bytes.Contains(page, []byte(private)) {
				t.Fatalf("%s: leaked private data or executable markup", tc.name)
			}
		}
		var cards []*html.Node
		for n := range parse(t, page).Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch n.Data {
			case "mark":
				t.Fatalf("%s: typed discussion painted a text passage", tc.name)
			case "section":
				cards = append(cards, n)
			}
		}
		if len(cards) != 2 || !strings.Contains(text(cards[1]), "Highlight removed") || !strings.Contains(text(cards[1]), "Kept without a mark") {
			t.Fatalf("%s: wrong visible discussions or lost suppressed mark", tc.name)
		}
		visible := text(cards[0])
		for _, want := range []string{body, edge.Artifact.Key, edge.Element, view.Revision, current.Revision, discussion.Anchor.Quote, tc.state} {
			if !strings.Contains(visible, want) {
				t.Errorf("%s: missing %q from %s", tc.name, want, visible)
			}
		}
		loc := current.Threads[0].Location
		if tc.state == "attached" {
			if loc.Start == nil || !strings.Contains(visible, fmt.Sprintf("Current bytes [%d, %d)", *loc.Start, *loc.End)) || !strings.Contains(visible, "B[Finish here]") {
				t.Fatalf("moved edge lacks current evidence: %s", visible)
			}
			if !bytes.Contains(page, fmt.Appendf(nil, `data-host="%d"`, len(prefix))) || bytes.Count(page, []byte(`class="jump"`)) != 1 {
				t.Fatal("expected only the moved diagram to be navigable")
			}
		} else if loc.Reason == "" || !strings.Contains(visible, loc.Reason) || strings.Contains(visible, "Current bytes") || bytes.Contains(page, []byte(`class="jump"`)) {
			t.Fatalf("%s: missing reason or guessed placement: %s", tc.name, visible)
		}
	}
	plain := readingCopy(t, "plain.html", false)
	for _, private := range []string{edge.Element, view.Revision, discussion.ID, "Kept without a mark", "unsafe()"} {
		if bytes.Contains(plain, []byte(private)) {
			t.Error("plain export disclosed a discussion")
		}
	}
}
