package tui

import "testing"

func assignedHighlights(t *testing.T) *model {
	t.Helper()
	m := localModel(t, "First. Second.")
	for _, keys := range []string{"vH", "$vH"} {
		deliver(t, m, runes(keys))
		enterField(t, m, "=Ada")
	}
	return m
}

func TestInboxSelectionOnRestart(t *testing.T) {
	v := assignedHighlights(t).view
	v.Instance = "first"
	for _, change := range []string{"same review", "missing thread", "different review"} {
		t.Run(change, func(t *testing.T) {
			m := newModel(t.Context(), "http://localhost", "Ada")
			m.streaming = true
			deliver(t, m, snapshotMsg{view: v})
			if m.current() == nil || m.current().ID != v.Threads[0].ID {
				t.Fatal("first connection did not show the first thread")
			}
			enterField(t, m, "in")
			next := v
			next.Instance = "second"
			switch change {
			case "missing thread":
				next.Threads = v.Threads[:1]
			case "different review":
				next.DocumentID = "other"
			}
			deliver(t, m, snapshotMsg{view: next})
			if change == "same review" {
				if m.current() == nil || m.current().ID != v.Threads[1].ID {
					t.Fatalf("restart moved inbox selection: %s", m.View())
				}
				return
			}
			deliver(t, m, runes("C"))
			if _, cmd := m.Update(runes("-")); cmd != nil || m.current() != nil {
				t.Fatalf("unassign inherited a target: %s", m.View())
			}
		})
	}
}

func TestLocalProfileReplacementRequiresSelection(t *testing.T) {
	privateHome(t)
	m := profileModel(t, assignedHighlights(t).target, "Ada")
	enterField(t, m, "in")
	// Replace the private profile without changing any review or thread ID.
	privateHome(t)
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("C"))
	if _, cmd := m.Update(runes("-")); cmd != nil || m.current() != nil {
		t.Fatalf("new profile inherited an assignment target: %s", m.View())
	}
	enterField(t, m, "in")
	deliver(t, m, runes("-"))
	if m.view.Threads[0].Assignee != "Ada" || m.view.Threads[1].Assignee != "" {
		t.Fatal("deliberate reselection did not unassign only the chosen thread")
	}
}

func TestRestartDropsRequestFocus(t *testing.T) {
	v := twoRequests(t).view
	v.Instance = "first"
	m := newModel(t.Context(), "http://localhost", "Ada")
	m.streaming = true
	deliver(t, m, snapshotMsg{view: v})
	enterField(t, m, "Sn")
	v.Instance = "second"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("Cm"))
	if m.panel != nil || m.current() != nil {
		t.Fatal("restart silently armed a request")
	}
}
