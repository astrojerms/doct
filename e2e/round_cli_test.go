//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Decode rounds as a CLI consumer, independent of the implementation's types.
type cliRoundRecord struct {
	ID, Kind string
	ThreadID string `json:"thread_id"`
}

type cliRoundSide struct{ Selector, Revision string }

type cliRound struct {
	Path, Revision, Handle, Guard string
	DocumentID                    string `json:"document_id"`
	HistoryDirectory              string `json:"history_directory"`
	PassFile                      string `json:"pass_file"`
	Baseline                      struct{ State, Reason, Entry, Revision string }
	Current                       cliRoundSide
	Comparison                    *struct {
		Before, After cliRoundSide
		Inline        []struct {
			Kind          string
			Before, After struct{ Start, End int }
			Coarse        bool
		}
		Touched struct {
			Before, After []struct {
				ID, Heading string
				Start       int
			}
		}
	}
	New, Changed []cliRoundRecord
	Work         []struct {
		ThreadID string `json:"thread_id"`
		Status   string
		Kinds    []string
		Items    []struct {
			Kind         string
			SuggestionID string `json:"suggestion_id"`
		}
	}
}

type cliMark struct {
	Path, Revision, Handle string
	Entry                  revisionEntry
	Checkpointed           bool
}

func (d draft) cliRound(t *testing.T, handle string) cliRound {
	t.Helper()
	out := d.ok(t, "round", path, "--as", handle, "--json")
	r := decode[cliRound](t, out)
	if r.Path != path || r.Handle != handle || r.Revision == "" || r.Guard == "" || r.Work == nil || r.Current.Revision != r.Revision {
		t.Fatalf("incomplete round: %s", out)
	}
	if (r.Comparison != nil) != (r.Baseline.State == "available") {
		t.Fatalf("comparison must exist exactly for an available baseline: %s", out)
	}
	if r.Baseline.State != "available" && len(r.New)+len(r.Changed) != 0 {
		t.Fatalf("records classified without a baseline: %s", out)
	}
	return r
}

func (d draft) cliMark(t *testing.T, handle, guard string) cliMark {
	t.Helper()
	m := decode[cliMark](t, d.ok(t, "round", path, "--as", handle, "--mark-reviewed", guard, "--json"))
	if m.Handle != handle || m.Entry.ID == "" || m.Entry.Revision != m.Revision {
		t.Fatalf("invalid mark: %+v", m)
	}
	return m
}

func (r cliRound) available(t *testing.T, entry revisionEntry) {
	t.Helper()
	b := r.Baseline
	if b.State != "available" || b.Entry != entry.ID || b.Revision != entry.Revision || r.Comparison.Before.Revision != entry.Revision || r.Comparison.After.Revision != r.Revision {
		t.Fatalf("want baseline %s at %s: %+v", entry.ID, entry.Revision, r)
	}
}

func cliRecordIDs(list []cliRoundRecord) []string {
	ids := []string{}
	for _, r := range list {
		ids = append(ids, r.ID)
	}
	return ids
}

func cliRoundsDir(t *testing.T) string {
	t.Helper()
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(config, "doct", "rounds")
}

func cliPassFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(cliRoundsDir(t))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".new") {
			files = append(files, filepath.Join(cliRoundsDir(t), e.Name()))
		}
	}
	return files
}

