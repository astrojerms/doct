package revision

import (
	"bytes"
	"maps"
	"slices"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/review"
)

type Side struct {
	Selector string    `json:"selector"`
	Revision string    `json:"revision"`
	Images   []Image   `json:"images"`
	Markdown []byte    `json:"-"`
	Assets   asset.Set `json:"-"`
}

type Comparison struct {
	Meta
	Before              Side          `json:"before"`
	After               Side          `json:"after"`
	Hunks               []Hunk        `json:"hunks"`
	Inline              []InlineEdit  `json:"inline"`
	Touched             Touched       `json:"touched"`
	ImageChanges        []ImageChange `json:"image_changes"`
	ImageChangesLimited bool          `json:"image_changes_limited,omitempty"`
	Placements          []Placement   `json:"placements"`
}

// Hunk starts at one-based line numbers on each side. Each block holds
// consecutive exact lines, including their LF or CRLF (if present).
type Hunk struct {
	Before int     `json:"before"`
	After  int     `json:"after"`
	Blocks []Block `json:"blocks"`
}

type Block struct {
	Kind string `json:"kind"` // context, remove, add
	Text string `json:"text"`
}

// ImageChange compares evidence by exact reference, never by inferred rename.
// Each side is a SHA-256 digest, "unavailable" or "absent".
type ImageChange struct {
	Path   string `json:"path"`
	Change string `json:"change"` // changed, unchanged, added, removed, unavailable
	Before string `json:"before"`
	After  string `json:"after"`
}

type Placement struct {
	ThreadID      string          `json:"thread_id"`
	Status        string          `json:"status"`
	Unhighlighted bool            `json:"unhighlighted,omitempty"`
	Kind          string          `json:"kind"`
	Quote         string          `json:"quote,omitempty"`
	Target        artifact.Target `json:"target,omitzero"`
	Change        string          `json:"change"` // moved, unchanged, lost, regained, ambiguous, detached
	Before        anchor.Location `json:"before"`
	After         anchor.Location `json:"after"`
}

func comparison(meta Meta, before, after Side, file *review.File) (Comparison, error) {
	if err := meta.checkAnswers(file, before.Revision, before.Markdown); err != nil {
		return Comparison{}, err
	}
	if after.Revision != before.Revision {
		if err := meta.checkAnswers(file, after.Revision, after.Markdown); err != nil {
			return Comparison{}, err
		}
	}
	placements, err := project(meta.Path, before, after, file)
	if err != nil {
		return Comparison{}, err
	}
	images, limited := compareImages(before, after)
	hunks, edits := Changes(before.Markdown, after.Markdown)
	return Comparison{
		Meta: meta, Before: before, After: after,
		Hunks: hunks, Inline: edits, Touched: TouchedSections(before.Markdown, after.Markdown, edits),
		ImageChanges: images, ImageChangesLimited: limited, Placements: placements,
	}, nil
}

func compareImages(before, after Side) ([]ImageChange, bool) {
	// Reserve every captured path first. Once full, continue checking those
	// already listed on both sides so no omission can look like a removal.
	const limit = 4096
	type evidence [2]string
	paths := make(map[string]evidence)
	sides := [2]Side{before, after}
	for i, side := range sides {
		for _, img := range side.Images {
			e := paths[img.Path]
			e[i] = img.SHA256
			paths[img.Path] = e
		}
	}
	limited := false
	for i, side := range sides {
		if i == 1 && before.Revision == after.Revision {
			// Both snapshots reference these paths. Only evidence can differ.
			for path, e := range paths {
				if e[1] == "" {
					e[1] = "unavailable"
					paths[path] = e
				}
			}
			break
		}
		if !bytes.Contains(side.Markdown, []byte("![")) {
			continue
		}
		for path := range markdown.ImageReferences(side.Markdown) {
			e, ok := paths[path]
			if !ok && len(paths) == limit {
				limited = true
				continue
			}
			if e[i] == "" {
				e[i] = "unavailable"
				paths[path] = e
			}
		}
	}
	changes := make([]ImageChange, 0, len(paths))
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		e := paths[path]
		c := ImageChange{Path: path, Before: e[0], After: e[1]}
		switch {
		case c.Before == "":
			c.Before, c.Change = "absent", "added"
		case c.After == "":
			c.After, c.Change = "absent", "removed"
		case c.Before == "unavailable" || c.After == "unavailable":
			c.Change = "unavailable"
		case c.Before == c.After:
			c.Change = "unchanged"
		default:
			c.Change = "changed"
		}
		changes = append(changes, c)
	}
	return changes, limited
}
