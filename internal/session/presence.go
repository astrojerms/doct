package session

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxPresenceRequest  = 4096
	MaxPresenceResponse = 256 << 10 // Includes worst-case JSON escaping of all names.
	MaxPresenceName     = 256
	MaxParticipants     = 128
	PresenceTTL         = 60 * time.Second
	PresenceInterval    = 5 * time.Second
)

// PresenceRequest is separate from review actions. An explicit empty ID
// guards an uninitialized review. ExpectedActor guards the displayed login;
// it never provides authority or determines a participant's name.
type PresenceRequest struct {
	Op            string  `json:"op"`
	Instance      string  `json:"instance"`
	DocumentID    *string `json:"document_id"`
	Name          string  `json:"name,omitempty"`
	ExpectedActor *Actor  `json:"expected_actor,omitempty"`
	Lease         string  `json:"lease,omitempty"`
}

// PresenceResult carries private renewal evidence only for the caller.
// Leave confirms just the instance and document, never a final list.
type PresenceResult struct {
	Instance     string        `json:"instance"`
	DocumentID   string        `json:"document_id"`
	Lease        string        `json:"lease,omitempty"`
	Participants []Participant `json:"participants,omitempty"`
}

type Participant struct {
	Name string `json:"name"`
	Self bool   `json:"self"`
}

func ValidPresenceName(name string) bool {
	return name != "" && len(name) <= MaxPresenceName && utf8.ValidString(name) && strings.TrimSpace(name) == name &&
		strings.IndexFunc(name, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029'
		}) < 0
}

func ValidPresenceLease(lease string) bool {
	return len(lease) == 64 && strings.Trim(lease, "0123456789abcdef") == ""
}
