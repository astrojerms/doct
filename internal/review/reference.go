package review

import (
	"crypto/sha256"
	"errors"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
)

const referencePrefix = "doct:v1:"

// ThreadReference names one selection, not the state of the conversation.
// Its three digests identify a review, exact Markdown bytes and a thread with
// its stored selection. Neither a reference nor a digest grants access.
type ThreadReference struct {
	document, revision, selection string
}

// The v1 preimage is compact encoding/json.Marshal output in this field
// order, including the existing anchor and v5 target wire formats. Use the
// stored anchor even on a later revision; never hash a projected placement,
// discussion guard, history or messages. See TestReferenceV1.
func selectionDigest(t *Thread) string {
	return stateDigest(struct {
		ID            string          `json:"id"`
		OriginalQuote string          `json:"original_quote"`
		Anchor        anchor.Anchor   `json:"anchor"`
		Target        artifact.Target `json:"target,omitzero"`
	}{t.ID, t.OriginalQuote, t.Anchor, t.Target})
}

// Reference takes a thread from the caller's validated local snapshot and
// the current source revision. Hash opaque IDs without any normalization.
func Reference(documentID, revision string, t *Thread) (string, error) {
	if documentID == "" || !validDigest(revision) || t.Hidden() {
		return "", errors.New("reference requires a visible thread in an initialized review")
	}
	document := digest([]byte(documentID))
	return referencePrefix + strings.TrimPrefix(document, "sha256:") + ":" +
		strings.TrimPrefix(revision, "sha256:") + ":" + strings.TrimPrefix(selectionDigest(t), "sha256:"), nil
}

// ParseReference accepts exactly one canonical token, without a line ending
// or surrounding markup. Bound the input before splitting or copying it.
func ParseReference(token string) (ThreadReference, error) {
	rest, ok := strings.CutPrefix(token, referencePrefix)
	if ok && len(rest) == 3*2*sha256.Size+2 {
		d, rest, _ := strings.Cut(rest, ":")
		r, s, _ := strings.Cut(rest, ":")
		ref := ThreadReference{"sha256:" + d, "sha256:" + r, "sha256:" + s}
		if validDigest(ref.document) && validDigest(ref.revision) && validDigest(ref.selection) {
			return ref, nil
		}
	}
	return ThreadReference{}, errors.New("invalid discussion reference: expected doct:v1: followed by three colon-separated lowercase SHA-256 digests")
}

// Find borrows the matching visible thread from the same validated local
// snapshot, before the caller projects its current location and controls.
func (ref ThreadReference) Find(f *File, revision string) (*Thread, error) {
	if f.DocumentID == "" || digest([]byte(f.DocumentID)) != ref.document {
		return nil, errors.New("reference does not match this review")
	}
	if revision != ref.revision {
		return nil, errors.New("reference does not match this Markdown revision")
	}
	var match *Thread
	for i := range f.Threads {
		t := &f.Threads[i]
		if t.Hidden() || selectionDigest(t) != ref.selection {
			continue
		}
		if match != nil {
			return nil, errors.New("ambiguous discussion reference")
		}
		match = t
	}
	if match == nil {
		return nil, errors.New("referenced thread is missing, hidden or has a different selection")
	}
	return match, nil
}
