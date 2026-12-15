// Package project binds an explicitly selected workspace to its approved reviews.
package project

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/astrojerms/doct/internal/portable/pathcheck"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

const (
	Filename     = "doct.workspace.json"
	MaxDocuments = 256
	Adjacent     = "adjacent"
	Shared       = "project"
	maxConfig    = 1 << 20
)

// Document names a configured binding, not evidence of access or availability.
type Document struct {
	Path       string `json:"path"`
	DocumentID string `json:"document_id"`
}

type config struct {
	Version   int        `json:"version"`
	Documents []Document `json:"documents"`
	Exclude   []string   `json:"exclude,omitempty"`
	Storage   string     `json:"storage"`
}

// ValidID checks a complete workspace ID, never a prefix or a path.
func ValidID(id string) bool {
	return len(id) <= 128 && review.ValidHandle(id)
}

// NFD and NFC give identical equality results. Keep the comparison key
// decomposed, including after folding (which can introduce combining marks).
// The spelling used for access and display is unchanged.
func pathKey(name string) string {
	return pathNFD(pathcheck.Fold(pathNFD(name)))
}

func pathNFD(name string) string {
	decomposed := norm.NFD.String(name)
	if !strings.Contains(decomposed, norm.GraphemeJoiner) {
		return decomposed
	}

	// Stream-safe normalization can insert a joiner after 30 non-starters.
	// A literal joiner must survive, so decompose the original bounded path
	// one rune at a time and order each entire run of marks by combining class.
	runes := make([]rune, 0, len(name))
	for _, r := range name {
		for _, d := range norm.NFD.String(string(r)) {
			runes = append(runes, d)
		}
	}
	class := func(r rune) int { return int(norm.NFD.PropertiesString(string(r)).CCC()) }
	for start := 0; start < len(runes); {
		end := start
		for end < len(runes) && class(runes[end]) != 0 {
			end++
		}
		slices.SortStableFunc(runes[start:end], func(a, b rune) int { return class(a) - class(b) })
		start = end + 1
	}
	return string(runes)
}

func validName(name string, seen pathcheck.Paths) bool {
	if len(name) > 1024 || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") ||
		strings.ContainsAny(name, "[]\u2028\u2029") || strings.ContainsFunc(name, func(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }) {
		return false
	}
	first, _, _ := strings.Cut(name, "/")
	return !strings.EqualFold(first, Filename) && seen.Check(name, pathKey, false) == nil
}

// ValidPath checks the syntax of a document label, not its membership.
func ValidPath(name string) bool {
	return validDocument(name, nil)
}

func validDocument(name string, seen pathcheck.Paths) bool {
	if !validName(name, seen) || len(path.Base(name))+len(pathcheck.Sidecar) > 255 {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown", ".htm", ".html":
		return true
	}
	return false
}

func checkPaths(docs []Document) error {
	if len(docs) < 1 || len(docs) > MaxDocuments {
		return fmt.Errorf("workspace requires 1–%d documents", MaxDocuments)
	}
	seen := make(pathcheck.Paths)
	for i, doc := range docs {
		if !validDocument(doc.Path, seen) {
			return fmt.Errorf("invalid or conflicting workspace document path at entry %d", i+1)
		}
	}
	return nil
}

type documentIDs map[string]bool

func (seen documentIDs) add(id string, i int) error {
	if !ValidID(id) || seen[id] {
		return fmt.Errorf("invalid or duplicate workspace document ID at entry %d", i+1)
	}
	seen[id] = true
	return nil
}

// Validate the whole manifest, including excluded entries, before reducing it
// to the allowed metadata. No document or directory lookups are needed.
func decode(data []byte) (config, error) {
	c := config{Storage: Adjacent}
	if len(data) > maxConfig || strictjson.Decode(data, &c, nil) != nil {
		return config{}, errors.New("expected strict workspace JSON of at most 1 MiB")
	}
	if c.Version != 1 || (c.Storage != Adjacent && c.Storage != Shared) {
		return config{}, errors.New("expected workspace version 1 and storage adjacent or project")
	}
	if err := checkPaths(c.Documents); err != nil {
		return config{}, err
	}
	seen := make(documentIDs, len(c.Documents))
	for i, doc := range c.Documents {
		if err := seen.add(doc.DocumentID, i); err != nil {
			return config{}, err
		}
	}
	if len(c.Exclude) > MaxDocuments {
		return config{}, fmt.Errorf("expected at most %d workspace exclusions", MaxDocuments)
	}
	excluded := make(map[string]bool, len(c.Exclude))
	for i, name := range c.Exclude {
		if !validName(name, nil) {
			return config{}, fmt.Errorf("invalid workspace exclusion at entry %d", i+1)
		}
		key := pathKey(name)
		if excluded[key] {
			return config{}, fmt.Errorf("duplicate workspace exclusion at entry %d", i+1)
		}
		excluded[key] = true
	}
	if len(excluded) != 0 {
		c.Documents = slices.DeleteFunc(c.Documents, func(doc Document) bool {
			key := pathKey(doc.Path)
			for !excluded[key] {
				end := strings.LastIndexByte(key, '/')
				if end < 0 {
					return false
				}
				key = key[:end]
			}
			return true
		})
	}
	slices.SortFunc(c.Documents, func(a, b Document) int { return strings.Compare(a.Path, b.Path) })
	return c, nil
}