func TestRoundCLIFirstPassAndTwoReviewers(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Plan\n\nAlpha line.\n\n## Detail\n\nBeta line.\n")
	d.ok(t, "init", path)
	id := d.json(t, "comment", path, "--quote", "Alpha line.", "--body", "Why alpha?", "--json").Thread.ID
	pid := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "Alpha revised.", "--json")).Suggestion.ID

	first := d.cliRound(t, "Jo")
	if first.Baseline.State != "missing" || first.Baseline.Entry != "" || len(first.Work) != 1 || first.Work[0].ThreadID != id || !slices.Contains(first.Work[0].Kinds, "pending_decision") {
		t.Fatalf("first pass: %+v", first)
	}
	if h := d.revisions(t); len(h.Entries) != 0 {
		t.Fatalf("reading a round wrote history: %+v", h.Entries)
	}
	text := d.ok(t, "round", path, "--as", "Jo")
	for _, want := range []string{"Baseline: missing. Nothing to compare against yet", pid, "Nothing was marked", "--mark-reviewed " + first.Guard} {
		if !strings.Contains(text, want) {
			t.Fatalf("human first pass missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Source changes") {
		t.Fatalf("first pass reported every section as changed:\n%s", text)
	}
	d.check(t, true)

	jo := d.cliMark(t, "Jo", first.Guard)
	if !jo.Checkpointed || jo.Revision != first.Revision {
		t.Fatalf("first mark must checkpoint the inspected file: %+v", jo)
	}
	if other := d.cliRound(t, "jo"); other.Baseline.State != "missing" {
		t.Fatalf("handles are case-sensitive: %+v", other.Baseline)
	}

	d.edit(t, "# Plan\n\nAlpha line.\n\n## Detail\n\nBeta line, revised.\n")
	reply := d.json(t, "reply", path, id, "--author=sam", "--body=Alpha keeps it simple.", "--json").Thread.Messages[1].ID
	lee := d.cliMark(t, "Lee", d.cliRound(t, "Lee").Guard)
	if !lee.Checkpointed || lee.Entry.ID == jo.Entry.ID {
		t.Fatalf("Lee's pass must name its own entry: %+v", lee)
	}

	d.edit(t, "# Plan\n\nGamma line.\n\n## Detail\n\nBeta line, revised.\n")
	joRound, leeRound := d.cliRound(t, "Jo"), d.cliRound(t, "Lee")
	joRound.available(t, jo.Entry)
	leeRound.available(t, lee.Entry)
	if !slices.Contains(cliRecordIDs(joRound.New), reply) {
		t.Fatalf("Jo must see the reply made after Jo's pass: %+v", joRound.New)
	}
	if slices.Contains(cliRecordIDs(leeRound.New), reply) || slices.Contains(cliRecordIDs(leeRound.Changed), reply) {
		t.Fatalf("Lee already saw the reply: %+v %+v", leeRound.New, leeRound.Changed)
	}
	if len(joRound.Comparison.Inline) == 0 || len(joRound.Comparison.Touched.After) == 0 || len(leeRound.Comparison.Inline) == 0 {
		t.Fatalf("missing inline source changes: %+v / %+v", joRound.Comparison, leeRound.Comparison)
	}
	text = d.ok(t, "round", path, "--as", "Jo")
	for _, want := range []string{"Baseline: available. Your pass at entry " + jo.Entry.ID, "Touched sections after", "New since your pass", reply} {
		if !strings.Contains(text, want) {
			t.Fatalf("human round missing %q:\n%s", want, text)
		}
	}

	report := filepath.Join(d.dir, "round.html")
	d.ok(t, "round", path, "--as", "Jo", "--html", "-o", "round.html")
	page, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	exclude(t, string(page), joRound.Guard, "Alpha keeps it simple.", lee.Entry.ID, cliRoundsDir(t))
	d.reject(t, "round", path, "--as", "Jo", "--html", "-o", "round.html")
	if again, _ := os.ReadFile(report); string(again) != string(page) {
		t.Fatal("refused report replaced the existing file")
	}
}

func TestRoundCLIWithoutReview(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Plan\n\nAlpha line.\n")
	first := d.cliRound(t, "Jo")
	if first.DocumentID != "" || first.Baseline.State != "missing" || len(first.Work) != 0 || first.HistoryDirectory != "" || first.PassFile != "" {
		t.Fatalf("round without a review: %+v", first)
	}
	m := d.cliMark(t, "Jo", first.Guard)
	if !m.Checkpointed {
		t.Fatalf("first mark must checkpoint: %+v", m)
	}
	// Neither reading nor marking creates the review.
	d.check(t, false)
	marked := d.cliRound(t, "Jo")
	marked.available(t, m.Entry)
	if !filepath.IsAbs(marked.HistoryDirectory) || !filepath.IsAbs(marked.PassFile) || filepath.Dir(marked.PassFile) != cliRoundsDir(t) {
		t.Fatalf("local locations of a pass before init: %+v", marked)
	}
	if info, err := os.Stat(marked.HistoryDirectory); err != nil || !info.IsDir() {
		t.Fatalf("history directory: %v", err)
	}
	if info, err := os.Stat(marked.PassFile); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("pass file: %v", err)
	}

	// Every view the human round offers works without a review.
	d.edit(t, "# Plan\n\nAlpha line.\n\nBeta line.\n")
	text := d.ok(t, "round", path, "--as", "Jo")
	for _, want := range []string{
		"Full current document: doct read $'./draft notes.md'", "Both sides in full: doct round $'./draft notes.md' --as Jo --html -o NEW.html", "--mark-reviewed ",
		"Private history: " + marked.HistoryDirectory, "Your pass file: " + marked.PassFile, "This file has no review yet", "Note these locations first",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("human round without a review missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "doct show") || strings.Contains(text, "doct thread") {
		t.Fatalf("human round offers a view that needs a review:\n%s", text)
	}
	if got := d.ok(t, "read", path); got != d.source {
		t.Fatalf("offered full view: %q", got)
	}
	d.ok(t, "round", path, "--as", "Jo", "--html", "-o", "both.html")
	page, err := os.ReadFile(filepath.Join(d.dir, "both.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(d.dir, "both.html")); err != nil {
		t.Fatal(err)
	}
	exclude(t, string(page), marked.HistoryDirectory, marked.PassFile, filepath.Base(marked.PassFile))
	d.check(t, false)

	// Creating the review changes the binding: the old guard is stale and
	// the new review has no pass yet.
	inspected := d.cliRound(t, "Jo")
	id := d.json(t, "comment", path, "--quote", "Alpha line.", "--body", "Why alpha?", "--json").Thread.ID
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", inspected.Guard)
	reviewed := d.cliRound(t, "Jo")
	if reviewed.DocumentID == "" || reviewed.Baseline.State != "missing" || len(reviewed.Work) != 1 || reviewed.Work[0].ThreadID != id || reviewed.HistoryDirectory != "" || reviewed.PassFile != "" {
		t.Fatalf("round of the new review: %+v", reviewed)
	}
	// The earlier binding's plaintext stays where the round showed it.
	for _, kept := range []string{marked.HistoryDirectory, marked.PassFile} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("earlier binding's storage: %v", err)
		}
	}
	d.cliMark(t, "Jo", reviewed.Guard)
	d.check(t, true)
}

