package offline

import (
	"errors"
	"strings"
	"testing"
)

func TestSourceCompatible(t *testing.T) {
	for _, tc := range []struct{ name, base, work, hub, want string }{
		{"shared title adjacent corrections and removal", "draft\r\nCafé\r\nnext\r\nkeep  \r\nafter\r\nlast", "ready\r\nCafé\r\nNEXT\r\nkeep  \r\nadded\r\nafter\r\n", "ready\r\nCafe\u0301\r\nnext\r\nkeep  \r\nafter\r\nlast", "ready\r\nCafe\u0301\r\nNEXT\r\nkeep  \r\nadded\r\nafter\r\n"},
		{"partial shared rewrite", "a\nb\nc\nd\n", "A\nB\nc\nd\n", "a\nB\nC\nd\n", "A\nB\nC\nd\n"},
		{"shared correction following gap", "a\nb\n", "head\nA\nB\n", "head\na\nB\n", "head\nA\nB\n"},
		{"shared correction following interior gap", "a\nb\nc\n", "A\nmid\nB\nC\n", "a\nmid\nb\nC\n", "A\nmid\nB\nC\n"},
		{"shared correction after expanding rewrite", "a\nb\n", "head\nA\nB\n", "a\nB\n", "head\nA\nB\n"},
		{"shared gap before rewrite", "a\nb\n", "new\nA\nb\n", "new\na\nb\n", "new\nA\nb\n"},
		{"shared gap after rewrite", "a\nb\n", "A\nnew\nb\n", "a\nnew\nb\n", "A\nnew\nb\n"},
		{"shared gap between rewrites", "a\nb\n", "A\nnew\nb\n", "a\nnew\nB\n", "A\nnew\nB\n"},
		{"shared gaps around deletion", "draft\n", "Heading\nFooter\n", "Heading\ndraft\nFooter\n", "Heading\nFooter\n"},
		{"shared gaps inside correction", "draft\nRetry twice.\n", "Heading\nFooter\nRetry once.\n", "Heading\ndraft\nFooter\nRetry twice.\n", "Heading\nFooter\nRetry once.\n"},
		{"only heading shared with deletion", "draft\n", "Heading\n", "Heading\ndraft\nFooter\n", "Heading\nFooter\n"},
		{"only footer shared with deletion", "draft\n", "Footer\n", "Heading\ndraft\nFooter\n", "Heading\nFooter\n"},
		{"shared gaps adjoining corrections", "a\nb\n", "top\nA\nmid\nb\n", "top\na\nmid\nB\n", "top\nA\nmid\nB\n"},
		{"same replacement between shared gaps", "a\nb\n", "top\nmid\nb\nend\n", "top\na\nmid\nend\n", "top\nmid\nmid\nend\n"},
		{"same replacement on separate lines", "a\nb\n", "done\nb\n", "a\ndone\n", "done\ndone\n"},
		{"independent corrections between shared gaps", "a\nb\n", "top\nA\nb\nend\n", "top\na\nB\nend\n", "top\nA\nB\nend\n"},
		{"independent correction beside expansion", "a\nb\n", "top\nmid\nb\n", "top\na\nother\nB\n", "top\nmid\nother\nB\n"},
		{"reverse shared gaps", "Heading\nFooter\nRetry once.\n", "Heading\ndraft\nFooter\nRetry twice.\n", "Heading\nFooter\nRetry once.\n", "Heading\ndraft\nFooter\nRetry twice.\n"},
		{"shared insertion and separate edits", "a\nb\nc\nd\n", "A\nb\nnew\nc\nd\n", "a\nb\nnew\nc\nD\n", "A\nb\nnew\nc\nD\n"},
		{"deletion next to insert", "a\nb\nc", "a\nc", "a\nb\nnew\nc", "a\nnew\nc"},
		{"adjacent deletions", "a\nb\nc", "b\nc", "a\nc", "c"},
		{"identical deletion", "a\nb\nc\nd\ne", "A\nb\nd\ne", "a\nb\nd\nE", "A\nb\nd\nE"},
		{"ambiguous but unrelated", "x\nx\nspacer\ntail", "x\nspacer\ntail", "x\nx\nspacer\nend", "x\nspacer\nend"},
		{"independent final newline", "x\ny\n", "x\ny", "X\ny\n", "X\ny"},
		{"independent trailing line", "x\ny\n", "x\nY\n", "x\ny\nz", "x\nY\nz"},
		{"preserve empty", "a", "", "a", ""},
		{"unchanged", "", "", "", ""},
		{"identical insert on empty", "", "\r\n", "\r\n", "\r\n"},
		{"deliberate reversal", "ready", "draft", "ready", "draft"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, sides := range [][2]string{{tc.work, tc.hub}, {tc.hub, tc.work}} {
				p, err := planSource([]byte(tc.base), []byte(sides[0]), []byte(sides[1]))
				if err != nil {
					t.Fatal(err)
				}
				got, err := p.resolve(nil)
				if err != nil || string(got) != tc.want {
					t.Fatalf("got %q, %v; want %q; conflicts %+v", got, err, tc.want, p.conflicts)
				}
			}
		})
	}
}

