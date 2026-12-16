package revision

import (
	"errors"
	"slices"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/review"
)

// Project only today's visible selections, not messages or management history.
// A discussion without a mark is still visible; it does not get a new mark.
func project(path string, before, after Side, file *review.File) ([]Placement, error) {
	out := []Placement{}
	var left, right *artifact.Index
	for i := range file.Threads {
		t := &file.Threads[i]
		if t.Hidden() {
			continue
		}
		p := Placement{ThreadID: t.ID, Status: t.Status, Unhighlighted: t.Unhighlighted, Kind: t.Target.Kind}
		if t.Target.IsZero() {
			p.Kind = "text"
			p.Before = locateText(t.Anchor, before)
			p.After = p.Before
			if before.Revision != after.Revision {
				p.After = locateText(t.Anchor, after)
			}
		} else {
			if left == nil {
				left = artifact.Build(path, before.Markdown, before.Assets)
				right = left
				if before.Revision != after.Revision || !slices.Equal(before.Images, after.Images) {
					right = artifact.Build(path, after.Markdown, after.Assets)
				}
			}
			// An older selection's original source might be available only
			// now. Check it before trusting its purported semantic identity.
			if t.Anchor.Revision == before.Revision && left.ValidateOriginal(t.Target, t.Anchor) != nil ||
				before.Revision != after.Revision && t.Anchor.Revision == after.Revision && right.ValidateOriginal(t.Target, t.Anchor) != nil {
				return nil, errors.New("invalid review: artifact selection does not match original source")
			}
			p.Before = left.Locate(t.Target)
			p.After = p.Before
			if left != right {
				p.After = right.Locate(t.Target)
			}
		}
		p.Change = placementChange(p.Before, p.After)
		// Detached selections can contain source or image evidence from a
		// third, unselected revision. Only quote a verified displayed range.
		if p.Before.State == "attached" || p.After.State == "attached" {
			p.Target = t.Target
			p.Quote = selectedQuote(before.Markdown, p.Before, t.Anchor.Quote)
			if p.Quote == "" {
				p.Quote = selectedQuote(after.Markdown, p.After, t.Anchor.Quote)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func selectedQuote(source []byte, l anchor.Location, quote string) string {
	if l.State == "attached" && string(source[*l.Start:*l.End]) == quote {
		return artifact.CurrentQuote(source, l)
	}
	return ""
}

func locateText(a anchor.Anchor, side Side) anchor.Location {
	l := a.Locate(side.Markdown, side.Revision)
	switch l.State {
	case "ambiguous":
		l.Reason = "multiple matches for selected text"
	case "detached":
		l.Reason = "selected text or context could not be verified"
	}
	return l
}

func placementChange(before, after anchor.Location) string {
	switch {
	case before.State == "ambiguous" || after.State == "ambiguous":
		return "ambiguous"
	case before.State == "attached" && after.State == "attached":
		if *before.Start == *after.Start && *before.End == *after.End {
			return "unchanged"
		}
		return "moved"
	case before.State == "attached":
		return "lost"
	case after.State == "attached":
		return "regained"
	default:
		return "detached"
	}
}
