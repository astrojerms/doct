package review

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

var evidenceSource = []byte("Review café here.")

func offsets(start, end int) AddressLink { return AddressLink{Start: &start, End: &end} }

// A v3 discussion with a comment, a request, its answer and two proposals,
// plus a second discussion with its own proposal.
func evidenceFixture(t *testing.T) (File, string) {
	t.Helper()
	f := mergeExample(t)
	mergeQuestion(&f, "ask", 3)
	mergeAnswer(&f, "answer", "ask", "complete")
	other, err := f.Add(modelSelection(t, "café"), "Bo", "elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Suggest(other.Anchor, "Bo", "tea"); err != nil {
		t.Fatal(err)
	}
	return reloadDiscussion(t, f), f.Threads[1].Suggestions[0].ID
}

func TestAddressEvidenceIsExplicitAndInert(t *testing.T) {
	f, foreign := evidenceFixture(t)
	rev := digest(evidenceSource)
	before := mergeSnapshot(t, f)
	for name, bad := range map[string]struct {
		author, body, message, revision string
		agent                           bool
		link                            AddressLink
		resolved                        bool
	}{
		"blank body":         {author: "Ada", body: " \n", message: "first", revision: rev},
		"missing target":     {author: "Ada", body: "done", message: "", revision: rev},
		"unknown target":     {author: "Ada", body: "done", message: "nope", revision: rev},
		"other thread":       {author: "Ada", body: "done", message: f.Threads[1].Messages[0].ID, revision: rev},
		"response":           {author: "Ada", body: "done", message: "answer", revision: rev},
		"both links":         {author: "Ada", body: "done", message: "first", revision: rev, link: AddressLink{SuggestionID: "one", Start: new(int), End: new(int)}},
		"one endpoint":       {author: "Ada", body: "done", message: "first", revision: rev, link: AddressLink{Start: new(int)}},
		"reversed":           {author: "Ada", body: "done", message: "first", revision: rev, link: offsets(5, 2)},
		"negative":           {author: "Ada", body: "done", message: "first", revision: rev, link: offsets(-1, 2)},
		"outside source":     {author: "Ada", body: "done", message: "first", revision: rev, link: offsets(0, len(evidenceSource)+1)},
		"split character":    {author: "Ada", body: "done", message: "first", revision: rev, link: offsets(len("Review caf")+1, len("Review café"))},
		"foreign suggestion": {author: "Ada", body: "done", message: "first", revision: rev, link: AddressLink{SuggestionID: foreign}},
		"invalid revision":   {author: "Ada", body: "done", message: "first", revision: "abc"},
		"agent display name": {author: "Ada Lovelace", body: "done", message: "first", revision: rev, agent: true},
		"resolved thread":    {author: "Ada", body: "done", message: "first", revision: rev, resolved: true},
	} {
		t.Run(name, func(t *testing.T) {
			g := mergeSnapshot(t, f)
			th := &g.Threads[0]
			if bad.resolved {
				th.SetResolved(true)
				before := mergeSnapshot(t, g)
				if _, err := g.Address(th, bad.author, bad.agent, bad.body, bad.message, bad.revision, bad.link, evidenceSource); err == nil || !reflect.DeepEqual(g, before) {
					t.Fatalf("addressed a resolved thread: %v", err)
				}
				return
			}
			if _, err := g.Address(th, bad.author, bad.agent, bad.body, bad.message, bad.revision, bad.link, evidenceSource); err == nil {
				t.Fatal("accepted invalid address evidence")
			}
			if !reflect.DeepEqual(g, before) {
				t.Fatal("failed address changed the review or its version")
			}
		})
	}

	th := &f.Threads[0]
	guard := f.Project(Access{}).ThreadGuard(th)
	fix, err := f.Address(th, "bot", true, "Rewrote it", "first", rev, AddressLink{SuggestionID: "one"}, evidenceSource)
	if err != nil {
		t.Fatal(err)
	}
	fixID := fix.ID
	start, end := len("Review "), len("Review café")
	edit, err := f.Address(th, "Lee", false, "Edited by hand", "ask", rev, offsets(start, end), evidenceSource)
	if err != nil {
		t.Fatal(err)
	}
	editID := edit.ID
	if _, err := f.Address(th, "Lee", false, "again", fixID, rev, AddressLink{}, evidenceSource); err == nil {
		t.Fatal("addressed another address")
	}
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	fix, edit = &th.Messages[3], &th.Messages[4]
	want := Address{MessageID: "first", FeedbackDigest: msgDigest(th.Messages[0]), Revision: rev, SuggestionID: "one"}
	if f.Version != 7 || fix.ID != fixID || !fix.Agent || fix.Author != "bot" || !sameAddress(fix.Address, &want) ||
		edit.ID != editID || edit.Agent || *edit.Address.Start != start || *edit.Address.End != end || edit.Address.MessageID != "ask" {
		t.Fatalf("stored wrong evidence: v%d %+v %+v", f.Version, fix, edit)
	}
	if th.Status != "open" || th.Assignee != "sam" || th.Suggestions[0].Status != "pending" || guard == f.Project(Access{}).ThreadGuard(th) {
		t.Fatal("address resolved, reassigned, decided or kept the guard")
	}
	if got := th.AddressedBy(); !reflect.DeepEqual(got, map[string][]string{"first": {fixID}, "one": {fixID}, "ask": {editID}}) {
		t.Fatalf("addressed_by: %v", got)
	}
	if states := th.AddressStates(rev); states[fixID] != AddressCurrent || states[editID] != AddressCurrent || states[th.Messages[0].ID] != "" {
		t.Fatal("fresh evidence is not current")
	}
	later := digest([]byte("Review tea here."))
	if states := th.AddressStates(later); states[fixID] != AddressCurrent || states[editID] != AddressStale {
		t.Fatal("a range on an earlier revision must be stale; a proposal link is not")
	}

	// Evidence is immutable and never transfers to a corrected message.
	for _, c := range f.Controls(th, Access{})[1:] {
		if (c.ID == fixID || c.ID == editID) && (c.Manage || c.Undo != "" || c.Purge) {
			t.Fatal("offered an action on address evidence")
		}
		if c.ID == fixID {
			if _, err := f.Manage("delete", c.ID, c.Guard, "", "", Access{}); !errors.Is(err, ErrDenied) {
				t.Fatalf("withdrew address evidence: %v", err)
			}
		}
	}
	mergeAction(t, &f, "edit", "first", "corrected")
	if th.AddressStates(rev)[fixID] != AddressStale {
		t.Fatal("evidence survived a corrected target")
	}
	correction, err := f.Address(th, "Lee", false, "Checked again", "first", rev, AddressLink{}, evidenceSource)
	if err != nil {
		t.Fatal(err)
	}
	if states := th.AddressStates(rev); states[fixID] != AddressStale || states[correction.ID] != AddressCurrent {
		t.Fatalf("reports before and after a correction shared a state: %v", states)
	}
	mergeAction(t, &f, "delete", "first", "")
	if states := th.AddressStates(rev); states[fixID] != AddressUnavailable || states[correction.ID] != AddressUnavailable {
		t.Fatal("evidence for a withdrawn target is available")
	}
	if _, err := f.Address(th, "Ada", false, "again", "first", rev, AddressLink{}, evidenceSource); !errors.Is(err, ErrStale) {
		t.Fatalf("addressed withdrawn feedback: %v", err)
	}
	reloadDiscussion(t, f)
}