// Adding the same new lines outside a passage must preserve its outcome.
// Check the published bytes, including both possible choices for a dispute.
func checkSourceWrappers(t *testing.T, base, work, hub, want string, disputed bool) {
	t.Helper()
	for _, prefix := range []string{"", "Heading\n", "top\n", "Title\r\nSubtitle\n"} {
		for _, suffix := range []string{"", "End\n", "Note\nClosing\r\n"} {
			for _, sides := range [][2]string{{work, hub}, {hub, work}} {
				w, h := prefix+sides[0]+suffix, prefix+sides[1]+suffix
				p, err := planSource([]byte(base), []byte(w), []byte(h))
				if err != nil {
					t.Fatal(err)
				}
				if !disputed {
					got, err := p.resolve(nil)
					if err != nil || string(got) != prefix+want+suffix {
						t.Errorf("base %q, work %q, hub %q: got %q, %v; want %q", base, w, h, got, err, prefix+want+suffix)
					}
					continue
				}
				if len(p.conflicts) != 1 {
					got, err := p.resolve(nil)
					t.Errorf("base %q, work %q, hub %q: want one choice, got %d; unchosen result %q, %v", base, w, h, len(p.conflicts), got, err)
					continue
				}
				for i, choice := range []string{"work", "hub"} {
					got, err := p.resolve([]string{choice})
					if err != nil || string(got) != prefix+sides[i]+suffix {
						t.Errorf("base %q, work %q, hub %q, %s: got %q, %v; want %q", base, w, h, choice, got, err, prefix+sides[i]+suffix)
					}
				}
			}
		}
	}
}

func TestSourceAdjacentBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, base, work, hub, want string }{
		{"same correction", "a\nb\n", "done\nb\n", "a\ndone\n", "done\ndone\n"},
		{"distinct corrections", "a\nb\n", "A\nb\n", "a\nB\n", "A\nB\n"},
		{"shared block", "a\nb\n", "A\none\ntwo\nb\n", "a\none\ntwo\nB\n", "A\none\ntwo\nB\n"},
		{"disjoint shrinking rewrites", "a\nb\nc\nd\n", "A\nc\nd\n", "a\nb\nD\n", "A\nD\n"},
		{"disjoint expansion", "a\nb\n", "A\nextra\nb\n", "a\nB\n", "A\nextra\nB\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkSourceWrappers(t, tc.base, tc.work, tc.hub, tc.want, false)
		})
	}
	for _, tc := range []struct{ name, base, work, hub string }{
		{"block between shrinking rewrites", "a\nb\nc\nd\ne\nf\n", "first\nsecond\nd\ne\nf\n", "a\nb\nc\nfirst\nsecond\n"},
		{"one shrinking rewrite", "a\nb\nc\n", "mid\nc\n", "a\nb\nmid\n"},
		{"uncertain gap", "a\nb\n", "mid\nb\n", "a\nmid\nB\n"},
		{"partial gap", "a\nb\n", "mid\nb\n", "a\nmid\nextra\nB\n"},
		{"competing gaps", "a\nb\n", "A\nmid\nb\n", "a\nother\nB\n"},
		{"repeated gap", "a\nb\n", "A\nmid\nb\n", "a\nmid\nmid\n"},
		{"shifted block", "a\nb\nc\n", "shared\nA\nb\nc\n", "a\nshared\n"},
		{"growth claimed at both edges", "a\nb\nc\n", "A\nfirst\nb\nsecond\nC\n", "a\nfirst\nsecond\nc\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkSourceWrappers(t, tc.base, tc.work, tc.hub, "", true)
		})
	}
}

