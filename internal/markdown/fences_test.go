package markdown

import (
	"slices"
	"strings"
	"testing"
)

func TestQuestionFenceRetainsCodeAndMappedText(t *testing.T) {
	const before = "Ordinary prose.\r\n\r\n<!-- id: sample -->\r\n  "
	const prompt = "prompt: <script>go()</script> ![image](secret.png)"
	const quote = "~~~~\tdoct-question \t\r\nversion: 1\r\nid: verify\r\nkind: approve\r\n" + prompt + "\r\n  ~~~~~ \t"
	src := []byte(before + quote + "\r\n")
	fences := slices.Collect(TopLevelFences(src))
	if len(fences) != 1 || !fences[0].Closed || fences[0].Start != len(before) ||
		fences[0].End != len(before+quote) || string(fences[0].Info) != "doct-question" {
		t.Fatalf("wrong fence evidence: %+v", fences)
	}
	art, complete := Artifacts(src, nil)
	if !complete || len(art) != 1 || art[0].Name != "sample" || art[0].Kind != "code" ||
		art[0].Start != fences[0].Start || art[0].End != fences[0].End {
		t.Fatalf("wrong code artifact: %+v", art)
	}
	fragment := Render(src)
	runs := mapped(t, fragment)
	if !slices.Contains(runs, run{0, "Ordinary prose."}) || !slices.Contains(runs, run{strings.Index(before+quote, prompt), prompt}) ||
		strings.Contains(fragment, "<script") || strings.Contains(fragment, "<img") {
		t.Fatalf("lost passive source mapping: %s", fragment)
	}
}

func TestQuestionFenceIncompleteBounds(t *testing.T) {
	const open = "```doct-question\nid: name\r\n"
	fences := slices.Collect(TopLevelFences([]byte(open)))
	if len(fences) != 1 || fences[0].Closed || fences[0].End != len(open)-2 {
		t.Fatalf("unclosed fence: %+v", fences)
	}
	prefix := strings.Repeat("~~~\n~~~\n", maxEnds+1)
	for _, tc := range []struct {
		suffix string
		end    int
	}{
		{open, len(prefix+open) - 2},
		{open + "```", -1},
	} {
		found := false
		for f := range TopLevelFences([]byte(prefix + tc.suffix)) {
			if string(f.Info) == "doct-question" {
				found = true
				if f.End != tc.end {
					t.Errorf("got boundary %d after exhausting the parser table, want %d", f.End, tc.end)
				}
			}
		}
		if !found {
			t.Fatal("lost the candidate beyond the parser's bounds table")
		}
	}
}