func TestAddressArtifactDiscussion(t *testing.T) {
	f := regionReview(t)
	th := &f.Threads[0]
	if _, err := f.Address(th, "Ada", false, "Redrew the box", th.Messages[0].ID, digest([]byte(regionSource)), AddressLink{}, []byte(regionSource)); err != nil {
		t.Fatal(err)
	}
	f = reloadDiscussion(t, f)
	if f.Version != 7 || f.Threads[0].ValidateTarget() != nil {
		t.Fatal("address on an artifact discussion did not upgrade or changed its target")
	}
}

// Only the first address or recorded applied revision upgrades a review.
func TestEvidenceUpgradesOnlyOnFirstUse(t *testing.T) {
	f, _ := evidenceFixture(t)
	if err := f.Threads[0].Suggestions[1].Reject(); err != nil {
		t.Fatal(err)
	}
	if err := f.Threads[0].Reply("Ada", "ordinary"); err != nil {
		t.Fatal(err)
	}
	if f = reloadDiscussion(t, f); f.Version != 3 {
		t.Fatalf("ordinary activity upgraded to v%d", f.Version)
	}
	s := &f.Threads[0].Suggestions[0]
	s.Status, s.AppliedRevision = "accepted", digest([]byte("Review cafe here."))
	if _, err := encodeReview(&f); err == nil {
		t.Fatal("stored an applied revision below version 7")
	}
	f.Version = 7
	reloadDiscussion(t, f)
}

