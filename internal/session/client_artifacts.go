package session

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
	"github.com/astrojerms/doct/internal/technical"
)

// Keep the stored record budget separate from each derived projection.
// Extra work on a full review must fit without also allowing larger arrays
// of untrusted threads, messages or suggestions.
func projectionSchema(shared bool) strictjson.Preflight {
	schema := strictjson.Preflight{IDMaps: []string{"address_state", "addressed_by"}, MaxDepth: 7, MaxFields: 32}
	const n = review.MaxSharedRecords
	questions := question.MaxQuestions
	options, recommendations := questions*question.MaxOptions, questions*question.MaxOptions
	base, controls, groups := n, n, n
	inventory := artifact.MaxArtifacts + artifact.MaxElements
	// Each record contributes at most two items (including placement)
	// or one decided entry. Each group lists each kind at most once.
	items, kinds := 2*n, len(workKinds)*n
	// At most one map key per record, and up to three reverse links per
	// report: feedback, suggestion and the pending suggestion's work item.
	evidence := 4 * n
	schema.Record = func(field string) error {
		if !shared && field != "questions" && field != "options" && field != "recommend" {
			return nil
		}
		var remaining *int
		switch field {
		case "questions":
			remaining = &questions
		case "options":
			remaining = &options
		case "recommend":
			remaining = &recommendations
		case "threads", "messages", "suggestions", "trash", "value":
			remaining = &base
		case "controls":
			remaining = &controls
		case "artifacts", "elements":
			remaining = &inventory
		case "work":
			remaining = &groups
		case "items", "decided":
			remaining = &items
		case "kinds":
			remaining = &kinds
		case "address_state", "addressed_by":
			remaining = &evidence
		default:
			return ErrAccess
		}
		if *remaining == 0 {
			return ErrAccess
		}
		*remaining--
		return nil
	}
	return schema
}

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

// Only an absent applied revision denotes a legacy acceptance. The typed
// decoder alone cannot distinguish absence from an empty string or null.
func checkDecisionField(field string, value any) error {
	if field == "applied_revision" && value == "" {
		return ErrAccess
	}
	return nil
}

// Older text-only listeners can include browser fields outside today's
// source schema. Check for ambiguous decisions without rejecting those fields.
func checkTextEvidence(data []byte) error {
	schema := projectionSchema(false)
	schema.IDMaps = append(schema.IDMaps, "comment_html")
	return schema.Check(data, func(field string, value any) error {
		// A listener without question support cannot have answer evidence.
		if field == "answer" || field == "answer_selection" {
			return ErrAccess
		}
		return checkDecisionField(field, value)
	})
}

