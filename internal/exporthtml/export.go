// Package exporthtml publishes a self-contained, read-only document snapshot.
package exporthtml

import (
	"bufio"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/markup"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/reading"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

//go:embed page.html
var page string

//go:embed style.css
var style string

//go:embed browse.js
var script string

// Export never opens a sidecar without explicit permission. With discussions,
// project the exact source bytes used to locate each thread for a reader.
func Export(path, output string, discussions bool, assets []string) error {
	images, err := portable.Images(path, assets)
	if err != nil {
		return err
	}
	var fragment string
	var discussion *readingReview
	if discussions {
		view, err := session.LocalViewWithAssets(path, review.Access{Role: "reader"}, images)
		if err != nil {
			return err
		}
		cuts, split := boundaries(view.Markdown, view.Threads)
		discussion = &readingReview{
			Threads: view.Threads, Split: split, Requests: requestLabels(view), Addresses: addressLabels(view),
			Revision: view.Revision, Sites: targetSites(view),
		}
		fragment = project(markup.Rich(path, []byte(view.Markdown), images), view.Markdown, cuts)
	} else {
		doc, err := document.Read(path)
		if err != nil {
			return err
		}
		fragment = markup.Rich(path, doc.Markdown, images)
	}

	// Publish only the complete, private file. Link, unlike Rename, cannot
	// replace a concurrent writer's file or a dangling symlink.
	dir, _ := filepath.Split(output)
	if dir == "" {
		dir = "."
	}
	f, err := os.CreateTemp(dir, ".doct-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := bufio.NewWriter(f)
	if err = render(w, filepath.Base(path), template.HTML(fragment), discussion); err == nil {
		err = w.Flush()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), output)
}

func hash(asset string) string {
	// Browsers normalize CRLF while parsing inline script and style text.
	sum := sha256.Sum256([]byte(strings.ReplaceAll(asset, "\r\n", "\n")))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

type readingReview struct {
	Threads   []session.Thread
	Split     map[int]bool
	Requests  map[string]requestLabel
	Addresses map[string]addressLabel
	Revision  string
	Sites     map[int]*targetSite
}

// addressLabel describes a report passively, by visible author and time
// rather than by ID, and never prints its feedback digest or revision.
type addressLabel struct {
	State        string // empty while current, else Stale or Unavailable
	TargetAuthor string
	TargetTime   time.Time
	Suggestion   *review.Suggestion
	Range        bool
	Start, End   int
	CurrentRange bool
}

// Derive each address state from the exported revision. A report is never
// shown as a verified change, and a stale target is never re-identified.
func addressLabels(view session.View) map[string]addressLabel {
	var labels map[string]addressLabel
	for i := range view.Threads {
		t := &view.Threads[i].Thread
		for j := range t.Messages {
			a := t.Messages[j].Address
			if a == nil {
				continue
			}
			if labels == nil {
				labels = make(map[string]addressLabel)
			}
			var label addressLabel
			switch t.AddressState(&t.Messages[j], view.Revision) {
			case review.AddressStale:
				label.State = "Stale"
			case review.AddressUnavailable:
				label.State = "Unavailable"
			}
			for k := range t.Messages[:j] {
				if m := &t.Messages[k]; m.ID == a.MessageID {
					label.TargetAuthor, label.TargetTime = m.Author, m.CreatedAt
				}
			}
			for k := range t.Suggestions {
				if s := &t.Suggestions[k]; s.ID == a.SuggestionID {
					label.Suggestion = s
				}
			}
			if a.Start != nil {
				label.Range, label.Start, label.End, label.CurrentRange = true, *a.Start, *a.End, a.Revision == view.Revision
			}
			labels[t.Messages[j].ID] = label
		}
	}
	return labels
}

type requestLabel struct {
	Number int
	Stale  bool
}

// Link answers to questions by ID, but only print copy-local numbers. Neither
// a moved discussion nor an older revision can inherit a current approval.
func requestLabels(view session.View) map[string]requestLabel {
	var labels map[string]requestLabel
	for i := range view.Threads {
		t := &view.Threads[i]
		for j := range t.Messages {
			m := &t.Messages[j]
			if r := m.Request; r != nil {
				if labels == nil {
					labels = make(map[string]requestLabel)
				}
				labels[m.ID] = requestLabel{
					Number: len(labels) + 1,
					Stale:  !review.MatchesTarget(view.Revision, t.Location, t.Anchor.Quote, r.Revision, r.Start, r.Quote),
				}
			}
		}
	}
	return labels
}

// Trust only projected document HTML and locally rendered discussion Markdown.
// All other user content remains escaped template data.
func render(w io.Writer, name string, article template.HTML, discussion *readingReview) error {
	t, err := template.New("export").Funcs(template.FuncMap{
		"number":   func(i int) int { return i + 1 },
		"quoteEnd": func(start int, quote string) int { return start + len(quote) },
		"comment":  func(body string) template.HTML { return template.HTML(markdown.Comment([]byte(body))) },
	}).Parse(page)
	if err != nil {
		return err
	}
	css := style + "\n" + reading.Style
	js := reading.Script + "\n" + script
	return t.Execute(w, struct {
		Name        string
		Article     template.HTML
		HasImages   bool
		Discussions *readingReview
		Style       template.CSS
		StyleHash   string
		Script      template.JS
		ScriptHash  string
	}{
		Name: name, Article: article, Discussions: discussion,
		HasImages: strings.Contains(string(article), "<img "),
		Style:     template.CSS(css), StyleHash: hash(css),
		Script: template.JS(js), ScriptHash: hash(js),
	})
}