func TestSourceShrinkageAfterInteriorInsertion(t *testing.T) {
	base := "a\nb\nc\nd\ne\n"
	work := "A\ninside\nmid\nd\ne\n"
	hub := "a\ninside\nb\nc\nmid\nE\n"
	for _, sides := range [][2]string{{work, hub}, {hub, work}} {
		p, err := planSource([]byte(base), []byte(sides[0]), []byte(sides[1]))
		if err != nil {
			t.Fatal(err)
		}
		for i, choice := range []string{"work", "hub"} {
			// The first correction remains independent of the disputed block.
			want := "A" + sides[i][1:]
			got, err := p.resolve([]string{choice})
			if err != nil || string(got) != want {
				t.Fatalf("sides %q, %s: got %q, %v; want %q", sides, choice, got, err, want)
			}
		}
	}
}

func TestSourceSharedEdges(t *testing.T) {
	// Vary the size of the removed passage independently of its replacement
	// and the shared gaps. Each side also has a correction of its own.
	for _, original := range []string{"a\n", "a\nb\n", "a\nb\nc\nd\n"} {
		for _, replacement := range []string{"", "A\n", "A\nB\n"} {
			for _, head := range []string{"", "heading\r\n", "heading\r\nsub\n"} {
				for _, foot := range []string{"", "footer\n", "note\nfooter\n"} {
					checkSourceWrappers(t, original, head+replacement+foot, head+original+foot, head+replacement+foot, false)
					base := "left\nbefore\n" + original + "after\nright"
					rewrite := "LEFT\nbefore\n" + head + replacement + foot + "after\nright"
					insert := "left\nbefore\n" + head + original + foot + "after\nRIGHT"
					want := "LEFT\nbefore\n" + head + replacement + foot + "after\nRIGHT"
					for _, sides := range [][2]string{{rewrite, insert}, {insert, rewrite}} {
						p, err := planSource([]byte(base), []byte(sides[0]), []byte(sides[1]))
						if err != nil {
							t.Fatal(err)
						}
						got, err := p.resolve(nil)
						if err != nil || string(got) != want {
							t.Fatalf("base %q, sides %q: got %q, %v; want %q", base, sides, got, err, want)
						}
					}
				}
			}
		}
	}
}

func TestSourceSharedGapsAcrossRewrite(t *testing.T) {
	// Each line is either deleted or corrected on one side. Insert the
	// same blocks on both sides at every subset of the four original gaps.
	lines := []string{"a\n", "b\n", "c\n"}
	gaps := []string{"head\n", "first\nnote\n", "second\r\n", "end\n"}
	base := "left\nbefore\na\nb\nc\nafter\nright"
	for keep := range 1 << len(lines) {
		for insert := 1; insert < 1<<len(gaps); insert++ {
			var rewrite, original string
			for i, gap := range gaps {
				if insert&(1<<i) != 0 {
					rewrite += gap
					original += gap
				}
				if i < len(lines) {
					original += lines[i]
					if keep&(1<<i) != 0 {
						rewrite += strings.ToUpper(lines[i])
					}
				}
			}
			checkSourceWrappers(t, strings.Join(lines, ""), rewrite, original, rewrite, false)
			work := "LEFT\nbefore\n" + rewrite + "after\nright"
			hub := "left\nbefore\n" + original + "after\nRIGHT"
			want := "LEFT\nbefore\n" + rewrite + "after\nRIGHT"
			for _, sides := range [][2]string{{work, hub}, {hub, work}} {
				p, err := planSource([]byte(base), []byte(sides[0]), []byte(sides[1]))
				if err != nil {
					t.Fatal(err)
				}
				got, err := p.resolve(nil)
				if err != nil || string(got) != want {
					t.Fatalf("sides %q: got %q, %v; want %q", sides, got, err, want)
				}
			}
		}
	}
}

