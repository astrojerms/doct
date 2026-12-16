package tui

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

const dispatch = "```mermaid\nflowchart LR\n%% id: dispatch\nA[Run] --> B[Run] --> C\n```\n"

func chooseMember(t *testing.T, m *model, kind, prefix string) artifact.Target {
	t.Helper()
	deliver(t, m, runes("Y"))
	for _, member := range m.view.Artifacts[0].Elements {
		deliver(t, m, runes("n"))
		if member.Kind == kind && strings.HasPrefix(member.Key, prefix) {
			if !strings.Contains(m.View(), "Target: "+kind+" "+prefix) {
				t.Fatal(m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if d := m.draft; d == nil || d.Target != member.Target || d.Start != nil || d.Quote != "" || d.Revision != m.view.Revision || d.ExpectedDocumentID == nil || *d.ExpectedDocumentID != m.view.DocumentID {
				t.Fatalf("wrong immediate selection: %+v", d)
			}
			return member.Target
		}
	}
	t.Fatalf("missing %s %s", kind, prefix)
	return artifact.Target{}
}

func TestArtifactSelectionDistinctFromPassage(t *testing.T) {
	m := localModel(t, dispatch)
	enterField(t, m, ":targets")
	if screen := m.View(); !strings.Contains(screen, "Target: artifact") || !strings.Contains(screen, "id:dispatch") || !strings.Contains(screen, "A[Run] --> B[Run]") {
		t.Fatal(screen)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	enterField(t, m, "Whole drawing")
	if th := m.current(); th == nil || th.Target.Kind != "artifact" || th.Anchor.Quote != strings.TrimSpace(dispatch) {
		t.Fatal(m.View())
	}
	b := chooseMember(t, m, "node", "B")
	enterField(t, m, "Second run")
	edge := chooseMember(t, m, "edge", "B->C")
	enterField(t, m, "Last step")
	for _, key := range []string{"Q", "+"} {
		deliver(t, m, runes(key))
		if m.draft != nil || !strings.Contains(m.View(), "text discussion") {
			t.Fatalf("offered text action %s on a typed thread: %s", key, m.View())
		}
	}
	enterField(t, m, "=Kai")
	deliver(t, m, runes("x"))
	if th := m.current(); th.Status != "resolved" || th.Target != edge || th.Assignee != "Kai" {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("x"))
	enterField(t, m, "tgjjj0v$cLiteral")
	threads := m.view.Threads
	if len(threads) != 4 || threads[1].Target != b || threads[2].Target != edge || !threads[3].Target.IsZero() {
		t.Fatalf("conflated discussions: %+v", threads)
	}
	for _, th := range threads[1:] {
		if th.Anchor.Quote != "A[Run] --> B[Run] --> C" || th.Anchor.Start != strings.Index(dispatch, "A[Run]") {
			t.Fatalf("wrong evidence: %+v", th)
		}
	}
}

func TestFollowArtifactThroughMoveAmbiguityAndRemoval(t *testing.T) {
	m := localModel(t, dispatch)
	target := chooseMember(t, m, "node", "B")
	enterField(t, m, "Can we retry?")
	id, anchor := m.current().ID, m.current().Anchor
	deliver(t, m, tea.WindowSizeMsg{Width: 37, Height: 13})
	deliver(t, m, runes("]"))
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(m.target, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		deliver(t, m, connectionMsg{true})
	}
	const changed = "B[Longer label] --> C"
	current := "# Today\n\n" + strings.Replace(dispatch, "A[Run] --> B[Run] --> C", "A[Run] --> B\n"+changed, 1)
	write(current)
	deliver(t, m, tea.WindowSizeMsg{Width: 126, Height: 24})
	start := strings.Index(current, changed)
	if m.activeSpan() != (span{start, start + len(changed)}) || !m.rows[m.cursor.row].drawing || !strings.Contains(m.View(), changed) {
		t.Fatalf("did not follow changed drawing: %s", m.View())
	}
	deliver(t, m, runes("t"))
	if !m.raw || cell(m.rows, m.cursor).Start != start || m.current().Target != target {
		t.Fatalf("did not reveal changed statement: %s", m.View())
	}
	deliver(t, m, runes("t"))
	deliver(t, m, runes("m"))
	for _, marker := range []string{"Target: node B", "Artifact: flowchart id:dispatch", "Current: attached", "Current revision " + m.view.Revision, "# Today", changed, "Original revision " + anchor.Revision, anchor.Quote} {
		if !strings.Contains(m.View(), marker) {
			t.Fatalf("missing %q: %s", marker, m.View())
		}
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	for _, tc := range []struct{ state, source string }{
		{"ambiguous", current + "\n" + dispatch},
		{"detached", "```text\n" + anchor.Quote + "\n```\n"},
	} {
		write(tc.source)
		deliver(t, m, runes("]"))
		if th := m.current(); th.ID != id || th.Location.State != tc.state || th.Location.Reason == "" || th.Target != target || m.activeSpan() != (span{}) || len(m.highlights.merged) != 0 || !strings.Contains(m.View(), th.Location.Reason) || !strings.Contains(m.View(), anchor.Quote) {
			t.Fatalf("borrowed a position or lost original evidence: %s", m.View())
		}
		enterField(t, m, "rStill here: "+tc.state)
	}
	if th := m.current(); th.ID != id || len(th.Messages) != 3 || th.Messages[2].Body != "Still here: detached" || th.Anchor != anchor {
		t.Fatal(m.View())
	}
	write(current)
	deliver(t, m, runes("U"))
	deliver(t, m, runes("y"))
	write(dispatch)
	if th := m.current(); th.Target != target || th.Location.State != "attached" || !th.Unhighlighted || m.activeSpan() != (span{}) {
		t.Fatalf("refresh restored a suppressed mark: %s", m.View())
	}
}

func TestArtifactStaleIntentAndSeparateReselection(t *testing.T) {
	m := localModel(t, dispatch)
	enter, esc := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, runes("Yn"))
	if err := os.WriteFile(m.target, []byte("# New\n\n"+dispatch), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, enter)
	if m.draft != nil || !strings.Contains(m.View(), "Targets stale") {
		t.Fatal(m.View())
	}
	deliver(t, m, esc)
	target := chooseMember(t, m, "node", "B")
	deliver(t, m, runes("Keep this"))
	if err := os.WriteFile(m.target, []byte(dispatch), 0600); err != nil {
		t.Fatal(err)
	}
	// A save racing the watcher must still fail without initializing a review.
	deliver(t, m, enter)
	if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) || !strings.Contains(m.View(), "Draft stale") {
		t.Fatalf("stale write: %v, %s", err, m.View())
	}
	deliver(t, m, esc)
	deliver(t, m, runes("tvc"))
	if m.draft == nil || m.draft.Body != "" {
		t.Fatalf("typed work leaked into a text selection: %s", m.View())
	}
	deliver(t, m, esc)
	chooseMember(t, m, "node", "B")
	deliver(t, m, enter)
	if th := m.current(); th == nil || th.Target != target || th.Messages[0].Body != "Keep this" {
		t.Fatal(m.View())
	}
}

func TestTypedDraftCannotAdoptFirstReviewGuard(t *testing.T) {
	m := localModel(t, dispatch)
	chooseMember(t, m, "node", "B")
	deliver(t, m, runes("Before initialization"))
	if _, err := session.LocalApply(m.target, session.Action{Op: "init"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if d := m.draft; d == nil || !d.stale || *d.ExpectedDocumentID != "" || d.Body != "Before initialization" || len(m.view.Threads) != 0 {
		t.Fatalf("draft silently rebound to first review: %s", m.View())
	}
}

func TestUnavailableTargetsCannotBecomeWholeOrTextComments(t *testing.T) {
	m := localModel(t, dispatch+"\n"+dispatch+"\n![Panel](missing.png)")
	enterField(t, m, "Y")
	if m.draft != nil || !strings.Contains(m.View(), "ambiguous") {
		t.Fatal(m.View())
	}
	enterField(t, m, "pR5000,0,5000,5000")
	if m.draft != nil || !strings.Contains(m.View(), "Region unavailable") {
		t.Fatal(m.View())
	}
	if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unavailable selection initialized review: %v", err)
	}
}

func TestRegionDraftRequiresTheSameGrant(t *testing.T) {
	privateHome(t)
	path := localModel(t, "![Panel](panel.svg)\n").target
	if _, err := session.LocalApply(path, session.Action{Op: "init"}); err != nil {
		t.Fatal(err)
	}
	open := func(width string) *model {
		t.Helper()
		m := newModel(t.Context(), path, "Ada")
		m.persist = true
		if width != "" {
			img, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="` + width + `" height="40"><rect width="40" height="40"/></svg>`))
			if err != nil {
				t.Fatal(err)
			}
			m.images = asset.Set{"panel.svg": img}
		}
		deliver(t, m, connectionMsg{true})
		return m
	}
	for _, coords := range []string{"0,0,5000,10000", "5000,0,5000,10000"} {
		m := open("80")
		deliver(t, m, runes("YR"))
		for _, bad := range []string{"1,0,10000,10000", "0,0,0,1", "0.1,0,5,5", "-1,0,5,5", "1,2,3,4" + strings.Repeat(" ", 80) + "x"} {
			enterField(t, m, bad)
			if m.draft != nil || !strings.Contains(m.View(), "Invalid region") {
				t.Fatalf("accepted %q: %s", bad, m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
		}
		enterField(t, m, coords)
		deliver(t, m, runes("Check "+coords))
		if m.draft == nil || !strings.Contains(m.View(), "Target: region "+coords) {
			t.Fatal(m.View())
		}
	}
	for _, width := range []string{"", "81"} {
		m := open(width)
		deliver(t, m, runes("B"))
		if !strings.Contains(m.View(), "No saved drafts") || m.picker != nil {
			t.Fatalf("unverified evidence offered as current: %s", m.View())
		}
	}
	m := open("80")
	deliver(t, m, runes("B"))
	if len(m.saved) != 2 || !strings.Contains(m.View(), "Target: region") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("r"))
	if m.draft == nil || len(m.view.Threads) != 0 {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	th := m.current()
	if th == nil || th.Target.Kind != "region" || th.Location.State != "attached" || th.Messages[0].Body != "Check "+strings.TrimPrefix(artifactTargetLabel(th.Target), "Target: region ") {
		t.Fatalf("recovery mismatched region and body: %s", m.View())
	}
	m = open("80")
	deliver(t, m, runes("B"))
	if len(m.saved) != 1 || m.saved[0].Target == th.Target || m.saved[0].Body == th.Messages[0].Body {
		t.Fatalf("posting one rectangle lost the other: %s", m.View())
	}
	for _, width := range []string{"", "81"} {
		if got := open(width).current(); got.Location.State != "detached" || got.Target != th.Target || got.Location.Reason == "" {
			t.Fatalf("unverified region projected as current: %+v", got)
		}
	}
}

func TestArtifactPickerAccessAndNarrowSafety(t *testing.T) {
	privateHome(t)
	v := localModel(t, dispatch).view
	v.Artifacts[0].Description = "界\x1b[2J\u009b\u202eunsafe"
	v.Instance = "server"
	styles := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, role := range []string{"reader", "commenter"} {
		m := newModel(t.Context(), "https://localhost", "Not the actor")
		m.persist, m.streaming = true, true
		v.Actor = &session.Actor{Name: "Ada", Role: role}
		deliver(t, m, snapshotMsg{view: v})
		deliver(t, m, runes("Y"))
		for _, width := range []int{1, 17, 60} {
			deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 10})
			view := styles.ReplaceAllString(m.View(), "")
			if strings.ContainsAny(view, "\x1b\u009b\u202e") || strings.Count(view, "\n") != 9 {
				t.Fatalf("unsafe picker: %q", view)
			}
			for line := range strings.SplitSeq(view, "\n") {
				if uniseg.StringWidth(line) > width {
					t.Fatalf("overflow: %q", line)
				}
			}
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if role == "reader" {
			if m.draft != nil || !strings.Contains(m.View(), "Read-only") || strings.Contains(m.View(), "Enter comment") {
				t.Fatal(m.View())
			}
		} else {
			deliver(t, m, runes("Secret"))
			if d := m.draft; d == nil || d.store != nil || d.Author != "" || d.Instance != v.Instance || d.Target != v.Artifacts[0].Target {
				t.Fatalf("protected draft lost binding: %+v", d)
			}
		}
		_, quit := m.Update(snapshotMsg{err: session.ErrAccess})
		requireQuit(t, quit)
		if m.View() != "" || m.targets != nil || m.draft != nil {
			t.Fatal("revoked session left review or draft visible")
		}
	}
}
