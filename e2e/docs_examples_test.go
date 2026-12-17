//go:build linux || darwin

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Execute only these document/marker pairs. New shell examples aren't tests
// until they have an explicit expected outcome here.
func TestDocsExamples(t *testing.T) {
	const original = "Use one database per worker.\n"
	const passage = "one database per worker"
	conversation := []string{"Sam: Who coordinates writes?", "Jo: Each worker owns its writes."}
	for _, tc := range []struct {
		name, file        string
		source, status    string
		firstQuote, quote string
		messages          []string
	}{
		{
			name: "first-review", file: "getting-started/first-review.md",
			source: original, status: "open",
			firstQuote: passage, quote: passage, messages: conversation,
		},
		{
			name: "cli", file: "reference/cli.md",
			source: "Each worker owns a separate database.\n", status: "resolved",
			firstQuote: passage, quote: "Each worker owns a separate database", messages: conversation,
		},
		{
			name: "undo", file: "guides/discussions.md",
			source: original, status: "open",
			firstQuote: "one database", quote: "one database",
			messages: []string{"Sam: Shared?", "Jo: One per worker.", "Sam: Thanks!"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := os.ReadFile(filepath.Join("../docs", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			script, err := docScript(doc, tc.name)
			if err != nil {
				t.Fatalf("%s: %v", tc.file, err)
			}
			out, source, th := runDocScript(t, script)
			if source != tc.source {
				t.Errorf("plan.md: got %q, want %q", source, tc.source)
			}
			th.attached(t, strings.Index(tc.source, tc.quote), tc.quote)
			if th.Status != tc.status || th.OriginalQuote != tc.firstQuote {
				t.Errorf("want %s thread originally on %q, got %+v", tc.status, tc.firstQuote, th)
			}
			var messages []string
			for _, m := range th.Messages {
				messages = append(messages, m.Author+": "+m.Body)
			}
			if !slices.Equal(messages, tc.messages) {
				t.Fatalf("messages: got %q, want %q", messages, tc.messages)
			}
			switch tc.name {
			case "cli":
				contains(t, out, "detached")
			case "undo":
				contains(t, out, "#message?", "[deleted]")
				reply := th.Messages[1]
				if reply.EditedBy != "local" || th.control(t, reply.ID).Undo != "" {
					t.Error("expected a corrected reply with its withdrawal already undone")
				}
			}
		})
	}
}

func docScript(source []byte, name string) (string, error) {
	marker := "<!-- doct-example: " + name + " -->"
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	var script string
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if _, ok := n.(*ast.HTMLBlock); !ok {
			continue
		}
		line := n.Lines().At(0)
		if string(bytes.TrimRight(line.Value(source), "\r\n")) != marker {
			continue
		}
		if script != "" {
			return "", fmt.Errorf("duplicate %s", marker)
		}
		block, ok := n.NextSibling().(*ast.FencedCodeBlock)
		if !ok || block.Lines().Len() == 0 {
			return "", fmt.Errorf("expected a nonempty fenced block after %s", marker)
		}
		lines := block.Lines()
		start, end := lines.At(0).Start, lines.At(lines.Len()-1).Stop
		opening := string(source[line.Stop:start])
		closing, _, _ := bytes.Cut(source[end:], []byte("\n"))
		if (opening != "```bash\n" && opening != "```bash\r\n") || string(bytes.TrimSuffix(closing, []byte("\r"))) != "```" {
			return "", fmt.Errorf("expected a complete Bash fence immediately after %s", marker)
		}
		script = strings.ReplaceAll(string(source[start:end]), "\r\n", "\n")
	}
	if script == "" {
		return "", fmt.Errorf("missing %s", marker)
	}
	return script, nil
}

func runDocScript(t *testing.T, script string) (string, string, thread) {
	t.Helper()
	work, home, bin := localProjectDir(t), t.TempDir(), t.TempDir()
	for _, tool := range []string{"doct", "jq", "mktemp"} {
		target := binary
		if tool != "doct" {
			var err error
			target, err = exec.LookPath(tool)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(target, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	// No inherited author, session, shell startup file or developer tools.
	env := []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "TMPDIR=" + work, "PATH=" + bin}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-euo", "pipefail", "-c", script)
	cmd.Dir, cmd.Env, cmd.WaitDelay = work, env, time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("documented example: %v\n%s", err, out)
	}

	// The quickstart uses the working directory; the other examples create
	// their own with mktemp. Reopen the saved review in a new process.
	var plans []string
	err = filepath.WalkDir(work, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Name() == "plan.md" && entry.Type().IsRegular() {
			plans = append(plans, file)
		}
		return err
	})
	if err != nil || len(plans) != 1 {
		t.Fatalf("expected one plan.md, got %q (%v)\n%s", plans, err, out)
	}
	source, err := os.ReadFile(plans[0])
	if err != nil {
		t.Fatal(err)
	}
	inspect := exec.CommandContext(ctx, binary, "threads", "plan.md", "--json")
	inspect.Dir, inspect.Env = filepath.Dir(plans[0]), env
	data, err := inspect.CombinedOutput()
	if err != nil {
		t.Fatalf("reading saved review: %v\n%s", err, data)
	}
	got := decode[response](t, string(data))
	if got.DocumentID == "" || len(got.Threads) != 1 {
		t.Fatalf("expected one saved discussion, got %s", data)
	}
	return string(out), string(source), got.Threads[0]
}

func TestDocsExampleMarkers(t *testing.T) {
	const marker = "<!-- doct-example: sample -->\n"
	const block = "```bash\nprintf hello\n```\n"
	for _, doc := range []string{
		block,
		marker + "\n" + block,
		marker + "```bash\nprintf hello\n",
		marker + block + marker + block,
		"````markdown\n" + marker + block + "````\n",
	} {
		if script, err := docScript([]byte(doc), "sample"); err == nil {
			t.Errorf("accepted %q from %q", script, doc)
		}
	}
	mixed := "```bash\nexit 1\n```\n\n" + marker + block + "\n```bash\nexit 2\n```\n"
	if script, err := docScript([]byte(mixed), "sample"); err != nil || script != "printf hello\n" {
		t.Fatalf("expected only the marked command, got %q (%v)", script, err)
	}
}