func TestRoundCLIStaleGuard(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Plan\n\nAlpha line.\n")
	id := d.json(t, "comment", path, "--quote", "Alpha line.", "--body", "Why alpha?", "--json").Thread.ID
	inspected := d.cliRound(t, "Jo")
	foreign := d.cliRound(t, "Lee").Guard

	// The reviewer's own reply, an external save and another handle's guard each refuse the mark.
	d.json(t, "reply", path, id, "--author=Jo", "--body=Answered.", "--json")
	stderr := d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", inspected.Guard)
	if !strings.Contains(stderr, "inspect again with: doct round") {
		t.Fatalf("stale guard must tell the reviewer to inspect again: %q", stderr)
	}
	fresh := d.cliRound(t, "Jo")
	d.edit(t, "# Plan\n\nAlpha line, edited.\n")
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", fresh.Guard)
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", foreign)
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", "not-a-guard")
	if h := d.revisions(t); len(h.Entries) != 0 {
		t.Fatalf("refused marks added history: %+v", h.Entries)
	}
	if r := d.cliRound(t, "Jo"); r.Baseline.State != "missing" {
		t.Fatalf("refused marks recorded a pass: %+v", r.Baseline)
	}

	current := d.cliRound(t, "Jo")
	m := d.cliMark(t, "Jo", current.Guard)
	// A guard is spent once the pass it covered has moved.
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", current.Guard)
	again := d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)
	if again.Checkpointed || again.Entry.ID != m.Entry.ID {
		t.Fatalf("an unchanged file must reuse its entry: %+v, first %+v", again, m)
	}
	if h := d.revisions(t); len(h.Entries) != 1 {
		t.Fatalf("marking twice must not add history: %+v", h.Entries)
	}
}

func TestRoundCLIInterruptedMark(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Plan\n\nAlpha line.\n")
	d.ok(t, "init", path)
	previous := d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)

	// Stopping after the checkpoint is published but before the pass is
	// replaced leaves an ordinary checkpoint and the previous pass.
	d.edit(t, "# Plan\n\nBeta line.\n")
	d.cliRound(t, "Jo")
	published := d.checkpoint(t)
	r := d.cliRound(t, "Jo")
	r.available(t, previous.Entry)
	retry := d.cliMark(t, "Jo", r.Guard)
	if retry.Checkpointed || retry.Entry.ID != published.ID {
		t.Fatalf("retry must reuse the published checkpoint: %+v, published %+v", retry, published)
	}

	// A mark checkpoints first and replaces the pass last. An obstacle at the
	// pass's temporary name stops the real binary between the two steps.
	files := cliPassFiles(t)
	if len(files) != 1 {
		t.Fatalf("want one pass file, got %v", files)
	}
	pass, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	d.edit(t, "# Plan\n\nGamma line.\n")
	inspected := d.cliRound(t, "Jo")
	before := d.revisions(t).Entries
	obstacle := files[0] + ".new"
	if err := os.Mkdir(obstacle, 0700); err != nil {
		t.Fatal(err)
	}
	stderr := d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", inspected.Guard)
	if !strings.Contains(stderr, "mark did not complete") || !strings.Contains(stderr, "previous pass still applies") || !strings.Contains(stderr, "inspect again with: doct round") {
		t.Fatalf("interrupted mark must say it did not complete: %q", stderr)
	}
	if err := os.Remove(obstacle); err != nil {
		t.Fatal(err)
	}
	after := d.revisions(t).Entries
	if len(after) != len(before)+1 || !reflect.DeepEqual(after[:len(before)], before) {
		t.Fatalf("interrupted mark must leave exactly one new checkpoint: before %+v, after %+v", before, after)
	}
	published = after[len(after)-1]
	if published.Kind != "checkpoint" || published.Revision != inspected.Revision {
		t.Fatalf("interrupted mark published %+v, want a checkpoint of %s", published, inspected.Revision)
	}
	if got, err := os.ReadFile(files[0]); err != nil || string(got) != string(pass) {
		t.Fatalf("interrupted mark changed the pass record: %v", err)
	}
	r = d.cliRound(t, "Jo")
	r.available(t, retry.Entry)
	if r.Guard == inspected.Guard {
		t.Fatal("the round after an interrupted mark must offer a fresh guard")
	}
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", inspected.Guard)
	m := d.cliMark(t, "Jo", r.Guard)
	if m.Checkpointed || m.Entry.ID != published.ID {
		t.Fatalf("retry must reuse the published checkpoint: %+v, published %+v", m, published)
	}
	if h := d.revisions(t).Entries; len(h) != len(after) {
		t.Fatalf("retry added history: %+v", h)
	}
	d.cliRound(t, "Jo").available(t, m.Entry)
}