// A missing start cannot be distinguished from byte zero after decoding.
func checkProjectionField(field string, value any) error {
	if (field == "sha256" || field == "suggestion_id" || field == "type" || field == "question_scan") && value == "" {
		return ErrAccess
	}
	// JSON decoding into an int would normalize negative zero.
	if n, ok := value.(float64); ok && n == 0 && math.Signbit(n) && (field == "min" || field == "max") {
		return ErrAccess
	}
	keys, ok := value.(map[string]bool)
	if !ok {
		return checkDecisionField(field, value)
	}
	switch field {
	case "":
		if keys["questions"] != keys["question_scan"] || (keys["artifacts"] || keys["questions"]) && (!keys["document_id"] || !keys["markdown"]) {
			return ErrAccess
		}
	case "questions":
		if !keys["start"] {
			return ErrAccess
		}
	case "answer_selection":
		if !keys["start"] || !keys["end"] || !keys["revision"] || !keys["stale"] {
			return ErrAccess
		}
	case "presentation":
		if keys["submission_key"] {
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

func checkLegacyProjectionField(field string, value any) error {
	if field == "artifacts" {
		if keys, ok := value.(map[string]bool); ok && (keys["format"] || keys["preview_reason"]) {
			return ErrAccess
		}
	}
	return checkProjectionField(field, value)
}

// Keep older, text-only results readable. A response containing a target or
// address must have exactly one interpretation, including its enclosing fields.
type actionResponse struct{ out *Result }

func (r actionResponse) UnmarshalJSON(data []byte) error {
	var mode struct {
		Thread struct {
			Target          fieldPresent `json:"target"`
			AnswerSelection fieldPresent `json:"answer_selection"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(data, &mode); err != nil {
		return err
	}
	if !mode.Thread.Target && !mode.Thread.AnswerSelection {
		if err := json.Unmarshal(data, r.out); err != nil || r.out.Thread == nil {
			return err
		}
		if !r.out.Thread.hasAddress() {
			if len(r.out.Thread.Suggestions) != 0 || len(r.out.Thread.Messages) != 0 {
				return checkTextEvidence(data)
			}
			return nil
		}
	}
	return projectionSchema(false).Decode(data, r.out, checkProjectionField)
}

func (t *Thread) hasAddress() bool {
	for i := range t.Messages {
		if t.Messages[i].Address != nil {
			return true
		}
	}
	return false
}

func (v *View) hasAddresses() bool {
	for i := range v.Threads {
		if v.Threads[i].hasAddress() {
			return true
		}
	}
	return false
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
func (s remoteSession) checkProjection(v *View, technicalArtifacts, htmlArtifacts bool) (*artifact.Index, error) {
	var index *artifact.Index
	var source []byte
	modernIndex := technicalArtifacts
	if !markdown.IsDocument(v.Path) {
		modernIndex = htmlArtifacts
	}
	needIndex := technicalArtifacts || modernIndex || v.Artifacts != nil || v.hasTargets()
	if needIndex || v.Questions != nil || v.QuestionScan != "" || v.hasAddresses() {
		source = []byte(v.Markdown)
		// openDocument already checked the revision for presentations.
		if v.Presentation == nil && v.Revision != (document.Snapshot{Markdown: source}).Revision() {
			return nil, ErrAccess
		}
	}
	if err := v.checkQuestions(source); err != nil {
		return nil, err
	}
	if needIndex {
		if v.Path == "" || strings.TrimSpace(v.Instance) == "" || v.HTML != "" {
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
		if modernIndex {
			index, err = artifact.FromEntries(v.Path, source, v.Artifacts)
		} else {
			index, err = artifact.FromLegacyEntries(v.Path, source, v.Artifacts)
		}
		if err != nil {
			return nil, ErrAccess
		}
	}
	// Derived evidence and work are recomputed from the validated threads.
	v.Work = nil
	hasAnswers := false
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.AnswerSelection != nil {
			if v.QuestionScan == "" {
				return nil, ErrAccess
			}
			hasAnswers = true
		}
		if err := t.checkAnswer(v.Revision, source, v.QuestionInventory()); err != nil {
			return nil, err
		}
		if err := s.checkLocation(t); err != nil {
			return nil, err
		}
		if err := t.checkEvidence(v.Revision, source); err != nil {
			return nil, err
		}
		if t.Target.IsZero() {
			continue
		}
		if v.DocumentID == "" || !t.validTarget() || !technicalArtifacts && technical.Member(t.Target.Kind) ||
			!htmlArtifacts && artifact.IsHTML(t.Target.Artifact.Kind) {
			return nil, ErrAccess
		}
		loc := index.Locate(t.Target)
		if !sameLocation(t.Location, loc) || t.CurrentQuote != artifact.CurrentQuote(source, loc) {
			return nil, ErrAccess
		}
		if t.Anchor.Revision == v.Revision && index.ValidateOriginal(t.Target, t.Anchor) != nil {
			return nil, ErrAccess
		}
	}
	if hasAnswers {
		if err := v.checkAnswerIDs(); err != nil {
			return nil, err
		}
	}
	return index, nil
}

func (t *Thread) checkEvidence(revision string, source []byte) error {
	for i := range t.Suggestions {
		if t.Suggestions[i].ValidateDecision() != nil {
			return ErrAccess
		}
	}
	if !t.hasAddress() {
		t.AddressState, t.AddressedBy = nil, nil
		return nil
	}
	// A mutation receipt has no source. Validate the link shape and its
	// targets there, but check byte boundaries only on a matching snapshot.
	sourceRevision := revision
	if source == nil {
		sourceRevision = ""
	}
	if t.ValidateAddresses(sourceRevision, source) != nil || strings.TrimSpace(t.ID) == "" {
		return ErrAccess
	}
	// A report can appear once under its feedback and once under a proposal.
	// Reject duplicate IDs before work can expand the same list at every copy.
	seen := make(map[string]bool, len(t.Messages)+len(t.Suggestions))
	seen[t.ID] = true
	for i := range t.Messages {
		id := t.Messages[i].ID
		if seen[id] || strings.TrimSpace(id) == "" {
			return ErrAccess
		}
		seen[id] = true
	}
	for i := range t.Suggestions {
		id := t.Suggestions[i].ID
		if seen[id] || strings.TrimSpace(id) == "" {
			return ErrAccess
		}
		seen[id] = true
	}
	t.deriveEvidence(revision)
	return nil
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
	return t.ValidateTarget() == nil && t.validControls()
}

func (t *Thread) validControls() bool {
	if t.ID == "" || t.Author == "" || t.CreatedAt.IsZero() || t.Status != "open" && t.Status != "resolved" ||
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

func sameOffset(a, b *int) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// Unlike snapshots, mutation responses have no source. Check the returned
// binding, original selection, location shape and same-revision evidence.
func (s remoteSession) checkTargetResult(a *Action, r *Result) error {
	t := r.Thread
	if t.Target.IsZero() {
		if !a.Target.IsZero() {
			return ErrAccess
		}
		if a.Op != "address" {
			return nil
		}
	} else if !t.validTarget() || r.Revision != a.Revision {
		return ErrAccess
	}
	switch a.Op {
	case "comment":
		if t.Target != a.Target || r.Instance != a.Instance || t.Anchor.Revision != a.Revision || t.Location.State != "attached" ||
			len(t.Messages) != 1 || t.Messages[0].Body != a.Body || a.Author != "" && t.Author != a.Author {
			return ErrAccess
		}
	case "reply", "address":
		if t.ID != a.ID || len(t.Messages) < 2 {
			return ErrAccess
		}
		last := &t.Messages[len(t.Messages)-1]
		if last.Body != a.Body || a.Author != "" && last.Author != a.Author {
			return ErrAccess
		}
		if a.Op == "address" {
			// Match the exact report and its digest against the returned
			// feedback, not the listener's derived evidence maps.
			e := last.Address
			if t.Status != "open" || r.Instance != a.Instance || r.Revision != a.Revision || e == nil ||
				e.MessageID != a.MessageID || e.Revision != a.Revision || e.SuggestionID != a.SuggestionID ||
				!sameOffset(e.Start, a.Start) || !sameOffset(e.End, a.End) || t.AddressState[last.ID] != review.AddressCurrent {
				return ErrAccess
			}
			if t.Target.IsZero() {
				return nil
			}
		}
	case "resolve", "reopen", "assign", "unassign", "unhighlight":
		if t.ID != a.ID {
			return ErrAccess
		}
	case "edit", "delete", "undo":
		if !a.targets(t) {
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
