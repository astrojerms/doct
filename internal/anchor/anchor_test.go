package anchor

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

// target records where the author put the original passage, not where a
// search happens to find the quote. -1 means the passage is gone. The last
// column is the safe outcome given only the anchor and the new snapshot.
var edits = []struct {
	name, before, after, quote string
	start, target              int
	want                       string
}{
	{"unchanged second copy", "é x x", "é x x", "x", 5, 5, "attached"},
	{"insert above", "Use **cache**.", "# IO\n\nUse **cache**.", "cache", 6, 12, "attached"},
	{"append below", "Use cache.", "Use cache.\n\nAlso batch writes.", "cache", 4, 4, "attached"},
	{"replace adjacent heading", "# IO\n\nUse cache here.", "# Storage\n\nUse cache here.", "cache", 10, 15, "attached"},
	{"edit both ends", "# IO\n\nUse cache.\n\nEnd", "Intro\n\nUse cache.\n\nMore", "cache", 10, 11, "attached"},
	{"move paragraph", "Use cache here.\n\nLog reads.", "Log reads.\n\nUse cache here.", "cache", 4, 16, "attached"},
	{"move section", "# A\n\nFast path.\n\n# B\n\nSlow path.", "# B\n\nSlow path.\n\n# A\n\nFast path.", "Fast", 5, 22, "attached"},
	{"whole line with neighbors", "# IO\r\n\r\n读缓存\r\n", "é\r\n# IO\r\n\r\n读缓存\r\n", "读缓存", 8, 12, "attached"},
	{"copy inserted first", "Use cache.", "Use cache.\n\nUse cache.", "cache", 4, 16, "ambiguous"},
	{"another use appended", "Use cache.", "Use cache.\n\nClear cache.", "cache", 4, 4, "ambiguous"},
	{"overlapping copy", "Say aaa.", "Say aaaa.", "aaa", 4, 5, "ambiguous"},
	{"rewrite", "Use cache.", "Use queue.", "cache", 4, -1, "detached"},
	{"remove passage", "Use cache.", "", "cache", 4, -1, "detached"},
	{"delete first, second survives", "Use cache.\n\nClear cache.", "Clear cache.", "cache", 4, -1, "detached"},
	{"delete first of identical paragraphs", "Use cache.\n\nUse cache.", "Use cache.", "cache", 4, -1, "detached"},
	{"delete other copy", "Use cache.\n\nClear cache.", "Use cache.", "cache", 4, 4, "detached"},
	{"new use, same offset", "Use cache here.", "Log cache hits.", "cache", 4, -1, "detached"},
	{"unrelated use shares suffix", "Use cache here.", "Log cache here.", "cache", 4, -1, "detached"},
	{"survives sentence rewrite", "Use cache here.", "Prefer cache now.", "cache", 4, 7, "detached"},
	{"no surrounding words", "**cache**", "Intro: **cache**", "cache", 2, 9, "detached"},
}

// Map the unchanged prefix and suffix of a single replacement inferred
// from the two revisions. This baseline needs the complete old snapshot.
func mapEdit(before, after string, start, size int) int {
	left := 0
	shorter := min(len(before), len(after))
	for left < shorter && before[left] == after[left] {
		left++
	}
	if start+size <= left {
		return start
	}
	right := 0
	for right < shorter-left && before[len(before)-1-right] == after[len(after)-1-right] {
		right++
	}
	if start >= len(before)-right {
		return start + len(after) - len(before)
	}
	return -1
}

type score struct {
	Correct, Wrong, Ambiguous, Lost, Removed int
}

func (s *score) record(start, target int) {
	switch {
	case start < 0 && target < 0:
		s.Removed++
	case start < 0:
		s.Lost++
	case start == target:
		s.Correct++
	default:
		s.Wrong++
	}
}

func TestRelocation(t *testing.T) {
	var position, mapped, context score
	for _, tc := range edits {
		t.Run(tc.name, func(t *testing.T) {
			before := document.Snapshot{Markdown: []byte(tc.before)}
			after := document.Snapshot{Markdown: []byte(tc.after)}
			a, err := Select(before.Markdown, before.Revision(), tc.quote, &tc.start)
			if err != nil {
				t.Fatal(err)
			}
			size := len(tc.quote)
			if tc.target >= 0 && !strings.HasPrefix(tc.after[tc.target:], tc.quote) {
				t.Fatalf("invalid target label at %d", tc.target)
			}
			at := tc.start
			if at+size > len(tc.after) {
				at = -1
			}
			position.record(at, tc.target)
			mapped.record(mapEdit(tc.before, tc.after, tc.start, size), tc.target)

			got := a.Locate(after.Markdown, after.Revision())
			if got.State != tc.want {
				t.Errorf("state = %q, want %q", got.State, tc.want)
			}
			if got.State == "attached" {
				if got.Start == nil || got.End == nil {
					t.Fatal("attached without a complete range")
				}
				context.record(*got.Start, tc.target)
				if *got.Start != tc.target || *got.End != tc.target+size {
					t.Errorf("placed at [%d,%d); intended target starts at %d", *got.Start, *got.End, tc.target)
				}
			} else {
				if got.Start != nil || got.End != nil {
					t.Error("unplaced passage exposes stale coordinates")
				}
				if got.State == "ambiguous" {
					context.Ambiguous++
				} else {
					context.record(-1, tc.target)
				}
			}
		})
	}
	t.Logf("position: %+v; mapped: %+v; context: %+v", position, mapped, context)
}

