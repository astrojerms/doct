package insight_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func view(source string) session.View {
	doc := document.Snapshot{Markdown: []byte(source)}
	return session.View{Path: "plan.md", Markdown: source, Revision: doc.Revision(), Threads: []session.Thread{}}
}

func changes(t *testing.T, v session.View, since string) insight.Delta {
	t.Helper()
	d, err := insight.Changes(v, since)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestChangedSections(t *testing.T) {
	const lead = "pre\r\n"
	const parent = "# Parent\nunchanged parent\n"
	const child = "### Child\nnew text\n"
	const tail = "# Last\nunchanged last\n"
	initial := changes(t, view(lead+parent+"### Child\nold\n"+tail), "")
	if len(initial.Sections) != 4 || initial.Sections[0].ID != "preamble" || initial.Sections[1].Markdown != parent {
		t.Fatalf("snapshot: %+v", initial.Sections)
	}
	v := view(lead + parent + child + tail)
	d := changes(t, v, initial.Cursor)
	if len(d.Sections) != 1 || d.Sections[0].Markdown != child || d.Sections[0].Start != len(lead+parent) ||
		d.Sections[0].End != len(lead+parent+child) || len(d.RemovedSections) != 0 || d.Cursor == initial.Cursor {
		t.Fatalf("child edit included unrelated changes or missed the new range: %+v", d)
	}
	d = changes(t, view(tail+parent+"# Added\n"), d.Cursor)
	if len(d.Sections) != 1 || d.Sections[0].Markdown != "# Added\n" ||
		!slices.Equal(d.RemovedSections, []string{"preamble", initial.Sections[2].ID}) ||
		!slices.Equal(d.SectionOrder, []string{initial.Sections[3].ID, initial.Sections[1].ID, d.Sections[0].ID}) {
		t.Fatalf("reordered, removed and inserted sections: %+v", d)
	}
}

func TestLineEndingOnlyChange(t *testing.T) {
	const parent = "# Parent\r"
	const child = "## Child\rbody"
	const tail = "# Last\r"
	before := changes(t, view(parent+child+"\r"+tail), "")
	after := changes(t, view(parent+child+"\n"+tail), before.Cursor)
	if len(after.Sections) != 1 || after.Sections[0].Markdown != child+"\n" ||
		after.Sections[0].Start != len(parent) || len(after.RemovedSections) != 0 {
		t.Fatalf("line ending edit: %+v", after)
	}
}

func TestUnheadedChanges(t *testing.T) {
	start := changes(t, view(""), "")
	if len(start.Sections) != 0 || len(insight.Outline("plain")) != 0 {
		t.Fatal("unexpected heading or empty section")
	}
	for _, text := range []string{"plain", "plain\r\n", "\t"} {
		start = changes(t, view(text), start.Cursor)
		if len(start.Sections) != 1 || start.Sections[0].Level != 0 || start.Sections[0].Markdown != text {
			t.Fatalf("unheaded source change: %+v", start.Sections)
		}
	}
	end := changes(t, view(""), start.Cursor)
	if !slices.Equal(end.RemovedSections, []string{"preamble"}) || len(end.Sections) != 0 {
		t.Fatalf("emptied document: %+v", end)
	}
}

func TestThreadChanges(t *testing.T) {
	v := view("# Text\nbody")
	v.DocumentID = "doc"
	v.Threads = []session.Thread{
		{Thread: review.Thread{ID: "one", Status: "open"}},
		{Thread: review.Thread{ID: "two", Status: "resolved"}},
	}
	d := changes(t, v, "")
	if len(d.Threads) != 2 || d.Threads[1].Status != "resolved" {
		t.Fatalf("initial discussions: %+v", d.Threads)
	}
	thread := &v.Threads[0]
	for _, edit := range []func(){
		func() { thread.Assignee = "agent" },
		func() { thread.Messages = append(thread.Messages, review.Message{Body: "reply"}) },
		func() { thread.Suggestions = []review.Suggestion{{Status: "pending", Replacement: "new"}} },
		func() { thread.Suggestions[0].Status = "rejected" },
		func() { thread.Status = "resolved" },
		func() { thread.Location = anchor.Location{State: "detached"} },
	} {
		edit()
		d = changes(t, v, d.Cursor)
		if len(d.Threads) != 1 || d.Threads[0].ID != "one" || len(d.Sections)+len(d.RemovedThreads) != 0 {
			t.Fatalf("discussion change: %+v", d)
		}
	}
	v.Threads[0], v.Threads[1] = v.Threads[1], v.Threads[0]
	d = changes(t, v, d.Cursor)
	if len(d.Threads) != 0 || !slices.Equal(d.ThreadOrder, []string{"two", "one"}) {
		t.Fatalf("discussion reorder: %+v", d)
	}
	v.Threads[0] = session.Thread{Thread: review.Thread{ID: "three"}}
	d = changes(t, v, d.Cursor)
	if len(d.Threads) != 1 || d.Threads[0].ID != "three" || !slices.Equal(d.RemovedThreads, []string{"two"}) {
		t.Fatalf("discussion addition/removal: %+v", d)
	}
}

func TestPortableCursor(t *testing.T) {
	v := view("# Private heading\nprivate text\n")
	v.Threads = []session.Thread{{Thread: review.Thread{ID: "one", Messages: []review.Message{{Body: "private message"}}}}}
	c := changes(t, v, "").Cursor
	if c == "" {
		t.Fatal("missing cursor")
	}
	v.Path = "moved.md"
	d := changes(t, v, c)
	data, err := json.Marshal(d)
	if err != nil || d.Cursor != c || len(d.Sections)+len(d.Threads)+len(d.RemovedSections)+len(d.RemovedThreads) != 0 ||
		strings.Contains(string(data), "private") {
		t.Fatalf("unchanged view: %s, %v", data, err)
	}
	v.DocumentID = "new review"
	if changes(t, v, c).Cursor == c {
		t.Error("review identity change invisible")
	}
	mid := len(c) / 2
	for _, invalid := range []string{" ", "not-a-cursor", c[:mid], c + "\n", c + "A", "x" + c[1:], c[:mid] + string(c[mid]^1) + c[mid+1:]} {
		if _, err := insight.Changes(v, invalid); err == nil {
			t.Errorf("accepted damaged cursor %q", invalid)
		}
	}
}