func TestSourceDisputedPassage(t *testing.T) {
	for _, tc := range []struct {
		name, base, work, hub string
		lines                 int
	}{
		{"delete against second line rewrite", "one\ntwo\n", "", "one\nTWO\n", 2},
		{"overlapping removals", "one\ntwo\nthree\n", "three\n", "one\n", 3},
		{"two indistinguishable lines", "x\nx\n", "X\nx\n", "x\n", 2},
		{"repeated paragraph", "A\nB\nA\nB\n", "A\nB\n", "A\nB\nA\nC\n", 4},
		{"ambiguous boundary insert", "x\nx\n", "y\nx\n", "y\nx\nx\n", 2},
		{"one copy for two gaps", "draft\n", "same\n", "same\ndraft\nsame\n", 1},
		{"overlapping shared gaps", "a\nb\n", "head\nsame\nfoot\n", "head\nsame\na\nb\nsame\nfoot\n", 2},
		{"partial shared gap", "draft\n", "footer\n", "draft\nfooter\nextra\n", 1},
		{"partial interior block", "a\nb\n", "new\nB\n", "a\nnew\nextra\nb\n", 2},
		{"competing interior block", "a\nb\n", "head\nnew\nB\n", "head\na\nother\nb\n", 2},
		{"repeated interior block", "a\nb\n", "new\nnew\n", "a\nnew\nb\n", 2},
		{"reversed shared gaps", "a\nb\nc\n", "second\nfirst\nC\n", "a\nfirst\nb\nsecond\nc\n", 3},
		{"shifted overlapping rewrites", "a\nb\nc\n", "A\nmid\nc\n", "a\nB\nmid\n", 3},
		{"shared line away from edge", "a\nb\n", "A\nnew\n", "new\na\nb\n", 2},
		{"uncertain gap between rewrites", "a\nb\n", "mid\nb\n", "a\nmid\nB\n", 2},
		{"partial gap between rewrites", "a\nb\n", "mid\nb\n", "a\nmid\nextra\nB\n", 2},
		{"competing gaps between rewrites", "a\nb\n", "A\nmid\nb\n", "a\nother\nB\n", 2},
		{"block between shrinking rewrites", "a\nb\nc\nd\ne\nf\n", "first\nsecond\nd\ne\nf\n", "a\nb\nc\nfirst\nsecond\n", 6},
		{"overlap after gap", "a\nb\nc\nd\n", "A\nmid\nd\n", "a\nb\n", 4},
		{"different insertions", "", "one\n", "two\n", 0},
		{"same added prefix at gap", "", "same\none\n", "same\ntwo\n", 0},
		{"delete against blank", "text\n", "", "\n", 1},
		{"opposite order", "a\nb\n", "x\ny\n", "y\nx\n", 2},
		{"ambiguous reorder", "a\nb\n", "b\na\n", "A\nb\n", 2},
		{"one line different words", "one and two\n", "1 and two\n", "one and 2\n", 1},
		{"inside multi-line deletion", "a\nb\n", "", "a\nx\nb\n", 2},
		{"controls and endings", "a\r\n", "\x1b[31m\n", "\t\r\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := "before\n", "after"
			wrap := func(s string) []byte { return []byte(before + s + after) }
			for _, sides := range [][2]string{{tc.work, tc.hub}, {tc.hub, tc.work}} {
				p, err := planSource(wrap(tc.base), wrap(sides[0]), wrap(sides[1]))
				if err != nil {
					t.Fatal(err)
				}
				if len(p.conflicts) != 1 {
					t.Fatalf("conflicts %+v; compatible changes %+v", p.conflicts, p.changes)
				}
				c := p.conflicts[0]
				if c.StartLine != 2 || c.LineCount != tc.lines || c.Before != before || c.After != after || c.Base != tc.base || c.Work != sides[0] || c.Hub != sides[1] {
					t.Fatalf("alternatives %+v", c)
				}
				for i, choice := range []string{"work", "hub"} {
					got, err := p.resolve([]string{choice})
					if err != nil || string(got) != string(wrap(sides[i])) {
						t.Fatalf("%s: got %q, %v", choice, got, err)
					}
				}
			}
		})
	}
}