func evidenceReview(t *testing.T) File {
	t.Helper()
	f, _ := evidenceFixture(t)
	rev := digest(evidenceSource)
	th := &f.Threads[0]
	if _, err := f.Address(th, "Lee", false, "Fixed", "first", rev, AddressLink{SuggestionID: "one"}, evidenceSource); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Address(th, "Lee", false, "Edited", "ask", rev, offsets(0, 2), evidenceSource); err != nil {
		t.Fatal(err)
	}
	th.Suggestions[0].Status, th.Suggestions[0].AppliedRevision = "accepted", digest([]byte("Review cafe here."))
	return reloadDiscussion(t, f)
}

func TestValidateAddressAndAppliedEvidence(t *testing.T) {
	for name, forge := range map[string]func(*File){
		"below v7":             func(f *File) { f.Version = 6 },
		"targets itself":       func(f *File) { f.Threads[0].Messages[3].Address.MessageID = f.Threads[0].Messages[3].ID },
		"targets later":        func(f *File) { f.Threads[0].Messages[3].Address.MessageID = f.Threads[0].Messages[4].ID },
		"targets response":     func(f *File) { f.Threads[0].Messages[3].Address.MessageID = "answer" },
		"targets address":      func(f *File) { f.Threads[0].Messages[4].Address.MessageID = f.Threads[0].Messages[3].ID },
		"targets other thread": func(f *File) { f.Threads[0].Messages[3].Address.MessageID = f.Threads[1].Messages[0].ID },
		"missing digest":       func(f *File) { f.Threads[0].Messages[3].Address.FeedbackDigest = "" },
		"invalid revision":     func(f *File) { f.Threads[0].Messages[3].Address.Revision = "r1" },
		"foreign suggestion":   func(f *File) { f.Threads[0].Messages[3].Address.SuggestionID = f.Threads[1].Suggestions[0].ID },
		"one endpoint":         func(f *File) { f.Threads[0].Messages[4].Address.End = nil },
		"reversed range":       func(f *File) { *f.Threads[0].Messages[4].Address.Start = 3 },
		"both links":           func(f *File) { f.Threads[0].Messages[4].Address.SuggestionID = "one" },
		"typed twice": func(f *File) {
			f.Threads[0].Messages[3].Response = &ReviewResponse{RequestID: "ask", Outcome: "complete"}
		},
		"blank body":        func(f *File) { f.Threads[0].Messages[3].Body = " " },
		"applied pending":   func(f *File) { f.Threads[0].Suggestions[0].Status = "pending" },
		"applied rejected":  func(f *File) { f.Threads[0].Suggestions[0].Status = "rejected" },
		"applied malformed": func(f *File) { f.Threads[0].Suggestions[0].AppliedRevision = "sha256:x" },
	} {
		t.Run(name, func(t *testing.T) {
			f := evidenceReview(t)
			forge(&f)
			if _, err := encodeReview(&f); err == nil {
				t.Fatal("accepted forged evidence")
			}
		})
	}
	data := string(storedDiscussion(t, evidenceReview(t)))
	for name, edit := range map[string][2]string{
		"empty applied revision": {`"status": "accepted",`, `"status": "accepted", "applied_revision": "",`},
		"empty suggestion link":  {`"suggestion_id": "one"`, `"suggestion_id": ""`},
		"unknown address field":  {`"suggestion_id": "one"`, `"suggestion_id": "one", "verified": true`},
	} {
		forged := strings.Replace(data, edit[0], edit[1], 1)
		if forged == data {
			t.Fatalf("%s: fixture does not contain %q", name, edit[0])
		}
		if _, err := Decode([]byte(forged)); err == nil {
			t.Fatalf("%s: decoded forged review", name)
		}
	}
}

