package main

import (
	"strings"
	"testing"
)

func TestFocusedHelpCoversRootCommands(t *testing.T) {
	seen := make(map[string]bool)
	for line := range strings.Lines(invoke(t, "--help")) {
		invocation, ok := strings.CutPrefix(line, "  doct ")
		if !ok {
			continue
		}
		name := strings.Fields(invocation)[0]
		if strings.HasPrefix(name, "-") || seen[name] {
			continue // Version has a flag alias; some topics have several forms.
		}
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			page := invoke(t, "help", name)
			usage, example, ok := strings.Cut(page, "\nExample:\n")
			if !ok || !strings.Contains(usage, line) || !strings.Contains(usage, "\nOutput: ") ||
				!strings.HasPrefix(example, "  doct "+name) {
				t.Fatalf("help lacks the published syntax, output mode, or an invocation:\n%s", page)
			}
		})
	}
}

func TestFocusedHelpImportantForms(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"read", []string{"doct read [--json] PATH", "single-document session URL", "exact source bytes"}},
		{"comment", []string{"doct comment PATH --quote", "doct comment PATH --target", "required URL instance"}},
		{"reply", []string{"doct reply PATH ID --body", "doct reply PATH ID --revision", "--body-stdin reads through EOF"}},
		{"reattach-candidates", []string{"single-document session URL", "--start N --revision REV --cursor TOKEN", "without\nmoving the thread"}},
		{"edit", []string{"doct edit PATH [--asset", "doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN", "Interactive UI for source editing", "one JSON object"}},
		{"init", []string{"session URL from `doct serve`", "Presentation URLs already have a bound review and don't support `init`"}},
		{"workspace", []string{"doct workspace ROOT|ORIGIN doc ID COMMAND", "without PATH", "workspace fragments", "doct workspace . doc \"$document_id\" read --json",
			"omit --expected-document-id", "--target and --revision from `doc ID artifacts --json`", "also pass --instance from the same result"}},
		{"watch", []string{"[--since CURSOR] --json", "newline-delimited JSON", "an initial snapshot unless\nyou pass --since",
			"deltas between observed snapshots", "Multiple saves can\nappear in one delta"}},
		{"present", []string{"doct present [FILE]", "review.ready", "Prints readiness before exit", "--temporary saves a private copy",
			"stay on disk after finish or exit", "Temporary reviews don't expire", "`doct archive REVIEW_ID`", "`doct cleanup REVIEW_ID`",
			"--addr IP:PORT", "--public-host DNS", "--access FILE", "--cert CERT", "--key KEY", "tailnet ACLs"}},
		{"resume", []string{"--public-host DNS", "same public host and port", "Protected readiness omits the terminal command"}},
		{"address", []string{"--guard TOKEN\n      (--body EVIDENCE | --body-stdin)", "visible comment, ordinary reply, or review request on an open thread"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := invoke(t, "help", tc.name)
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q from:\n%s", want, out)
				}
			}
		})
	}
}