func TestSelect(t *testing.T) {
	for _, tc := range []struct {
		source, quote string
		start         int
	}{
		{" \n", " \n", 0},
		{"é\r\n**e\u0301**\r\n[界](url)", "e\u0301**\r\n[界]", 6},
		{"a👩‍💻b", "👩‍💻", 1},
		{"e\u0301", "\u0301", 1}, // Source boundaries need not be grapheme boundaries.
	} {
		doc := document.Snapshot{Markdown: []byte(tc.source)}
		a, err := Select(doc.Markdown, doc.Revision(), tc.quote, nil)
		if err != nil {
			t.Fatal(err)
		}
		if a.Start != tc.start || a.Quote != tc.quote || a.Revision != doc.Revision() {
			t.Errorf("selection = %+v, want %q at %d on original revision", a, tc.quote, tc.start)
		}
		loc := a.Locate(doc.Markdown, doc.Revision())
		if loc.State != "attached" || loc.Start == nil || *loc.Start != tc.start ||
			loc.End == nil || *loc.End != tc.start+len(tc.quote) {
			t.Errorf("failed to round-trip %q at byte %d", tc.quote, tc.start)
		}
	}
}

func TestOverlappingSelections(t *testing.T) {
	source := []byte("éaaaa")
	if _, err := Select(source, "v1", "aa", nil); err == nil || !strings.Contains(err.Error(), "[2 3 4]") {
		t.Fatalf("expected byte starts of overlapping matches, got %v", err)
	}
	for start := 2; start <= 4; start++ {
		a, err := Select(source, "v1", "aa", &start)
		if err != nil {
			t.Fatal(err)
		}
		got := a.Locate(source, "v1")
		if got.Start == nil || *got.Start != start || got.End == nil || *got.End != start+2 {
			t.Errorf("did not retain explicit selection at %d", start)
		}
	}
}

func TestExactStartsBeyondSelectionDiagnostic(t *testing.T) {
	source := "π" + strings.Repeat("界", 12)
	var starts []int
	for start := range ExactStarts(source, "界界", 4) {
		starts = append(starts, start)
	}
	if len(starts) != 10 {
		t.Fatalf("overlaps after byte 4: %v", starts)
	}
	for i, start := range starts {
		if start != 5+3*i {
			t.Fatalf("wrong UTF-8 byte starts: %v", starts)
		}
	}
	_, err := Select([]byte(source), "v1", "界界", nil)
	if err == nil || err.Error() != "ambiguous quote: specify a byte start (first matches: [2 5 8 11 14 17 20 23])" {
		t.Fatalf("unexpected diagnostic: %v", err)
	}
}

func TestRejectInvalidSelections(t *testing.T) {
	source := []byte("éx")
	for _, start := range []int{-1, 0, 1, len(source), math.MaxInt} {
		if _, err := Select(source, "v1", "x", &start); err == nil {
			t.Errorf("accepted byte start %d", start)
		}
	}
	for _, quote := range []string{"", "e\u0301", "X", "\xa9"} {
		if _, err := Select(source, "v1", quote, nil); err == nil {
			t.Errorf("accepted quote %q", quote)
		}
	}
	if _, err := Select([]byte("x\xff"), "v1", "x", nil); err == nil {
		t.Error("accepted invalid UTF-8 source")
	}
}

func TestStoredEvidence(t *testing.T) {
	left, right := strings.Repeat("界", 30), strings.Repeat("é", 40)
	a, err := Select([]byte(left+"quote"+right), "v1", "quote", nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var restored Anchor
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if err := restored.Validate(); err != nil {
		t.Fatal(err)
	}
	// The nearby bytes survive, even if the context limit falls inside a rune.
	now := []byte("new " + left + "quote" + right + " end")
	loc := restored.Locate(now, "v2")
	if loc.Start == nil || *loc.Start != len("new "+left) {
		t.Errorf("could not relocate from stored evidence: %s", data)
	}
	for _, corrupt := range []func(*Anchor){
		func(a *Anchor) { a.Revision = "" },
		func(a *Anchor) { a.Quote = "" },
		func(a *Anchor) { a.Start = math.MaxInt },
		func(a *Anchor) { a.Start = 0 },
		func(a *Anchor) { a.After = -1 },
		func(a *Anchor) { a.Before = math.MaxInt },
		func(a *Anchor) { a.Context = "" },
		func(a *Anchor) { a.Context = strings.Repeat("z", 64) },
		func(a *Anchor) { a.Before, a.After = 0, 0 },
	} {
		bad := restored
		corrupt(&bad)
		if bad.Validate() == nil {
			t.Errorf("accepted corrupt anchor: %+v", bad)
		}
	}
}