func TestRoundCLIUnavailableAndMissingBaselines(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "# Plan\n\nAlpha line.\n")
	id := d.json(t, "comment", path, "--quote", "Alpha line.", "--body", "Why alpha?", "--json").Thread.ID
	jo := d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)

	// A pass naming an entry removed with its history is never substituted.
	if err := os.RemoveAll(d.revisions(t).Directory); err != nil {
		t.Fatal(err)
	}
	gone := d.cliRound(t, "Jo")
	if gone.Baseline.State != "unavailable" || gone.Baseline.Reason == "" || gone.Baseline.Entry != jo.Entry.ID || len(gone.Work) != 1 || gone.Work[0].ThreadID != id {
		t.Fatalf("removed history: %+v", gone)
	}
	if text := d.ok(t, "round", path, "--as", "Jo"); !strings.Contains(text, "Baseline: unavailable.") || !strings.Contains(text, "No other entry or reviewer's pass is used instead") || !strings.Contains(text, "--mark-reviewed "+gone.Guard) {
		t.Fatalf("human unavailable baseline:\n%s", text)
	}
	renewed := d.cliMark(t, "Jo", gone.Guard)
	if !renewed.Checkpointed {
		t.Fatalf("a fresh mark must record the current file again: %+v", renewed)
	}
	d.cliRound(t, "Jo").available(t, renewed.Entry)

	// A damaged pass is reported, never used or replaced.
	files := cliPassFiles(t)
	if len(files) != 1 {
		t.Fatalf("want one pass file, got %v", files)
	}
	damaged := []byte("{not a pass")
	if err := os.WriteFile(files[0], damaged, 0600); err != nil {
		t.Fatal(err)
	}
	broken := d.cliRound(t, "Jo")
	if broken.Baseline.State != "unavailable" || broken.Baseline.Reason == "" || broken.Baseline.Entry != "" || broken.PassFile != files[0] || broken.HistoryDirectory != d.revisions(t).Directory {
		t.Fatalf("damaged pass: %+v", broken)
	}
	// The local diagnostic names the one file to remove and offers no mark
	// that would be refused; a shareable report names no private storage.
	text := d.ok(t, "round", path, "--as", "Jo")
	if !strings.Contains(text, "Your pass file: "+files[0]) || strings.Contains(text, "--mark-reviewed") || !strings.Contains(text, "Marking is refused until you remove only your pass file shown above") {
		t.Fatalf("human damaged pass:\n%s", text)
	}
	d.ok(t, "round", path, "--as", "Jo", "--html", "-o", "damaged.html")
	page, err := os.ReadFile(filepath.Join(d.dir, "damaged.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(d.dir, "damaged.html")); err != nil {
		t.Fatal(err)
	}
	exclude(t, string(page), cliRoundsDir(t), filepath.Base(files[0]), broken.HistoryDirectory, broken.Guard)
	if !strings.Contains(string(page), "pass record can") {
		t.Fatal("report must still explain the unavailable baseline")
	}
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", broken.Guard)
	if got, _ := os.ReadFile(files[0]); string(got) != string(damaged) {
		t.Fatal("refused mark replaced the damaged pass")
	}
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	if r := d.cliRound(t, "Jo"); r.Baseline.State != "missing" {
		t.Fatalf("removing the pass must leave a missing baseline: %+v", r.Baseline)
	}
	d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)

	// A copy in another binding has no pass of its own.
	copied := draft{dir: localProjectDir(t)}
	for _, name := range []string{path, path + ".doct.json"} {
		data, err := os.ReadFile(filepath.Join(d.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(copied.dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r := copied.cliRound(t, "Jo"); r.Baseline.State != "missing" {
		t.Fatalf("copy must not inherit a pass: %+v", r.Baseline)
	}
}
