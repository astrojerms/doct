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

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/markup"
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
func Export(path, output string, discussions bool) error {
	var fragment string
	var threads []session.Thread
	var split map[int]bool
	if discussions {
		view, err := session.LocalViewAs(path, review.Access{Role: "reader"})
		if err != nil {
			return err
		}
		threads = view.Threads
		var cuts []boundary
		cuts, split = boundaries(view.Markdown, threads)
		fragment = project(markup.Render(path, []byte(view.Markdown)), view.Markdown, cuts)
	} else {
		doc, err := document.Read(path)
		if err != nil {
			return err
		}
		fragment = markup.Render(path, doc.Markdown)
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
	if err = render(w, filepath.Base(path), template.HTML(fragment), threads, split, discussions); err == nil {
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

// Trust only projected document HTML and locally rendered discussion Markdown.
// All other user content remains escaped template data.
func render(w io.Writer, name string, article template.HTML, threads []session.Thread, split map[int]bool, discussions bool) error {
	t, err := template.New("export").Funcs(template.FuncMap{
		"number":  func(i int) int { return i + 1 },
		"comment": func(body string) template.HTML { return template.HTML(markdown.Comment([]byte(body))) },
	}).Parse(page)
	if err != nil {
		return err
	}
	return t.Execute(w, struct {
		Name        string
		Article     template.HTML
		Threads     []session.Thread
		Split       map[int]bool
		Discussions bool
		Style       template.CSS
		StyleHash   string
		Script      template.JS
		ScriptHash  string
	}{name, article, threads, split, discussions, template.CSS(style), hash(style), template.JS(script), hash(script)})
}
