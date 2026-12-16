// Package revision manages explicit private checkpoints of local Markdown.
package revision

type Options struct {
	Path   string
	Assets []string
}

// Meta identifies the current file, not necessarily the selected version.
type Meta struct {
	Path       string `json:"path"`
	DocumentID string `json:"document_id"`
	Revision   string `json:"revision"`
}

type Entry struct {
	ID           string  `json:"id"`
	CreatedAt    string  `json:"created_at"`
	Kind         string  `json:"kind"`
	Revision     string  `json:"revision"`
	RestoredFrom string  `json:"restored_from,omitempty"`
	Images       []Image `json:"images"`
}

type Image struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Listing struct {
	Meta
	Directory         string  `json:"directory"`
	Entries           []Entry `json:"entries"`
	Interrupted       bool    `json:"interrupted,omitempty"`
	IncompleteStaging bool    `json:"incomplete_staging,omitempty"`
	Recovery          string  `json:"recovery,omitempty"`
}

type Recorded struct {
	Meta
	Entry Entry `json:"entry"`
}

type Shown struct {
	Meta
	Version Version `json:"version"`
}

type Version struct {
	Selector string `json:"selector"`
	Revision string `json:"revision"`
	Markdown string `json:"markdown"`
}

type Restoration struct {
	Meta
	State      string      `json:"state"`
	Guard      string      `json:"guard,omitempty"`
	Selected   Entry       `json:"selected"`
	Comparison *Comparison `json:"comparison,omitempty"`
	Entry      *Entry      `json:"entry,omitempty"`
}

type snapshot struct {
	Markdown []byte
	Media    media
}