func TestSourceAppendAgainstMissingTerminator(t *testing.T) {
	p, err := planSource([]byte("line\n"), []byte("line"), []byte("line\nnext"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.conflicts) != 1 || p.conflicts[0].Work != "line" || p.conflicts[0].Hub != "line\nnext" {
		t.Fatalf("must not concatenate: %+v", p.conflicts)
	}
}

func TestSourceMixedChoices(t *testing.T) {
	p, err := planSource([]byte("a\nb\nc\nd\ne\nf\ng"), []byte("A\nb\nw\nc\nwork\ne\nwork\ng"), []byte("a\nb\nh\nc\nhub\ne\nhub\nG"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.conflicts) != 3 || p.conflicts[0].LineCount != 0 || p.conflicts[0].StartLine != 3 || p.conflicts[1].StartLine != 4 || p.conflicts[2].StartLine != 6 {
		t.Fatalf("ranges %+v", p.conflicts)
	}
	if len(p.changes) != 2 || p.changes[0].Direction != "work-to-hub" || p.changes[0].Value != "A\n" || p.changes[1].Direction != "hub-to-work" || p.changes[1].Value != "G" {
		t.Fatalf("changes %+v", p.changes)
	}
	for _, bad := range [][]string{nil, {"work"}, {"work", "hub", ""}, {"hub", "hub", "hub", "hub"}} {
		if _, err := p.resolve(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	got, err := p.resolve([]string{"work", "hub", "work"})
	if err != nil || string(got) != "A\nb\nw\nc\nhub\ne\nwork\nG" {
		t.Fatalf("result %q, %v", got, err)
	}
}

func TestSourceRepeatedRemoval(t *testing.T) {
	// Removing one copy is compatible with neither a rewrite of the
	// first occurrence nor a rewrite of any other possible occurrence.
	for n := 2; n <= 8; n++ {
		base := strings.Repeat("x\n", n)
		hub := base[2:]
		for i := range n {
			work := base[:2*i] + "new\n" + base[2*i+2:]
			p, err := planSource([]byte(base), []byte(work), []byte(hub))
			if err != nil {
				t.Fatal(err)
			}
			if len(p.conflicts) != 1 || p.conflicts[0].Work != work || p.conflicts[0].Hub != hub {
				t.Fatalf("rewrite %d of %d: %+v", i, n, p.conflicts)
			}
		}
	}
}

func TestSourceCommonPortionDoesNotSettleDisagreement(t *testing.T) {
	p, err := planSource([]byte("a\nb\nc\nd\ne\n"), []byte("A\nB\nwork\nD\ne\n"), []byte("a\nB\nhub\nD\nE\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.conflicts) != 1 || p.conflicts[0].Base != "c\n" || p.conflicts[0].Work != "work\n" || p.conflicts[0].Hub != "hub\n" {
		t.Fatalf("alternatives %+v", p.conflicts)
	}
	for _, choice := range []string{"work", "hub"} {
		got, err := p.resolve([]string{choice})
		if err != nil || string(got) != "A\nB\n"+choice+"\nD\nE\n" {
			t.Fatalf("got %q, %v", got, err)
		}
	}
}

func TestSourceSharedEdgesAroundConflict(t *testing.T) {
	base := "one\ntwo\nthree\nkeep\ndraft\n"
	work := "head\nfoot\nkeep\nwork\n"
	hub := "head\none\nTWO\nthree\nfoot\nkeep\nhub\n"
	for _, sides := range [][2]string{{work, hub}, {hub, work}} {
		p, err := planSource([]byte(base), []byte(sides[0]), []byte(sides[1]))
		if err != nil {
			t.Fatal(err)
		}
		if len(p.conflicts) != 2 || p.conflicts[0].Base != "one\ntwo\nthree\n" || p.conflicts[1].Base != "draft\n" {
			t.Fatalf("conflicts %+v", p.conflicts)
		}
		for i, choices := range [][]string{{"work", "hub"}, {"hub", "work"}} {
			want := "head\nfoot\nkeep\nhub\n"
			if sides[i] == hub {
				want = "head\none\nTWO\nthree\nfoot\nkeep\nwork\n"
			}
			got, err := p.resolve(choices)
			if err != nil || string(got) != want {
				t.Fatalf("sides %q, choices %q: got %q, %v; want %q", sides, choices, got, err, want)
			}
		}
	}
}

func TestSourceMergedLimit(t *testing.T) {
	// Each separate insertion fits, but together they would exceed the
	// publishing limit. Reuse one string so the test needn't allocate a
	// second copy or construct an oversized result.
	block := strings.Repeat("x", 8<<20)
	p := sourcePlan{base: []byte("line\n"), parts: []sourcePart{{value: block}, {start: 5, end: 5, value: block}}}
	if _, err := p.resolve(nil); err == nil || !strings.Contains(err.Error(), "16 MiB") {
		t.Fatalf("merged limit: %v", err)
	}
}

func TestSourceAnalysisBounds(t *testing.T) {
	if _, err := planSource(nil, []byte{0xff}, nil); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	many := strings.Repeat("\n", maxSourceLines+1)
	if _, err := planSource([]byte("base"), []byte(many), []byte("hub")); err == nil || !strings.Contains(err.Error(), "line limit") {
		t.Fatalf("line budget: %v", err)
	}
	p, err := planSource([]byte("base"), []byte(many), []byte("base"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.resolve(nil); err != nil || string(got) != many {
		t.Fatalf("one-sided save lost: %v", err)
	}
	if _, err := planSource([]byte(strings.Repeat("a\n", 10000)), []byte(strings.Repeat("b\n", 20000)), []byte("hub")); !errors.Is(err, errSourceBudget) {
		t.Fatalf("comparison budget: %v", err)
	}
	prefix := strings.Repeat("\n", 30000)
	p, err = planSource([]byte(prefix+"one\ntwo"), []byte(prefix+"ONE\ntwo"), []byte(prefix+"one\nTWO"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.resolve(nil); err != nil || string(got) != prefix+"ONE\nTWO" {
		t.Fatalf("small changes near end: %v", err)
	}
}