// Purge keeps message identities, decisions and applied revisions.
func TestPurgeKeepsAppliedDecision(t *testing.T) {
	f := evidenceReview(t)
	f.Threads[0].Suggestions[1].Status = "rejected"
	f = reloadDiscussion(t, f)
	mergeAction(t, &f, "delete-thread", "topic", "")
	mergeAction(t, &f, "purge", "topic", "")
	f = reloadDiscussion(t, f)
	h := f.history("topic")
	if f.Version != 7 || len(h.Retired) != 7 || h.Retired[5].Decision != "accepted" || h.Retired[5].AppliedRevision != digest([]byte("Review cafe here.")) || h.Retired[6].AppliedRevision != "" {
		t.Fatalf("purge lost a decision or applied revision: %+v", h.Retired)
	}
	for _, r := range h.Retired[3:5] {
		if r.Origin != r.Current {
			t.Fatal("retired address is not immutable evidence")
		}
	}
	f.Threads = f.Threads[:1]
	f.Version = 6
	if _, err := encodeReview(&f); err == nil {
		t.Fatal("kept a retired applied revision below version 7")
	}
}

func TestMergeAddressAndDecisionAsOneRecord(t *testing.T) {
	base, _ := evidenceFixture(t)
	rev := digest(evidenceSource)
	applied := digest([]byte("Review cafe here."))
	report, decide := mergeSnapshot(t, base), mergeSnapshot(t, base)
	if _, err := report.Address(&report.Threads[0], "bot", true, "Proposed a fix", "first", rev, AddressLink{SuggestionID: "one"}, evidenceSource); err != nil {
		t.Fatal(err)
	}
	s := &decide.Threads[0].Suggestions[0]
	s.Status, s.AppliedRevision, decide.Version = "accepted", applied, 7
	got, _ := mergeBothWays(t, base, report, decide, false)
	th := got.Threads[0]
	if got.Version != 7 || len(th.Messages) != 4 || th.Messages[3].Address == nil || th.Suggestions[0].Status != "accepted" ||
		th.Suggestions[0].AppliedRevision != applied || th.Suggestions[0].Anchor != base.Threads[0].Suggestions[0].Anchor {
		t.Fatalf("merge lost the address or the applied decision: %+v", th)
	}

	accepted := mergeSnapshot(t, base)
	accepted.Threads[0].Suggestions[0].Status = "accepted" // legacy result unknown
	for name, sides := range map[string]struct {
		base        File
		left, right func(*File)
	}{
		"different applied revisions": {base, func(f *File) {
			f.Threads[0].Suggestions[0].Status, f.Threads[0].Suggestions[0].AppliedRevision, f.Version = "accepted", applied, 7
		}, func(f *File) {
			f.Threads[0].Suggestions[0].Status, f.Threads[0].Suggestions[0].AppliedRevision, f.Version = "accepted", rev, 7
		}},
		"legacy and applied acceptance": {base, func(f *File) {
			f.Threads[0].Suggestions[0].Status, f.Threads[0].Suggestions[0].AppliedRevision, f.Version = "accepted", applied, 7
		}, func(f *File) { f.Threads[0].Suggestions[0].Status = "accepted" }},
		"backfilled applied revision": {accepted, func(f *File) {
			f.Threads[0].Suggestions[0].AppliedRevision, f.Version = applied, 7
		}, func(*File) {}},
		"rewritten address": {got, func(f *File) { f.Threads[0].Messages[3].Address.Revision = applied },
			func(f *File) { f.Threads[0].Messages[3].Address.Revision = applied }},
		"stripped applied revision": {got, func(f *File) { f.Threads[0].Suggestions[0].AppliedRevision = "" }, func(*File) {}},
		"dropped address":           {got, func(f *File) { f.Threads[0].Messages = f.Threads[0].Messages[:3] }, func(*File) {}},
	} {
		t.Run(name, func(t *testing.T) {
			left, right := mergeSnapshot(t, sides.base), mergeSnapshot(t, sides.base)
			sides.left(&left)
			sides.right(&right)
			mergeBothWays(t, sides.base, left, right, true)
		})
	}

	// A deletion cannot conceal a rewritten decision.
	root := mergeSnapshot(t, got)
	root.Threads[0].Suggestions[1].Status = "rejected"
	root = mergeSnapshot(t, root)
	hidden, rewritten := mergeSnapshot(t, root), mergeSnapshot(t, root)
	mergeAction(t, &hidden, "delete-thread", "topic", "")
	rewritten.Threads[0].Suggestions[0].AppliedRevision = rev
	mergeBothWays(t, root, hidden, rewritten, true)
}

