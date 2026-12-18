package revisiontext

import (
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/revision"
)

// Compare renders the same untruncated, color-independent report for a pipe
// and for the editor's scrollable comparison view.
func Compare(c revision.Comparison) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Before (-): %s\n  Revision: %s\n", Safe(c.Before.Selector), Safe(c.Before.Revision))
	fmt.Fprintf(&b, "After (+): %s\n  Revision: %s\n", Safe(c.After.Selector), Safe(c.After.Revision))
	if c.Touched.BeforeLimited {
		b.WriteString("Touched sections before: not listed (outline limit). Inspect the source.\n")
	}
	if c.Touched.AfterLimited {
		b.WriteString("Touched sections after: not listed (outline limit). Inspect the source.\n")
	}
	if len(c.Hunks) == 0 {
		b.WriteString("\nMarkdown unchanged.\n")
	} else {
		b.WriteString("\nMarkdown: - removed, + added. Controls and trailing spaces escaped.\n")
		for _, h := range c.Hunks {
			fmt.Fprintf(&b, "@@ Before line %d / After line %d @@\n", h.Before, h.After)
			for _, block := range h.Blocks {
				prefix := "  "
				switch block.Kind {
				case "remove":
					prefix = "- "
				case "add":
					prefix = "+ "
				}
				source(&b, prefix, block.Text)
			}
		}
	}

	if len(c.ImageChanges) > 0 {
		b.WriteString("\nImages (SHA-256 by reference)\n")
		for _, image := range c.ImageChanges {
			fmt.Fprintf(&b, "%s: %q\n  Before: %s\n  After:  %s\n", Safe(image.Change), image.Path, Safe(image.Before), Safe(image.After))
		}
	}
	if c.ImageChangesLimited {
		b.WriteString("Additional local image references not listed. Inspect both sources.\n")
	}

	b.WriteString("\nCurrent discussions projected onto both versions")
	if len(c.Placements) == 0 {
		b.WriteString(": none\n")
	} else {
		b.WriteString(" (not discussion history)\n")
		for _, p := range c.Placements {
			fmt.Fprintf(&b, "Thread %q: %s (%s, %s", p.ThreadID, Safe(p.Change), Safe(p.Kind), Safe(p.Status))
			if p.Unhighlighted {
				b.WriteString(", unhighlighted")
			}
			b.WriteString(")\n")
			if !p.Target.IsZero() {
				fmt.Fprintf(&b, "  Target: %s\n", Safe(p.Target.String()))
			}
			if p.Quote != "" {
				fmt.Fprintf(&b, "  Selection: %q\n", p.Quote)
			}
			location(&b, "Before", c.Before.Markdown, p.Before, p.Quote)
			location(&b, "After", c.After.Markdown, p.After, p.Quote)
		}
		b.WriteString("Read a current discussion: doct thread PATH ID\n")
	}

	switch {
	case c.After.Selector == "draft":
		b.WriteString("\nReturn to the editor for the draft. On disk: doct show PATH current\n")
	case c.DocumentID == "":
		// A round can compare a file that has no review yet, where doct show
		// and doct restore are unavailable; the caller offers other views.
	default:
		b.WriteString("\nInspect either source: doct show PATH VERSION (use the ID or current above).\n")
		b.WriteString("Comparing does not restore or authorize a restore.\n")
	}
	return b.String()
}

func location(b *strings.Builder, label string, markdown []byte, l anchor.Location, selection string) {
	fmt.Fprintf(b, "  %s: %s", label, Safe(l.State))
	if l.State == "attached" {
		fmt.Fprintf(b, " at bytes [%d, %d)", *l.Start, *l.End)
		if excerpt := artifact.CurrentQuote(markdown, l); excerpt != selection {
			fmt.Fprintf(b, " %q", excerpt)
		}
	} else {
		fmt.Fprintf(b, " — %s", Safe(l.Reason))
	}
	b.WriteByte('\n')
}
