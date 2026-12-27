package insight

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	md "github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

// ChangedSection contains only directly owned bytes, up to the next heading
// of any rank. A child edit never repeats a potentially large parent section.
type ChangedSection struct {
	Section
	Markdown string `json:"markdown"`
}

// Delta reports new and changed records in current source or review order.
// Removals are IDs in prior order. Order lists are only needed when surviving
// records change relative order without necessarily changing their content.
type Delta struct {
	Path            string           `json:"path"`
	Revision        string           `json:"revision"`
	DocumentID      string           `json:"document_id"`
	Cursor          string           `json:"cursor"`
	Sections        []ChangedSection `json:"sections"`
	Threads         []session.Thread `json:"threads"`
	RemovedSections []string         `json:"removed_sections"`
	RemovedThreads  []string         `json:"removed_threads"`
	SectionOrder    []string         `json:"section_order,omitempty"`
	ThreadOrder     []string         `json:"thread_order,omitempty"`
}

// The cursor stores only identity and content fingerprints, never document or
// discussion text. The checksum detects damaged tokens, not hostile edits.
type cursor struct {
	DocumentID string   `json:"d"`
	Sections   []record `json:"s"`
	Threads    []record `json:"t"`
}

type record struct {
	ID   string `json:"i"`
	Hash []byte `json:"h"`
}

func fingerprint(id string, data []byte) record {
	hash := sha256.Sum256(data)
	return record{ID: id, Hash: hash[:]}
}

func (c cursor) encode() string {
	payload, _ := json.Marshal(c) // strings and bytes only
	sum := sha256.Sum256(payload)
	return "v1." + base64.RawURLEncoding.EncodeToString(append(payload, sum[:]...))
}

func valid(records []record) bool {
	if records == nil {
		return false
	}
	seen := make(map[string]bool, len(records))
	for _, r := range records {
		if strings.TrimSpace(r.ID) == "" || seen[r.ID] || len(r.Hash) != sha256.Size {
			return false
		}
		seen[r.ID] = true
	}
	return true
}

func decode(since, documentID string) (cursor, error) {
	if since == "" {
		return cursor{}, nil
	}
	var c cursor
	body, ok := strings.CutPrefix(since, "v1.")
	// Require the canonical encoding, including exact fields, version and
	// checksum. In particular, don't turn an invalid cursor into a full read.
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if !ok || err != nil || len(raw) <= sha256.Size || json.Unmarshal(raw[:len(raw)-sha256.Size], &c) != nil ||
		!valid(c.Sections) || !valid(c.Threads) || c.encode() != since {
		return cursor{}, errors.New("invalid changes cursor")
	}
	if documentID != "" && c.DocumentID != documentID {
		return cursor{}, errors.New("changes cursor is for a different document")
	}
	return c, nil
}

// Changes compares a complete view to a portable cursor. An empty cursor
// requests a full, non-overlapping snapshot.
func Changes(v session.View, since string) (Delta, error) {
	previous, err := decode(since, "")
	if err != nil {
		return Delta{}, err
	}
	d, _, err := previous.compare(v)
	return d, err
}

// ChangesBound checks the baseline before reading a workspace document.
// Unlike a file, a bound review cannot change identity or be uninitialized.
func ChangesBound(ctx context.Context, doc *workspace.Document, since string) (Delta, error) {
	previous, err := decode(since, doc.DocumentID())
	if err != nil {
		return Delta{}, err
	}
	v, err := doc.Read(ctx)
	if err != nil {
		return Delta{}, err
	}
	d, _, err := previous.compare(v)
	return d, err
}

func (previous cursor) compare(v session.View) (Delta, cursor, error) {
	var parts []Section
	if md.IsDocument(v.Path) {
		parts = split(v.Markdown)
	} else if v.Markdown != "" {
		// HTML has no Markdown sections. Keep exact source changes in the
		// existing unheaded region without deriving a heading from the text.
		parts = []Section{{ID: "preamble", End: len(v.Markdown)}}
	}
	current := cursor{
		DocumentID: v.DocumentID,
		Sections:   make([]record, len(parts)),
		Threads:    make([]record, len(v.Threads)),
	}
	for i, p := range parts {
		current.Sections[i] = fingerprint(p.ID, []byte(v.Markdown[p.Start:p.End]))
	}
	for i := range v.Threads {
		// Fingerprint the same visible thread we send, including placement
		// and available actions. Losing undo on purge is itself a change.
		data, err := json.Marshal(&v.Threads[i])
		if err != nil {
			return Delta{}, cursor{}, err
		}
		current.Threads[i] = fingerprint(v.Threads[i].ID, data)
	}
	d := Delta{
		Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Cursor: current.encode(),
		Sections: []ChangedSection{}, Threads: []session.Thread{},
	}
	d.RemovedSections, d.SectionOrder = diff(previous.Sections, current.Sections, func(i int) {
		p := parts[i]
		d.Sections = append(d.Sections, ChangedSection{Section: p, Markdown: v.Markdown[p.Start:p.End]})
	})
	d.RemovedThreads, d.ThreadOrder = diff(previous.Threads, current.Threads, func(i int) {
		d.Threads = append(d.Threads, v.Threads[i])
	})
	return d, current, nil
}

func diff(before, after []record, changed func(int)) (removed, order []string) {
	positions := make(map[string]int, len(before))
	for i, r := range before {
		positions[r.ID] = i
	}
	last := -1
	for i, r := range after {
		j, exists := positions[r.ID]
		if !exists || !bytes.Equal(before[j].Hash, r.Hash) {
			changed(i)
		}
		if exists {
			if j < last && order == nil {
				order = make([]string, len(after))
				for k := range after {
					order[k] = after[k].ID
				}
			}
			last = j
			delete(positions, r.ID)
		}
	}
	removed = make([]string, 0, len(positions))
	for _, r := range before {
		if _, exists := positions[r.ID]; exists {
			removed = append(removed, r.ID)
		}
	}
	return removed, order
}