func TestSyncPreservesHubEvidenceAndRefusesOfflineEvidence(t *testing.T) {
	base, _ := evidenceFixture(t)
	rev := digest(evidenceSource)
	applied := digest([]byte("Review cafe here."))
	work := base.SharingCopy()
	work.Threads[0].Messages = append(work.Threads[0].Messages, mergeReply("offline", 6))
	hub := mergeSnapshot(t, base)
	if _, err := hub.Address(&hub.Threads[0], "bot", true, "Proposed a fix", "first", rev, AddressLink{SuggestionID: "one"}, evidenceSource); err != nil {
		t.Fatal(err)
	}
	s := &hub.Threads[0].Suggestions[0]
	s.Status, s.AppliedRevision = "accepted", applied
	got := syncOK(t, base, work, hub, false)
	th := got.Shared.Threads[0]
	if got.Shared.Version != 7 || len(th.Messages) != 5 || th.Messages[3].ID != "offline" || th.Messages[4].Address == nil ||
		th.Suggestions[0].AppliedRevision != applied {
		t.Fatalf("sync lost hub evidence or downgraded the hub: %+v", got.Shared)
	}
	for name, change := range map[string]func(*File){
		"address": func(f *File) {
			if _, err := f.Address(&f.Threads[0], "Ada", false, "offline fix", "first", rev, AddressLink{}, evidenceSource); err != nil {
				t.Fatal(err)
			}
		},
		"acceptance": func(f *File) {
			f.Threads[0].Suggestions[1].Status, f.Threads[0].Suggestions[1].AppliedRevision, f.Version = "accepted", applied, 7
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := mergeSnapshot(t, work)
			change(&bad)
			syncBlocked(t, base, bad, hub)
		})
	}
	bad := mergeSnapshot(t, work)
	if _, err := bad.Address(&bad.Threads[0], "Ada", false, "offline fix", "first", rev, AddressLink{}, evidenceSource); err != nil {
		t.Fatal(err)
	}
	if _, err := syncAttempt(t, base, bad, hub, false); err == nil || !strings.Contains(err.Error(), "address evidence") {
		t.Fatalf("unexplained offline address refusal: %v", err)
	}
	// Rewriting the hub's applied revision offline is also refused.
	rewritten := mergeSnapshot(t, got.Shared)
	rewritten.Threads[0].Suggestions[0].AppliedRevision = rev
	syncBlocked(t, got.Shared, rewritten, got.Shared)
}
