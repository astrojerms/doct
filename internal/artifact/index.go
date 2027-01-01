package artifact

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/technical"
)

const (
	MaxArtifacts = markdown.MaxArtifacts
	// At most 64 Mermaid previews with 48 nodes and 80 edges each,
	// plus the independently bounded technical previews.
	MaxElements = 64*(48+80) + markdown.MaxTechnicalPreviews*technical.MaxElements
)

type Entry struct {
	Kind          string    `json:"kind"`
	Key           string    `json:"key"`
	Description   string    `json:"description"`
	Start         int       `json:"start"`
	End           int       `json:"end"`
	Target        Target    `json:"target,omitzero"`
	Reason        string    `json:"reason,omitempty"`
	Format        string    `json:"format,omitempty"`
	PreviewReason string    `json:"preview_reason,omitempty"`
	Elements      []Element `json:"elements,omitempty"`
	Image         Image     `json:"image,omitzero"`

	legacyDescription string
}

type Element struct {
	Kind        string `json:"kind"`
	Key         string `json:"key"`
	Description string `json:"description"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Target      Target `json:"target,omitzero"`
	Reason      string `json:"reason,omitempty"`
}

// Index borrows the snapshot's source bytes. Neither the source nor the
// entries returned by Entries may be modified during its lifetime.
type Index struct {
	source     []byte
	revision   func() string
	entries    []Entry
	parents    map[Ref]int
	paths      map[int]string
	incomplete bool
}

func (idx *Index) Entries() []Entry { return idx.entries }

func anonymousKey(b *markdown.Artifact, source []byte) string {
	switch b.Kind {
	case "image":
		return hash([]byte(b.Path))
	case "table", "code":
		return hash(source[b.Start:b.End])
	default:
		if b.Signature != "" {
			return "sha256:" + b.Signature
		}
		return ""
	}
}

// Build indexes bounded reviewable constructs from the original source,
// never from the rendered preview or selected text.
func Build(path string, source []byte, images asset.Set) *Index {
	if !markdown.IsDocument(path) {
		return buildHTML(source)
	}
	return build(path, source, images, markdown.Artifacts)
}

func newIndex(source []byte) *Index {
	return &Index{
		source:   source,
		revision: sync.OnceValue(document.Snapshot{Markdown: source}.Revision),
		entries:  []Entry{},
	}
}

func build(path string, source []byte, images asset.Set, scan func([]byte, asset.Set) ([]markdown.Artifact, bool)) *Index {
	idx := newIndex(source)
	if !markdown.IsDocument(path) {
		return idx
	}
	blocks, complete := scan(source, images)
	idx.incomplete = !complete
	if len(blocks) == 0 {
		return idx
	}
	idx.entries = make([]Entry, len(blocks))
	idx.parents = make(map[Ref]int, len(blocks))
	idx.paths = make(map[int]string)
	// Names are document-wide, even across incompatible kinds. Count hints
	// from conflicting and unsupported constructs before admitting any choice.
	names := make(map[string]int)
	// A newly named original still competes with an anonymous copy. Only
	// discussions made with a unique authored name can distinguish the two.
	structures := make(map[Ref]int)
	overflow := false
	for i := range blocks {
		b := &blocks[i]
		for _, name := range b.Names {
			if name != "" {
				names[name]++
			}
		}
		overflow = overflow || b.Overflow
		e := &idx.entries[i]
		key := anonymousKey(b, source)
		if key != "" {
			structures[Ref{Kind: b.Kind, Key: key}]++
		}
		if b.Name != "" {
			key = "id:" + b.Name
		} else if len(b.Names) > 0 {
			key = ""
		}
		*e = Entry{Kind: b.Kind, Key: key, Description: b.Description, Start: b.Start, End: b.End,
			Reason: b.Reason, Format: b.Format, PreviewReason: b.PreviewReason, legacyDescription: b.LegacyDescription}
	}
	for i := range blocks {
		b, e := &blocks[i], &idx.entries[i]
		ref := Ref{Kind: e.Kind, Key: e.Key}
		switch {
		case names[b.Name] > 1 || structures[ref] > 1:
			e.Reason = "ambiguous artifact"
		case !complete:
			e.Reason = "artifact inventory limit exceeded"
		case e.Reason != "": // Already unavailable; retain the preview diagnostic.
		case b.Name == "" && overflow && b.Signature != "":
			e.Reason = "diagram inventory limit exceeded"
		case e.Key == "":
			e.Reason = "unsupported artifact"
		default:
			e.Target = Target{Kind: "artifact", Artifact: ref}
			if b.Kind == "image" {
				idx.paths[i] = b.Path
				if b.SHA256 != "" {
					e.Image = Image{Path: b.Path, SHA256: b.SHA256}
				}
			}
		}
		if e.Key != "" {
			idx.parents[ref] = i
		}
		for _, name := range b.Names {
			if name != "" && names[name] > 1 {
				idx.parents[Ref{Kind: e.Kind, Key: "id:" + name}] = -1
			}
		}
		if len(b.Elements) == 0 {
			continue
		}
		e.Elements = make([]Element, len(b.Elements))
		for j, m := range b.Elements {
			item := &e.Elements[j]
			*item = Element{Kind: m.Kind, Key: m.Key, Description: m.Description, Start: m.Start, End: m.End, Reason: m.Reason}
			if e.Reason != "" {
				item.Reason = e.Reason
			} else if item.Reason == "" {
				item.Target = Target{Kind: item.Kind, Artifact: ref, Element: item.Key}
			}
		}
	}
	return idx
}

// LegacyEntries projects verified modern entries for readers that do not
// support technical fences. Nontechnical artifacts and whole-fence evidence
// are unchanged. The input remains borrowed from the modern index.
func LegacyEntries(entries []Entry) []Entry {
	for first := range entries {
		if entries[first].Format == "" {
			continue
		}
		projected := slices.Clone(entries)
		for i := first; i < len(projected); i++ {
			e := &projected[i]
			if e.Format != "" {
				e.Description = e.legacyDescription
				e.Format, e.PreviewReason, e.legacyDescription, e.Elements = "", "", "", nil
			}
		}
		return projected
	}
	return entries
}

// FromEntries re-derives all choices from source. The listener alone can
// attest to original image bytes; accept its evidence only for an exact,
// selectable reference, with a consistent digest for each admitted path.
func FromEntries(path string, source []byte, entries []Entry) (*Index, error) {
	return verifyEntries(Build(path, source, nil), entries)
}

// FromLegacyEntries verifies the old inventory without admitting technical
// members that the listener could not have supplied.
func FromLegacyEntries(path string, source []byte, entries []Entry) (*Index, error) {
	return verifyEntries(build(path, source, nil, markdown.LegacyArtifacts), entries)
}

func verifyEntries(idx *Index, entries []Entry) (*Index, error) {
	mismatch := errors.New("artifact inventory does not match source")
	if len(entries) != len(idx.entries) {
		return nil, mismatch
	}
	images := make(map[string]string)
	for i := range entries {
		got, want := &entries[i], &idx.entries[i]
		if got.Kind != want.Kind || got.Key != want.Key || got.Description != want.Description ||
			got.Start != want.Start || got.End != want.End || got.Target != want.Target || got.Reason != want.Reason ||
			got.Format != want.Format || got.PreviewReason != want.PreviewReason || !slices.Equal(got.Elements, want.Elements) {
			return nil, mismatch
		}
		if img := got.Image; img != (Image{}) {
			if img.Path == "" || img.Path != idx.paths[i] || !digest(img.SHA256) || images[img.Path] != "" && images[img.Path] != img.SHA256 {
				return nil, mismatch
			}
			images[img.Path] = img.SHA256
			want.Image = img
		}
	}
	return idx, nil
}

func unavailable(reason string) anchor.Location {
	state := "detached"
	if strings.Contains(reason, "ambiguous") {
		state = "ambiguous"
	}
	return anchor.Location{State: state, Reason: reason}
}

func attached(start, end int) anchor.Location {
	return anchor.Location{State: "attached", Start: &start, End: &end}
}

// Locate resolves the unique parent first, even when only one copy has a
// matching member. No previous start, label or quote participates in lookup.
func (idx *Index) Locate(t Target) anchor.Location {
	return idx.locate(t, true)
}

func (idx *Index) locate(t Target, verifyBytes bool) anchor.Location {
	if t.Validate() != nil {
		return unavailable("invalid artifact target")
	}
	i, found := idx.parents[t.Artifact]
	if !found {
		if idx.incomplete {
			return unavailable("artifact inventory limit exceeded")
		}
		return unavailable("missing or unsupported artifact")
	}
	if i < 0 {
		return unavailable("ambiguous artifact")
	}
	e := &idx.entries[i]
	if e.Reason != "" {
		return unavailable(e.Reason)
	}
	switch t.Kind {
	case "artifact":
		return attached(e.Start, e.End)
	case "region":
		if idx.paths[i] != t.Image.Path {
			return unavailable("changed image path")
		}
		if verifyBytes && e.Image == (Image{}) {
			return unavailable("unverified image")
		}
		if verifyBytes && t.Image != e.Image {
			return unavailable("changed image bytes")
		}
		return attached(e.Start, e.End)
	default:
		for j := range e.Elements {
			m := &e.Elements[j]
			if m.Kind == t.Kind && m.Key == t.Element {
				if m.Reason != "" {
					return unavailable(m.Reason)
				}
				return attached(m.Start, m.End)
			}
		}
		if technical.Member(t.Kind) {
			if e.PreviewReason != "" {
				return unavailable(e.PreviewReason)
			}
			return unavailable("missing technical member")
		}
		return unavailable("missing diagram element")
	}
}

// ValidateOriginal checks a stored selection, not its current placement.
// Only the reviewed revision can establish the exact parent, member and range.
// Image grants attest to today's bytes, never the bytes at selection time.
func (idx *Index) ValidateOriginal(t Target, a anchor.Anchor) error {
	if a.Revision != idx.revision() {
		return t.ValidateAnchor(a)
	}
	l := idx.locate(t, false)
	if l.State != "attached" || a.Start != *l.Start || a.Quote != string(idx.source[*l.Start:*l.End]) ||
		a.Before != 0 || a.After != 0 || a.Context != "" {
		return errors.New("artifact selection does not match reviewed source")
	}
	return nil
}

// Select derives original evidence from the checked, immutable snapshot.
func (idx *Index) Select(t Target, revision string) (anchor.Anchor, error) {
	l := idx.Locate(t)
	if l.State != "attached" {
		return anchor.Anchor{}, errors.New(l.Reason)
	}
	if revision != idx.revision() {
		return anchor.Anchor{}, errors.New("artifact revision does not match source")
	}
	return anchor.Anchor{Revision: revision, Start: *l.Start, Quote: string(idx.source[*l.Start:*l.End])}, nil
}

// Lookup checks one draft against an already validated view without parsing
// the document again. For repeated placements use Index.Locate.
func Lookup(entries []Entry, t Target) (start, end int, ok bool) {
	if t.Validate() != nil {
		return 0, 0, false
	}
	for i := range entries {
		e := &entries[i]
		if e.Target.Artifact != t.Artifact {
			continue
		}
		if t.Kind == "artifact" || t.Kind == "region" && t.Image == e.Image {
			return e.Start, e.End, true
		}
		for j := range e.Elements {
			if m := &e.Elements[j]; m.Target == t {
				return m.Start, m.End, true
			}
		}
		break
	}
	return 0, 0, false
}

// CurrentQuote is a display preview, never evidence for a mutation.
func CurrentQuote(source []byte, l anchor.Location) string {
	if l.State != "attached" || l.Start == nil || l.End == nil || *l.Start < 0 || *l.Start >= *l.End || *l.End > len(source) {
		return ""
	}
	b := source[*l.Start:*l.End]
	if len(b) <= 512 {
		return string(b)
	}
	end := 512 - len("…")
	for end > 0 && !utf8.RuneStart(b[end]) {
		end--
	}
	return string(b[:end]) + "…"
}
