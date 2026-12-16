package session

import (
	"encoding/json"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

// A projected review can add a control for every thread and message. The
// source inventory is independently bounded even on a full review.
const projectionRecords = 2*review.MaxSharedRecords + artifact.MaxArtifacts + artifact.MaxElements

// Detect a field (including null) without copying its contents.
type fieldPresent bool

func (p *fieldPresent) UnmarshalJSON([]byte) error {
	*p = true
	return nil
}

// Ordinary single-file reviews need not fit the workspace discussion budget.
// Bound just the inventory before an array can allocate a large typed slice.
type inventoryPresent bool

func (p *inventoryPresent) UnmarshalJSON(data []byte) error {
	*p = true
	const limit = artifact.MaxArtifacts + artifact.MaxElements
	if len(data) >= 2*limit {
		return review.CheckRecordLimit(data, limit)
	}
	return nil
}

// A missing start cannot be distinguished from byte zero after decoding.
func checkProjectionField(field string, value any) error {
	if field == "sha256" && value == "" {
		return ErrAccess
	}
	keys, ok := value.(map[string]bool)
	if !ok {
		return nil
	}
	switch field {
	case "":
		if keys["artifacts"] && (!keys["document_id"] || !keys["markdown"]) {
			return ErrAccess
		}
	case "artifacts", "elements":
		if !keys["start"] || !keys["end"] || !keys["key"] || !keys["description"] {
			return ErrAccess
		}
	case "anchor":
		if !keys["start"] {
			return ErrAccess
		}
	case "image":
		if !keys["path"] || !keys["sha256"] {
			return ErrAccess
		}
	}
	return nil
}

// Keep older, text-only results readable. A response containing a target
// must have exactly one interpretation, including its enclosing fields.
type actionResponse struct{ out *Result }

func (r actionResponse) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, r.out); err != nil || r.out.Thread == nil || r.out.Thread.Target.IsZero() {
		return err
	}
	return strictjson.Decode(data, r.out, checkProjectionField)
}

func (v *View) hasTargets() bool {
	for i := range v.Threads {
		if !v.Threads[i].Target.IsZero() {
			return true
		}
	}
	return false
}

// Validate the complete authorized projection before filtering it. An older
// text-only listener has no inventory; never synthesize choices on its behalf.
func (s remoteSession) checkProjection(v *View) (*artifact.Index, error) {
	var index *artifact.Index
	var source []byte
	if v.Artifacts != nil || v.hasTargets() {
		source = []byte(v.Markdown)
		// openDocument already checked the revision for presentations.
		if v.Path == "" || strings.TrimSpace(v.Instance) == "" || v.HTML != "" ||
			v.Presentation == nil && v.Revision != (document.Snapshot{Markdown: source}).Revision() {
			return nil, ErrAccess
		}
		if s.workspace {
			for i := range v.Artifacts {
				if v.Artifacts[i].Image != (artifact.Image{}) {
					return nil, ErrAccess
				}
			}
		}
		var err error
		index, err = artifact.FromEntries(v.Path, source, v.Artifacts)
		if err != nil {
			return nil, ErrAccess
		}
	}
	for i := range v.Threads {
		t := &v.Threads[i]
		if err := s.checkLocation(t); err != nil {
			return nil, err
		}
		if t.Target.IsZero() {
			continue
		}
		if v.DocumentID == "" || !t.validTarget() {
			return nil, ErrAccess
		}
		loc := index.Locate(t.Target)
		if !sameLocation(t.Location, loc) || t.CurrentQuote != artifact.CurrentQuote(source, loc) {
			return nil, ErrAccess
		}
		if a := t.Anchor; a.Revision == v.Revision {
			if a.Start > len(v.Markdown)-len(a.Quote) || !strings.HasPrefix(v.Markdown[a.Start:], a.Quote) ||
				loc.State == "attached" && (*loc.Start != a.Start || *loc.End != a.Start+len(a.Quote)) {
				return nil, ErrAccess
			}
		}
	}
	return index, nil
}

func sameLocation(got, want anchor.Location) bool {
	if got.State != want.State || got.Reason != want.Reason {
		return false
	}
	if want.State == "attached" {
		return got.Start != nil && got.End != nil && *got.Start == *want.Start && *got.End == *want.End
	}
	return got.Start == nil && got.End == nil
}

func (t *Thread) validTarget() bool {
	if t.ValidateTarget() != nil || t.ID == "" || t.Author == "" || t.CreatedAt.IsZero() || t.Status != "open" && t.Status != "resolved" ||
		len(t.Controls) != len(t.Messages)+1 || t.Controls[0].ID != t.ID || t.Controls[0].Guard == "" {
		return false
	}
	for i := range t.Messages {
		m, c := &t.Messages[i], &t.Controls[i+1]
		if m.ID == "" || c.ID != m.ID || c.Guard == "" || m.Deleted != (m.Body == "") {
			return false
		}
	}
	return true
}

// Unlike snapshots, mutation responses have no source. Check the returned
// binding, original selection, location shape and same-revision evidence.
func (s remoteSession) checkTargetResult(a *Action, r *Result) error {
	t := r.Thread
	if t.Target.IsZero() {
		if !a.Target.IsZero() {
			return ErrAccess
		}
		return nil
	}
	if !t.validTarget() || r.Revision != a.Revision {
		return ErrAccess
	}
	switch a.Op {
	case "comment":
		if t.Target != a.Target || r.Instance != a.Instance || t.Anchor.Revision != a.Revision || t.Location.State != "attached" ||
			len(t.Messages) != 1 || t.Messages[0].Body != a.Body || a.Author != "" && t.Author != a.Author {
			return ErrAccess
		}
	case "reply":
		last := &t.Messages[len(t.Messages)-1]
		if t.ID != a.ID || len(t.Messages) < 2 || last.Body != a.Body || a.Author != "" && last.Author != a.Author {
			return ErrAccess
		}
	case "resolve", "reopen", "assign", "unassign", "unhighlight":
		if t.ID != a.ID {
			return ErrAccess
		}
	case "edit", "delete", "undo":
		found := a.Op == "undo" && a.ID == t.ID
		for i := range t.Messages {
			if t.Messages[i].ID == a.ID {
				found = true
				break
			}
		}
		if !found {
			return ErrAccess
		}
	default:
		return ErrAccess
	}
	l := t.Location
	switch l.State {
	case "attached":
		if l.Reason != "" || t.CurrentQuote == "" || len(t.CurrentQuote) > 512 || s.workspace && t.Target.Kind == "region" {
			return ErrAccess
		}
		if original := t.Anchor; original.Revision == r.Revision {
			start, end := 0, len(original.Quote)
			quote := artifact.CurrentQuote([]byte(original.Quote), anchor.Location{State: "attached", Start: &start, End: &end})
			if *l.Start != original.Start || *l.End != original.Start+end || t.CurrentQuote != quote {
				return ErrAccess
			}
		}
	case "detached", "ambiguous":
		if l.Reason == "" || l.Start != nil || l.End != nil || t.CurrentQuote != "" {
			return ErrAccess
		}
	default:
		return ErrAccess
	}
	return nil
}
