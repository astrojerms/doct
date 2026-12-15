package preferences

import (
	"fmt"
	"slices"
	"testing"
)

func TestWorkspacePersonalReferences(t *testing.T) {
	configPath(t)
	open := func(root, instance, author string) *Terminal {
		t.Helper()
		store, err := OpenWorkspace(root, instance, "", author)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	root := t.TempDir()
	a, b := open(root, "", "jo"), open(root, "", "jo")
	const thread = "#thread?document=plan&thread=A"
	const message = "#message?document=plan&thread=A&id=B"
	for _, edit := range []struct {
		store    *Terminal
		fragment string
		remove   bool
	}{{a, thread, false}, {b, message, false}, {a, thread, false}, {b, message, true}} {
		if _, err := edit.store.ChangeNavigation(edit.fragment, true, edit.remove); err != nil {
			t.Fatal(err)
		}
	}
	n, err := open(root, "", "jo").Navigation()
	if err != nil || !slices.Equal(n.Bookmarks, []string{thread}) {
		t.Fatalf("wrong references after concurrent sessions: %+v, %v", n, err)
	}
	for _, other := range []*Terminal{open(root, "", "sam"), open(t.TempDir(), "", "jo")} {
		if n, err := other.Navigation(); err != nil || len(n.Bookmarks) != 0 {
			t.Fatalf("cross-profile disclosure: %+v, %v", n, err)
		}
	}

	const origin = "http://localhost:7000"
	live := open(origin, "one", "jo")
	if _, err := live.ChangeNavigation("#document?document=plan", false, false); err != nil {
		t.Fatal(err)
	}
	for _, other := range []*Terminal{open(origin, "two", "jo"), open("http://localhost:7001", "one", "jo")} {
		if n, err := other.Navigation(); err != nil || len(n.Recent) != 0 {
			t.Fatalf("cross-server disclosure: %+v, %v", n, err)
		}
	}
}

func TestWorkspaceReferencesKeepDistinctMostRecent(t *testing.T) {
	var n Navigation
	for i := range 34 {
		f := fmt.Sprintf("#document?document=doc%d", i)
		n.Change(f, false, false)
		n.Change(f, true, false)
	}
	const revisit = "#document?document=doc20"
	n.Change(revisit, false, false)
	n.Change(revisit, true, false)
	for size, list := range map[int][]string{16: n.Recent, 32: n.Bookmarks} {
		if len(list) != size || list[0] != revisit || list[1] != "#document?document=doc33" ||
			list[size-1] != fmt.Sprintf("#document?document=doc%d", 34-size) || slices.Contains(list[1:], revisit) {
			t.Fatalf("wrong %d-item history: %v", size, list)
		}
	}
}
