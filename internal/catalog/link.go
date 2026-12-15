package catalog

import (
	"crypto/sha256"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const maxFragment = 4096

var (
	ErrInvalidLink = errors.New("invalid workspace link")
	ErrUnavailable = errors.New("workspace target unavailable")
)

// Target is a reference, never authority or a pathname. Only passage links
// bind a revision; discussions and messages survive edits and relocation.
type Target struct {
	Kind       string `json:"kind"`
	DocumentID string `json:"document_id"`
	ThreadID   string `json:"thread_id,omitempty"`
	MessageID  string `json:"message_id,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
}

func validRevision(revision string) bool {
	digest, ok := strings.CutPrefix(revision, "sha256:")
	return ok && len(digest) == 2*sha256.Size && strings.Trim(digest, "0123456789abcdef") == ""
}

// Legacy child IDs are opaque, not necessarily handles. Bound their size
// before escaping, not just after allocating a complete fragment.
func validChild(id string) bool {
	return len(id) <= maxFragment && utf8.ValidString(id) && strings.TrimSpace(id) != ""
}

func (t Target) valid(inferParent bool) bool {
	if !project.ValidID(t.DocumentID) {
		return false
	}
	if t.Kind == "passage" {
		return t.ThreadID == "" && t.MessageID == "" && validRevision(t.Revision) &&
			t.Start >= 0 && t.Start < t.End && t.End <= review.MaxSharedBytes
	}
	if t.Revision != "" || t.Start != 0 || t.End != 0 {
		return false
	}
	switch t.Kind {
	case "document":
		return t.ThreadID == "" && t.MessageID == ""
	case "thread":
		return validChild(t.ThreadID) && t.MessageID == ""
	case "message":
		return (inferParent && t.ThreadID == "" || validChild(t.ThreadID)) && validChild(t.MessageID)
	}
	return false
}

// Fragment encodes an identity without reading anything. Use Link to share
// a target from a freshly authorized view.
func (t Target) Fragment() (string, error) {
	if !t.valid(false) {
		return "", ErrInvalidLink
	}
	s := "#" + t.Kind + "?document=" + t.DocumentID
	switch t.Kind {
	case "thread", "message":
		s += "&thread=" + url.QueryEscape(t.ThreadID)
		if t.Kind == "message" {
			s += "&id=" + url.QueryEscape(t.MessageID)
		}
	case "passage":
		s += "&revision=" + url.QueryEscape(t.Revision) + "&start=" + strconv.Itoa(t.Start) + "&end=" + strconv.Itoa(t.End)
	}
	if len(s) > maxFragment {
		return "", ErrInvalidLink
	}
	return s, nil
}

// Parse accepts only a fragment, never an origin, route or file. Require one
// value per decoded name and exactly the fields for this target kind.
func Parse(fragment string) (Target, error) {
	if len(fragment) > maxFragment || !strings.HasPrefix(fragment, "#") {
		return Target{}, ErrInvalidLink
	}
	kind, raw, ok := strings.Cut(fragment[1:], "?")
	if !ok || strings.ContainsFunc(raw, func(r rune) bool {
		return r <= ' ' || r == 0x7f || r == '#' || r == '?' || r == ';'
	}) {
		return Target{}, ErrInvalidLink
	}
	for pair := range strings.SplitSeq(raw, "&") {
		if strings.Count(pair, "=") != 1 {
			return Target{}, ErrInvalidLink
		}
	}
	params, err := url.ParseQuery(raw)
	if err != nil {
		return Target{}, ErrInvalidLink
	}
	for _, values := range params {
		if len(values) != 1 {
			return Target{}, ErrInvalidLink
		}
	}
	t := Target{Kind: kind, DocumentID: params.Get("document")}
	fields := 1
	switch kind {
	case "thread", "message":
		t.ThreadID = params.Get("thread")
		fields++
		if kind == "message" {
			t.MessageID = params.Get("id")
			fields++
		}
	case "passage":
		t.Revision = params.Get("revision")
		t.Start, t.End = decimal(params.Get("start")), decimal(params.Get("end"))
		fields += 3
	}
	if len(params) != fields || !t.valid(false) {
		return Target{}, ErrInvalidLink
	}
	return t, nil
}

func decimal(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || strconv.Itoa(n) != s {
		return -1
	}
	return n
}

// Resolve checks a target against the current authorized snapshot. A caller
// creating a link by message ID alone can omit the parent; parsed links never
// omit it. A supplied parent is binding, even if the message exists elsewhere.
func Resolve(v session.View, t Target) (Target, error) {
	if t.DocumentID != v.DocumentID {
		return Target{}, ErrUnavailable
	}
	if !t.valid(true) {
		return Target{}, ErrInvalidLink
	}
	switch t.Kind {
	case "passage":
		if t.Revision != v.Revision {
			return Target{}, session.ErrStale
		}
		if t.End > len(v.Markdown) || !utf8.RuneStart(v.Markdown[t.Start]) ||
			t.End < len(v.Markdown) && !utf8.RuneStart(v.Markdown[t.End]) {
			return Target{}, ErrInvalidLink
		}
	case "thread", "message":
		for i := range v.Threads {
			thread := &v.Threads[i]
			if thread.Hidden() || t.ThreadID != "" && thread.ID != t.ThreadID {
				continue
			}
			if t.Kind == "thread" || visibleMessage(thread, t.MessageID) {
				t.ThreadID = thread.ID
				return t, nil
			}
		}
		return Target{}, ErrUnavailable
	}
	return t, nil
}

func visibleMessage(thread *session.Thread, id string) bool {
	for i := range thread.Messages {
		if m := &thread.Messages[i]; !m.Deleted && m.ID == id {
			return true
		}
	}
	return false
}

func Link(v session.View, t Target) (string, error) {
	t, err := Resolve(v, t)
	if err != nil {
		return "", err
	}
	return t.Fragment()
}

func Follow(v session.View, fragment string) (Target, error) {
	t, err := Parse(fragment)
	if err != nil {
		return Target{}, err
	}
	return Resolve(v, t)
}
