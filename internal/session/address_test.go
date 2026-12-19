//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
)

func controlGuard(t *testing.T, th *Thread, id string) string {
	t.Helper()
	for _, c := range th.Controls {
		if c.ID == id {
			return c.Guard
		}
	}
	t.Fatalf("no control for %q", id)
	return ""
}

func TestAddressRolesGuardsAndWork(t *testing.T) {
	const source = "alpha beta\n"
	path := localDocument(t, source)
	local := review.Access{}
	r := contribute(t, path, Action{Op: "comment", Author: "lee", Quote: "beta", Body: "Why beta?"}, local)
	thread, comment := r.Thread.ID, r.Thread.Messages[0].ID
	assign := collaborationAction(r, "assign", thread)
	assign.Assignee = "lee"
	r = contribute(t, path, assign, local)
	staleGuard := r.Thread.Controls[0].Guard
	ask := collaborationAction(r, "request", thread)
	ask.Assignee, ask.Body, ask.Author = "sam", "Please check beta.", "lee"
	r = contribute(t, path, ask, local)
	request := r.Thread.Messages[1].ID
	agent := review.Access{Agent: true, Role: "proposer", Name: "jo", DocumentID: r.DocumentID}
	gamma := "gamma"
	suggest := collaborationAction(r, "suggest", thread)
	suggest.Replacement = &gamma
	r = contribute(t, path, suggest, agent)
	proposal := r.Thread.Suggestions[0].ID

	reviewPath := path + ".doct.json"
	before, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatal(err)
	}
	commenter := review.Access{Agent: true, Role: "commenter", Name: "jo", DocumentID: r.DocumentID}
	address := func(change func(*Action)) Action {
		a := collaborationAction(r, "address", thread)
		a.MessageID, a.SuggestionID, a.Body, a.Author = comment, proposal, "Proposed gamma.", "forged"
		if change != nil {
			change(&a)
		}
		return a
	}
	zero, five, past, other := 0, 5, len(source)+1, "other"
	for _, tc := range []struct {
		name   string
		action Action
		access review.Access
		want   error
	}{
		{"agent reader", address(nil), review.Access{Agent: true, Role: "reader", Name: "jo", DocumentID: r.DocumentID}, ErrDenied},
		{"human reader", address(nil), review.Access{Role: "reader", Name: "jo"}, ErrDenied},
		{"agent editor", address(nil), review.Access{Agent: true, Role: "editor", Name: "jo", DocumentID: r.DocumentID}, ErrDenied},
		{"no guard", address(func(a *Action) { a.Guard = "" }), commenter, ErrInvalid},
		{"no revision", address(func(a *Action) { a.Revision = "" }), commenter, ErrInvalid},
		{"no target", address(func(a *Action) { a.MessageID = "" }), commenter, ErrInvalid},
		{"blank body", address(func(a *Action) { a.Body = " \n" }), commenter, ErrInvalid},
		{"both links", address(func(a *Action) { a.Start, a.End = &zero, &five }), commenter, ErrInvalid},
		{"one endpoint", address(func(a *Action) { a.SuggestionID, a.Start = "", &zero }), commenter, ErrInvalid},
		{"reversed", address(func(a *Action) { a.SuggestionID, a.Start, a.End = "", &five, &zero }), commenter, ErrInvalid},
		{"outside source", address(func(a *Action) { a.SuggestionID, a.Start, a.End = "", &zero, &past }), commenter, ErrInvalid},
		{"not a message", address(func(a *Action) { a.MessageID = proposal }), commenter, ErrInvalid},
		{"foreign suggestion", address(func(a *Action) { a.SuggestionID = "elsewhere" }), commenter, ErrInvalid},
		{"stale guard", address(func(a *Action) { a.Guard = staleGuard }), commenter, ErrStale},
		{"stale revision", address(func(a *Action) { a.Revision = "sha256:" + strings.Repeat("0", 64) }), commenter, ErrStale},
		{"other review", address(func(a *Action) { a.ExpectedDocumentID = &other }), commenter, ErrStale},
		{"other grant", address(nil), review.Access{Agent: true, Role: "commenter", Name: "jo", DocumentID: other}, ErrAccess},
	} {
		if _, err := LocalApplyAs(path, tc.action, tc.access); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
		if after, _ := os.ReadFile(reviewPath); !bytes.Equal(after, before) {
			t.Fatalf("%s changed the review", tc.name)
		}
	}

	r = contribute(t, path, address(nil), commenter)
	m := r.Thread.Messages[len(r.Thread.Messages)-1]
	if m.Author != "jo" || !m.Agent || m.Address == nil || m.Address.MessageID != comment ||
		m.Address.SuggestionID != proposal || m.Address.Revision != r.Revision {
		t.Fatalf("address not attributed from access or not linked: %+v %+v", m, m.Address)
	}
	addressID := m.ID
	if r.Thread.Status != "open" || r.Thread.Assignee != "lee" || r.Thread.Suggestions[0].Status != "pending" {
		t.Fatalf("address decided or closed feedback: %+v", r.Thread.Thread)
	}
	if got, _ := os.ReadFile(path); string(got) != source {
		t.Fatalf("address edited the source: %q", got)
	}
	if !reflect.DeepEqual(r.Thread.AddressState, map[string]string{addressID: review.AddressCurrent}) ||
		!slices.Equal(r.Thread.AddressedBy[comment], []string{addressID}) || !slices.Equal(r.Thread.AddressedBy[proposal], []string{addressID}) {
		t.Fatalf("evidence not derivable both ways: %v %v", r.Thread.AddressState, r.Thread.AddressedBy)
	}

	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := Summary(v); len(s) != 1 || len(s[0].Outstanding) != 1 || s[0].Outstanding[0].RequestID != request || len(s[0].Pending) != 1 {
		t.Fatalf("address answered the request or decided the proposal: %+v", s)
	}
	want := []WorkItem{
		{Kind: WorkAwaitingVerification, MessageID: comment, AddressID: addressID, SuggestionID: proposal, Author: "jo", Agent: true, Revision: r.Revision},
		{Kind: WorkNeedsResponse, MessageID: request, RequestID: request, To: "sam", Author: "lee", Revision: r.Revision},
		{Kind: WorkPendingDecision, SuggestionID: proposal, Author: "jo", Agent: true, Revision: r.Revision, AddressedBy: []string{addressID}},
	}
	work := Work(v)
	if len(work) != 1 || !reflect.DeepEqual(work[0].Items, want) ||
		!slices.Equal(work[0].Kinds, []string{WorkNeedsResponse, WorkAwaitingVerification, WorkPendingDecision}) {
		t.Fatalf("work after address: %+v", work)
	}

	// A local human reports an external edit by exact range, explicitly from zero.
	ranged := collaborationAction(r, "address", thread)
	ranged.MessageID, ranged.Body, ranged.Author, ranged.Start, ranged.End = request, "Edited by hand.", "ann", &zero, &five
	r = contribute(t, path, ranged, local)
	rangeID := r.Thread.Messages[len(r.Thread.Messages)-1].ID
	if a := r.Thread.Messages[len(r.Thread.Messages)-1].Address; a == nil || a.Start == nil || *a.Start != 0 || *a.End != 5 ||
		r.Thread.AddressState[rangeID] != review.AddressCurrent {
		t.Fatalf("range evidence: %+v", r.Thread.Messages)
	}

	// Correcting the feedback makes its evidence stale, never transferred.
	edit := Action{Op: "edit", ID: comment, Guard: controlGuard(t, r.Thread, comment), Body: "Why beta, really?"}
	r = contribute(t, path, edit, local)
	if r.Thread.AddressState[addressID] != review.AddressStale {
		t.Fatalf("corrected feedback kept current evidence: %v", r.Thread.AddressState)
	}
	v, _ = LocalView(path)
	if items := Work(v)[0].Items; !reflect.DeepEqual(items[0], WorkItem{Kind: WorkNeedsResponse, MessageID: comment, Author: "lee"}) {
		t.Fatalf("corrected feedback still awaiting verification: %+v", items)
	}
	// A saved range on a previous revision becomes stale as well.
	if err := os.WriteFile(path, []byte(source+"more\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v, _ = LocalView(path)
	if v.Threads[0].AddressState[rangeID] != review.AddressStale {
		t.Fatalf("range on an earlier revision is still current: %v", v.Threads[0].AddressState)
	}
	withdraw := Action{Op: "delete", ID: comment, Guard: controlGuard(t, &v.Threads[0], comment)}
	r = contribute(t, path, withdraw, local)
	if r.Thread.AddressState[addressID] != review.AddressUnavailable {
		t.Fatalf("withdrawn feedback evidence: %v", r.Thread.AddressState)
	}

	resolve := Action{Op: "resolve", ID: thread}
	r = contribute(t, path, resolve, local)
	again := collaborationAction(r, "address", thread)
	again.MessageID, again.Body = request, "Again."
	if _, err := LocalApplyAs(path, again, local); err == nil {
		t.Fatal("addressed feedback on a resolved thread")
	}
}

func TestRequestAnotherRoundAfterAddress(t *testing.T) {
	path := localDocument(t, "alpha beta\n")
	local := review.Access{}
	r := contribute(t, path, Action{Op: "comment", Author: "lee", Quote: "beta", Body: "Is beta right?"}, local)
	thread, comment := r.Thread.ID, r.Thread.Messages[0].ID
	ask := collaborationAction(r, "request", thread)
	ask.Assignee, ask.Body, ask.Author = "sam", "Check beta.", "lee"
	r = contribute(t, path, ask, local)
	first, earlier := r.Thread.Messages[1].ID, r.Thread.Controls[0].Guard
	r = contribute(t, path, Action{Op: "complete", ID: first, Revision: r.Revision, Body: "Checked.", Author: "sam"}, local)
	agent := review.Access{Agent: true, Role: "commenter", Name: "jo", DocumentID: r.DocumentID}
	report := collaborationAction(r, "address", thread)
	report.MessageID, report.Body = comment, "Reworded beta."
	r = contribute(t, path, report, agent)
	addressID := r.Thread.Messages[len(r.Thread.Messages)-1].ID
	if err := os.WriteFile(path, []byte("alpha beta\nmore\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	// Neither the address nor the completion asked for another round.
	if s := Summary(v); len(s[0].Outstanding) != 0 || len(s[0].Stale) != 1 || s[0].Stale[0].RequestID != first {
		t.Fatalf("summary before a new request: %+v", s)
	}
	again := Action{Op: "request", ID: thread, Guard: v.Threads[0].Controls[0].Guard, Revision: v.Revision, Assignee: "sam", Body: "Check the new wording.", Author: "lee"}
	if _, err := LocalApplyAs(path, Action{Op: "request", ID: thread, Guard: earlier, Assignee: "sam", Body: "x", Author: "lee"}, local); !errors.Is(err, ErrStale) {
		t.Fatalf("request with an earlier guard: %v", err)
	}
	r = contribute(t, path, again, local)
	second := r.Thread.Messages[len(r.Thread.Messages)-1]
	if second.ID == first || second.Request == nil || second.Request.Revision != r.Revision {
		t.Fatalf("new round: %+v", second)
	}
	v, _ = LocalView(path)
	s := Summary(v)
	if len(s[0].Outstanding) != 1 || s[0].Outstanding[0].RequestID != second.ID || len(s[0].Stale) != 1 || s[0].Stale[0].RequestID != first ||
		v.Threads[0].AddressState[addressID] != review.AddressCurrent || v.Threads[0].Status != "open" {
		t.Fatalf("earlier round changed: %+v %v", s, v.Threads[0].AddressState)
	}
	// A detached discussion continues by reply, never by a request.
	if err := os.WriteFile(path, []byte("alpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v, _ = LocalView(path)
	detached := Action{Op: "request", ID: thread, Guard: v.Threads[0].Controls[0].Guard, Revision: v.Revision, Assignee: "sam", Body: "Again?", Author: "lee"}
	if _, err := LocalApplyAs(path, detached, local); err == nil {
		t.Fatal("requested a round on a detached discussion")
	}
	contribute(t, path, Action{Op: "reply", ID: thread, Author: "lee", Body: "Where did beta go?"}, local)
}

func TestAddressOfferedWhereReplyIs(t *testing.T) {
	for _, agent := range []bool{false, true} {
		for _, role := range []string{"", "open", "reader", "commenter", "proposer", "editor"} {
			for _, write := range []bool{false, true} {
				access := review.Access{Agent: agent, Role: role, Name: "jo", SourceWrite: write}
				if Allowed(access, "address") != Allowed(access, "reply") {
					t.Errorf("%+v: address and reply permissions differ", access)
				}
			}
		}
	}
	for _, op := range []string{"reply", "request", "complete", "suggest"} {
		a := Action{Op: op, ID: "t", MessageID: "m", Body: "x", Revision: "r", Guard: "g", Assignee: "sam"}
		if a.checkGuards() == nil {
			t.Errorf("%s accepted address evidence", op)
		}
	}
}
