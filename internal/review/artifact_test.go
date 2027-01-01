package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/technical"
)

// Stored evidence must remain usable without the original image or document.
const regionSource = "# Plan\r\n\r\n<!-- id: sketch -->\r\n![Prototype](private.svg)\r\n"

func regionEvidence() (anchor.Anchor, artifact.Target) {
	image := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="40" height="20"/></svg>`)
	a := anchor.Anchor{Revision: digest([]byte(regionSource)), Start: strings.Index(regionSource, "!["), Quote: "![Prototype](private.svg)"}
	return a, artifact.Target{
		Kind: "region", Artifact: artifact.Ref{Kind: "image", Key: "id:sketch"},
		Image: artifact.Image{Path: "private.svg", SHA256: strings.TrimPrefix(digest(image), "sha256:")},
		Rect:  artifact.Rect{Width: 5000, Height: 5000},
	}
}

func regionReview(t *testing.T) File {
	t.Helper()
	a, target := regionEvidence()
	f := NewFile()
	if _, err := f.AddTarget(a, target, "Ada", "private comment"); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestArtifactPassageActions(t *testing.T) {
	f := regionReview(t)
	th := &f.Threads[0]
	a := th.Anchor
	localChange(t, &f, "unhighlight", f.Controls(th, Access{})[0], "")
	before := storedDiscussion(t, f)
	if _, err := th.Selection([]byte(regionSource), a.Revision); err == nil {
		t.Fatal("used a verified image reference as a text selection")
	}
	if _, err := th.Suggest(a, "Ada", ""); err == nil {
		t.Fatal("accepted deletion of the image syntax via its region")
	}
	if _, err := f.Request(th, a, "Ada", "lee", "Review?"); err == nil {
		t.Fatal("requested a source decision on a region")
	}
	if err := f.Reattach(th, a); err == nil || !bytes.Equal(before, storedDiscussion(t, f)) {
		t.Fatal("text action changed an unmarked artifact discussion")
	}
	// The same exact bytes are eligible for all of these as a text thread.
	text, err := f.Add(a, "Ada", "Discuss the syntax")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := text.Selection([]byte(regionSource), a.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := text.Suggest(selection, "Ada", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Request(text, selection, "Ada", "lee", "Review?"); err != nil {
		t.Fatal(err)
	}
	if err := f.Reattach(text, selection); err != nil {
		t.Fatal(err)
	}
	f = reloadDiscussion(t, f)
	if !f.Threads[1].Target.IsZero() || f.Threads[0].Target.IsZero() || !f.Threads[0].Unhighlighted {
		t.Fatal("text and artifact selections interfered")
	}
}

func TestArtifactRecoveryAndGuards(t *testing.T) {
	f := regionReview(t)
	th := &f.Threads[0]
	owner := Access{Role: "commenter", Name: "Ada", Key: []byte("server credential")}
	f.Stamp(th, owner)
	original := f.Controls(th, owner)
	other := *th
	other.Target.Rect.X = 5000
	if err := other.ValidateTarget(); err != nil {
		t.Fatal(err)
	}
	foreign := f.Controls(&other, owner)
	if _, err := f.Manage("delete-thread", th.ID, foreign[0].Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("accepted a guard for the other half of the image: %v", err)
	}
	if !original[1].Manage || foreign[1].Manage || f.Controls(th, Access{Role: "commenter", Name: "Ada"})[1].Manage {
		t.Fatal("ownership proof did not bind the account and immutable selection")
	}
	if _, err := f.Manage("edit", original[1].ID, original[1].Guard, "", "private correction", owner); err != nil {
		t.Fatal(err)
	}
	if err := th.Assign("team"); err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("agent.lee", "private reply"); err != nil {
		t.Fatal(err)
	}
	f.Stamp(th, Access{Agent: true})
	th.SetResolved(true)
	localChange(t, &f, "unhighlight", f.Controls(th, Access{})[0], "")
	localChange(t, &f, "delete", f.Controls(th, Access{})[1], "")
	th.SetResolved(false)
	before := reloadDiscussion(t, f)
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	f = reloadDiscussion(t, f)
	trash := f.Trash(Access{})[0]
	public, err := json.Marshal([]any{f.Threads, trash, Inbox(f.Threads, "team")})
	if err != nil {
		t.Fatal(err)
	}
	private := []string{"private", "Prototype", "sketch", "region", other.Target.Image.SHA256}
	requireAbsent(t, public, private...)
	shared := f.SharingCopy()
	th = localChange(t, &f, "undo", trash, "")
	if !reflect.DeepEqual(*th, before.Threads[0]) || !th.Unhighlighted || !th.Messages[0].Deleted || !th.Messages[1].Agent {
		t.Fatal("restore changed the region, its removed mark, withdrawal or reply")
	}
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	trash = f.Trash(Access{})[0]
	localChange(t, &f, "purge", trash, "")
	for _, redacted := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, redacted), private...)
		redacted = reloadDiscussion(t, redacted)
		if redacted.Version != 5 || len(redacted.Trash(Access{})) != 0 || !redacted.Threads[0].Hidden() {
			t.Fatal("retired discussion retained recovery content or lost v5")
		}
		if _, err := redacted.Manage("undo", trash.ID, trash.Guard, trash.Undo, "", Access{}); !errors.Is(err, ErrStale) {
			t.Fatalf("retired discussion was recoverable: %v", err)
		}
	}
}

func TestInvalidArtifactEvidence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		corrupt func(*File, *Thread)
	}{
		{"old version", func(f *File, _ *Thread) { f.Version = 3 }},
		{"quote", func(_ *File, th *Thread) { th.OriginalQuote = "other" }},
		{"text context", func(_ *File, th *Thread) { th.Anchor = modelSelection(t, th.OriginalQuote) }},
		{"missing opener", func(_ *File, th *Thread) { th.Messages = []Message{} }},
		{"bad image", func(_ *File, th *Thread) { th.Target.Image.SHA256 = "private" }},
		{"bad region", func(_ *File, th *Thread) { th.Target.Rect.X = 5001 }},
		{"proposal", func(_ *File, th *Thread) {
			th.Suggestions = []Suggestion{{ID: "proposal", Author: "Lee", CreatedAt: th.CreatedAt, Anchor: th.Anchor, Status: "rejected"}}
		}},
		{"request", func(_ *File, th *Thread) {
			a := th.Anchor
			th.Messages[0].Request = &ReviewRequest{To: "lee", Revision: a.Revision, Start: a.Start, Quote: a.Quote}
		}},
		{"reattachment", func(f *File, th *Thread) {
			h := f.ensureHistory(th.ID)
			h.Origin = threadOrigin(*th)
			mark := markDigest(*th)
			f.record(h, step{Op: "reattach", Before: mark, After: mark})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, hidden := range []bool{false, true} {
				f := regionReview(t)
				th := &f.Threads[0]
				tc.corrupt(&f, th)
				if hidden {
					// Commit to the malformed copy so an invalid snapshot hash
					// alone cannot explain a rejection.
					if err := f.manageThread(th, "delete-thread", ""); err != nil {
						t.Fatal(err)
					}
				}
				data, err := json.Marshal(f)
				if err != nil {
					t.Fatal(err)
				}
				if f.Validate() == nil {
					t.Fatalf("accepted inconsistent artifact state (hidden=%t)", hidden)
				}
				if _, err := DecodeShared(data); err == nil || strings.Contains(err.Error(), "private") {
					t.Fatalf("accepted or disclosed invalid selection (hidden=%t): %v", hidden, err)
				}
			}
		})
	}
}

const richFence = "```math\r\nx^2\r\ny+1\r\n```"

func technicalReviewEvidence(t *testing.T, doc document.Snapshot) (whole, member artifact.Target, a anchor.Anchor) {
	t.Helper()
	idx := artifact.Build(doc.Path, doc.Markdown, nil)
	for _, e := range idx.Entries() {
		if e.Format != technical.Math {
			continue
		}
		for _, m := range e.Elements {
			if m.Kind == technical.Equation && !m.Target.IsZero() && string(doc.Markdown[m.Start:m.End]) == "x^2" {
				a, err := idx.Select(m.Target, doc.Revision())
				if err != nil {
					t.Fatal(err)
				}
				return e.Target, m.Target, a
			}
		}
	}
	t.Fatal("missing equation selection")
	return
}

func TestHTMLArtifactVersionRetainsOriginalEvidence(t *testing.T) {
	const quote = `<figure data-doct-artifact="wire"><figcaption>Sketch</figcaption></figure>`
	const prefix = "<p>Préface</p>\r\n"
	doc := document.Snapshot{Path: "guide.html", Markdown: []byte(prefix + quote)}
	target := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "html-figure", Key: "id:wire"}}
	a, err := artifact.Build(doc.Path, doc.Markdown, nil).Select(target, doc.Revision())
	if err != nil {
		t.Fatal(err)
	}
	f := NewFile()
	th, err := f.AddTarget(a, target, "Ada", "This figure")
	if err != nil || f.Version != 10 {
		t.Fatalf("whole HTML artifact requires version 10: %d, %v", f.Version, err)
	}
	id := th.ID
	checkOlder := func() {
		t.Helper()
		old := f
		old.Version = 9
		wire, err := json.Marshal(old)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeShared(wire); err == nil || !strings.Contains(err.Error(), "requires version 10") {
			t.Fatalf("older format did not refuse HTML artifact evidence: %v", err)
		}
	}
	checkOlder()
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	checkOlder()

	saved := reloadDiscussion(t, f)
	if err := saved.ValidateSource(doc.Path, doc.Markdown); err != nil {
		t.Fatal(err)
	}
	o := saved.history(id).Saved
	if o == nil || o.Target != target || o.Anchor.Start != len(prefix) || o.OriginalQuote != quote || o.Anchor.Quote != quote {
		t.Fatalf("lost the original HTML selection in recovery history: %+v", o)
	}
	o.Anchor.Start--
	if err := saved.ValidateSource(doc.Path, doc.Markdown); err == nil {
		t.Fatal("accepted an offset that disagrees with the original source")
	}
}

func TestTechnicalSelectionUpgradesOnlyOnWriteAndSurvivesPurge(t *testing.T) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(richFence)}
	f := NewFile()
	whole, member, a := technicalReviewEvidence(t, doc)
	old := anchor.Anchor{Revision: doc.Revision(), Quote: richFence}
	if _, err := f.AddTarget(old, whole, "Ada", "Whole fence"); err != nil || f.Version != 5 {
		t.Fatalf("rich preview changed whole-code storage: version %d, %v", f.Version, err)
	}
	base := reloadDiscussion(t, f)
	bad := a
	bad.Quote = "y+1"
	if _, err := f.AddTarget(bad, member, "Ada", "Wrong equation"); err == nil || f.Version != 5 || len(f.Threads) != 1 {
		t.Fatalf("invalid quote changed the review: version %d, %v", f.Version, err)
	}
	th, err := f.AddTarget(a, member, "Ada", "Private equation feedback")
	if err != nil || f.Version != 9 {
		t.Fatalf("rich member storage: version %d, %v", f.Version, err)
	}
	id := th.ID
	valid := reloadDiscussion(t, f)
	if err := valid.ValidateSource(doc.Path, doc.Markdown); err != nil || valid.Threads[0].Anchor != old || valid.Threads[1].Anchor != a {
		t.Fatalf("original whole or member anchor changed: %v", err)
	}

	checkOlder := func(f File) {
		t.Helper()
		data := storedDiscussion(t, f)
		for _, version := range []string{"5", "8"} {
			wire := bytes.Replace(data, []byte(`"version": 9`), []byte(`"version": `+version), 1)
			if bytes.Equal(wire, data) {
				t.Fatal("did not rewrite the version")
			}
			if _, err := DecodeShared(wire); err == nil || !strings.Contains(err.Error(), "version 9") {
				t.Fatalf("version %s accepted technical evidence or failed for another reason: %v", version, err)
			}
		}
	}
	checkOlder(f)
	valid.Threads[1].Anchor.Start++
	if err := valid.ValidateSource(doc.Path, doc.Markdown); err == nil {
		t.Fatal("full source accepted a forged member offset")
	}

	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	checkOlder(f)
	retained := reloadDiscussion(t, f)
	saved := retained.history(id).Saved
	saved.Anchor.Start++
	if err := retained.ValidateSource(doc.Path, doc.Markdown); err == nil {
		t.Fatal("full source accepted a forged retained member offset")
	}

	trash := f.Trash(Access{})[0]
	localChange(t, &f, "purge", trash, "")
	purged := reloadDiscussion(t, f)
	merged, _ := mergeBothWays(t, base, base, purged, false)
	if purged.Version != 9 || merged.Version != 9 || !merged.Threads[1].Hidden() || len(merged.Trash(Access{})) != 0 {
		t.Fatal("retiring or merging a technical discussion lost its version or restored its evidence")
	}
}

func TestTechnicalBatchKeepsVersionEightAnswersValid(t *testing.T) {
	f := NewFile()
	doc, vote := batchVote(f.DocumentID)
	doc.Markdown = append(doc.Markdown, "\r\n\r\n"+richFence...)
	vote.Revision = doc.Revision()
	answerReceipt, write, err := f.Submit(doc, vote, preambleSection)
	if err != nil || !write || f.Version != 8 {
		t.Fatalf("rich preview changed answer storage: version %d, %v", f.Version, err)
	}
	_, member, a := technicalReviewEvidence(t, doc)
	send := vote
	send.SubmissionID += "-math"
	send.Comments = []DraftComment{{Start: a.Start, Quote: "y+1", Target: member, Body: "Check the exponent"}}
	rejectBatch(t, &f, doc, send, ErrInvalidSubmission)
	send.Comments[0].Quote = a.Quote
	memberReceipt, write, err := f.Submit(doc, send, preambleSection)
	if err != nil || !write || f.Version != 9 {
		t.Fatalf("member submission did not upgrade: version %d, %v", f.Version, err)
	}
	f = reloadDiscussion(t, f)
	if err := f.ValidateSource(doc.Path, doc.Markdown); err != nil {
		t.Fatal(err)
	}
	th, err := f.Find(memberReceipt.ThreadIDs[0])
	if err != nil || th.Anchor != a || th.Target != member {
		t.Fatalf("member publication did not preserve the original evidence: %v", err)
	}
	for i, req := range []Submission{vote, send} {
		got, wrote, err := f.Submit(doc, req, preambleSection)
		want := []Receipt{answerReceipt, memberReceipt}[i]
		if err != nil || wrote || !reflect.DeepEqual(got, want) {
			t.Fatalf("version 9 lost an existing receipt: %+v (write: %v, err: %v)", got, wrote, err)
		}
	}
}

func TestStrictArtifactHistory(t *testing.T) {
	f := regionReview(t)
	th := &f.Threads[0]
	localChange(t, &f, "unhighlight", f.Controls(th, Access{})[0], "")
	changed := reloadDiscussion(t, f)
	changed.Threads[0].Target.Rect.X++
	if changed.Validate() == nil {
		t.Fatal("substituted a valid region under the original mark history")
	}
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"target":{`, `"target":null,"target":{`},
		{`"kind":"region"`, `"kind":"unknown"`},
		{`"rect":{`, `"element":"","rect":{`},
		{`"x":0,`, ``},
		{`"y":0`, `"y":null`},
		{`"x":0`, `"x":0,"x":0`},
		{`"sha256":`, `"private":true,"sha256":`},
	} {
		bad := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, err := DecodeShared(bad); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("malformed saved target accepted or leaked: %q: %v", change[1], err)
		}
	}
	h := &f.History[0]
	h.Saved.Target.Rect.X++
	deletion := h.last()
	deletion.Snapshot = stateDigest(h.Saved)
	h.Steps = h.Steps[:len(h.Steps)-1]
	f.record(h, deletion)
	if f.Validate() == nil {
		t.Fatal("rewriting just the deletion snapshot allowed retargeting")
	}
}
