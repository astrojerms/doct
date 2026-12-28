package session

import (
	"encoding/json"
	"net/netip"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// Presentation identifies the live conversation. Author is the presenter,
// not an authenticated identity or the reviewer composing a submission.
type Presentation struct {
	ReviewID string `json:"review_id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Finished bool   `json:"finished"`
	Cursor   int    `json:"cursor"`
	// Browser snapshots only; the last two identify a protected reviewer.
	SubmissionKey string        `json:"submission_key,omitempty"`
	ReviewerID    string        `json:"reviewer_id,omitempty"`
	CanFinish     *bool         `json:"can_finish,omitempty"`
	Host          *HostActivity `json:"host,omitempty"`
}

// HostActivity is listener-local evidence, not presence or a delivery receipt.
// A nil Host denotes manual operation. Disconnection has no position.
type HostActivity struct {
	Phase  string `json:"phase"`
	Cursor int    `json:"cursor"`
}

func (h HostActivity) MarshalJSON() ([]byte, error) {
	if h.Phase == "disconnected" {
		return []byte(`{"phase":"disconnected"}`), nil
	}
	type wire HostActivity
	return json.Marshal(wire(h)) // Include zero when waiting before the first send.
}

// ValidFor checks a worker's position against one presentation's consecutive
// deliveries. A finish can follow outstanding work but isn't itself a submission.
func (h HostActivity) ValidFor(cursor int, finished bool) bool {
	if h.Cursor < 0 || h.Cursor > cursor || finished && h.Cursor == cursor {
		return false
	}
	switch h.Phase {
	case "waiting":
		return true
	case "reviewing", "responding":
		return h.Cursor > 0
	}
	return false
}

func validDisplay(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

func (p Presentation) valid() bool {
	return review.ValidReviewID(p.ReviewID) && validDisplay(p.Author, MaxActorBytes) && validDisplay(p.Title, MaxActorBytes) &&
		p.Cursor >= 0 && p.Cursor <= review.MaxSharedRecords && (!p.Finished || p.Cursor > 0) &&
		(p.Host == nil || p.Host.Phase == "disconnected" || p.Host.ValidFor(p.Cursor, p.Finished))
}

// PresentedView projects the discussion and submission state from one checked
// snapshot. Never trust a cached cursor or disclose the store's directory.
func PresentedView(store *review.Store, access review.Access, meta Presentation) (View, error) {
	return PresentedViewWithAssets(store, access, meta, nil)
}

// PresentedViewWithAssets uses this listener's grants, never a registration's.
func PresentedViewWithAssets(store *review.Store, access review.Access, meta Presentation, images asset.Set) (View, error) {
	switch access.Role {
	case "", "open":
	case "reader", "commenter":
		if access.DocumentID == "" {
			return View{}, ErrAccess
		}
	default:
		return View{}, ErrAccess
	}
	if access.Agent || access.SourceWrite {
		return View{}, ErrAccess
	}
	s, err := readBoundSnapshot(store, access, images)
	if err != nil {
		return View{}, err
	}
	meta.Cursor, meta.Finished = s.file.DeliveryState(meta.ReviewID)
	if !meta.valid() || !validDisplay(s.file.DocumentID, 256) {
		return View{}, ErrInvalid
	}
	v, err := s.boundView(ThreadFilter{}, access)
	if err != nil {
		return View{}, err
	}
	v.Path = filepath.Base(v.Path)
	v.Presentation = &meta
	return v, nil
}

// Presentations are announced as numeric loopback HTTP origins. Never send a
// draft to a DNS name, a workspace route or a credentialed server.
func (s remoteSession) presentationTarget() bool {
	return !s.workspace && s.token == "" && loopbackOrigin(s.base)
}

func loopbackOrigin(base string) bool {
	host, ok := strings.CutPrefix(base, "http://")
	if !ok {
		return false
	}
	addr, err := netip.ParseAddrPort(host)
	return err == nil && addr.Port() != 0 && addr.Addr().Zone() == "" && addr.Addr().IsLoopback()
}

type documentGuard struct {
	Revision     string        `json:"revision"`
	Instance     string        `json:"instance"`
	Actor        *Actor        `json:"actor"`
	DocumentID   string        `json:"document_id"`
	Presentation *Presentation `json:"presentation"`
}

// Ordinary single-file reviews do not have workspace size limits. Detect
// presentations (even explicit null) before decoding any discussion records.
type openDocument struct {
	out       any
	technical bool
}

func (r openDocument) UnmarshalJSON(data []byte) error {
	check := checkProjectionField
	if !r.technical {
		check = checkLegacyProjectionField
	}
	var mode struct {
		Presentation fieldPresent     `json:"presentation"`
		Artifacts    inventoryPresent `json:"artifacts"`
		Questions    fieldPresent     `json:"questions"`
		QuestionScan fieldPresent     `json:"question_scan"`
	}
	if err := json.Unmarshal(data, &mode); err != nil {
		return err
	}
	if !mode.Presentation {
		v, full := r.out.(*View)
		if !full {
			return json.Unmarshal(data, r.out)
		}
		// Older listeners may include additional browser fields. Artifact
		// targets and address evidence always require strict decoding.
		if !r.technical && !bool(mode.Artifacts) && !bool(mode.Questions || mode.QuestionScan) {
			if err := json.Unmarshal(data, v); err != nil {
				return err
			}
			if !v.hasTargets() && !v.hasAddresses() {
				if len(v.Threads) != 0 {
					return checkTextEvidence(data)
				}
				return nil
			}
		}
		return projectionSchema(false).Decode(data, v, check)
	}
	var v View
	var hostCursor bool
	if err := projectionSchema(true).Decode(data, &v, func(field string, value any) error {
		keys, _ := value.(map[string]bool)
		switch field {
		case "":
			if !keys["markdown"] {
				return ErrAccess
			}
		case "presentation":
			if !keys["finished"] || !keys["cursor"] {
				return ErrAccess
			}
		case "host":
			hostCursor = keys["cursor"]
		}
		return check(field, value)
	}); err != nil {
		return err
	}
	if v.Presentation == nil || !v.Presentation.valid() || !validDisplay(v.DocumentID, 256) || !validDisplay(v.Instance, 256) ||
		v.Actor != nil || v.Threads == nil || v.Path == "" || filepath.Base(v.Path) != v.Path || len(v.Markdown) > review.MaxSharedBytes ||
		v.Revision != (document.Snapshot{Markdown: []byte(v.Markdown)}).Revision() {
		return ErrAccess
	}
	if h := v.Presentation.Host; h != nil && hostCursor == (h.Phase == "disconnected") {
		return ErrAccess
	}
	if g, ok := r.out.(*documentGuard); ok {
		*g = documentGuard{Revision: v.Revision, Instance: v.Instance, DocumentID: v.DocumentID, Presentation: v.Presentation}
	} else {
		*r.out.(*View) = v
	}
	return nil
}
