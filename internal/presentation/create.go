package presentation

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
)

func supportedSource(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".html", ".htm":
		return true
	}
	return false
}

func sourcePath(name string) (string, *boundfs.Root, error) {
	if !utf8.ValidString(name) || !supportedSource(name) {
		return "", nil, errors.New("expected a UTF-8 Markdown (.md or .markdown) or HTML (.html or .htm) path")
	}
	// Preserve every component until boundfs has checked it, including a
	// possible symlink immediately before /.. in an owner-supplied path.
	dir, _ := filepath.Split(name)
	if dir == "" {
		dir = "."
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return "", nil, err
	}
	abs, err := filepath.Abs(name)
	if err != nil || !utf8.ValidString(abs) {
		root.Close()
		return "", nil, errors.New("cannot obtain an absolute UTF-8 source path")
	}
	return abs, root, nil
}

func readInput(input io.Reader) ([]byte, error) {
	if input == nil {
		return nil, errors.New("missing Markdown input")
	}
	data, err := io.ReadAll(io.LimitReader(input, review.MaxSharedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Markdown: %w", err)
	}
	if len(data) > review.MaxSharedBytes {
		return nil, errors.New("presentation source exceeds 16 MiB")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("presentation source is not valid UTF-8")
	}
	return data, nil
}

func publish(dir *boundfs.Root, name string, data []byte) (boundfs.File, error) {
	stage, err := dir.Stage(name, data, 0600)
	if err != nil {
		return boundfs.File{}, err
	}
	defer stage.Discard()
	return stage.Publish(nil)
}

// Create checks and registers a new presentation immediately. Only an empty
// path selects input. A temporary file presentation copies the source alone.
func Create(path string, input io.Reader, title, author string, temporary bool) (*Lease, error) {
	return activate(Prepare(path, input, title, author, temporary))
}

var errManagedAssets = errors.New("--asset requires a Markdown file presented in place")

// Prepare holds the serving lease but defers registration until Activate, so
// a failed listen cannot expose an unfinished presentation in the catalog.
// Admit all grants under the same pinned root before initializing a review.
func Prepare(path string, input io.Reader, title, author string, temporary bool, assets ...string) (*Lease, error) {
	return (LaunchOptions{Assets: assets}).Prepare(path, input, title, author, temporary)
}

// LaunchOptions restricts the source, review, and image reads of a serving
// lease. Private files are registered by identity before those reads begin.
type LaunchOptions struct {
	Assets       []string
	PrivateFiles []string
}

func (o LaunchOptions) privateRoot() (*boundfs.Root, error) {
	if len(o.PrivateFiles) == 0 {
		return nil, nil
	}
	root, err := boundfs.Open("/", o.PrivateFiles...)
	if err != nil {
		return nil, errors.New("cannot bind private presentation files")
	}
	return root, nil
}

func (o LaunchOptions) Prepare(path string, input io.Reader, title, author string, temporary bool) (*Lease, error) {
	assets := o.Assets
	if len(assets) != 0 && (path == "" || temporary || !markdown.IsDocument(path)) {
		return nil, errManagedAssets
	}
	if strings.TrimSpace(title) == "" {
		title = "Markdown review"
		if path != "" {
			title = filepath.Base(path)
		}
	}
	if strings.TrimSpace(author) == "" {
		author = "Presenter"
	}
	if !label(title) || !label(author) {
		return nil, errors.New("presentation title and author must be UTF-8 and at most 4096 bytes each")
	}
	private, err := o.privateRoot()
	if err != nil {
		return nil, err
	}
	if private != nil {
		defer private.Close()
	}
	var data []byte
	var images asset.Set
	var original *boundfs.Root
	kind := scratch
	if path == "" {
		data, err = readInput(input)
		if err != nil {
			return nil, err
		}
		if !temporary {
			kind = kept
		}
	} else {
		path, original, err = sourcePath(path)
		if err != nil {
			return nil, err
		}
		if private != nil {
			original.ProtectFrom(private)
		}
		if temporary {
			if err := boundfs.OutsideHistory(path); err != nil {
				original.Close()
				return nil, err
			}
			source, err := original.Read(filepath.Base(path), review.MaxSharedBytes)
			original.Close()
			if err != nil {
				return nil, err
			}
			if !utf8.Valid(source.Data) {
				return nil, errors.New("presentation source is not valid UTF-8")
			}
			data = source.Data
		} else {
			kind = inPlace
			if err = outsideRegistry(path); err == nil && len(assets) != 0 {
				images, err = portable.BoundImages(original, path, assets)
			}
			if err != nil {
				original.Close()
				return nil, err
			}
		}
	}
	l, err := lease(rand.Text(), kind, true)
	if err != nil {
		if kind == inPlace {
			original.Close()
		}
		return nil, fmt.Errorf("register presentation: %w", err)
	}
	l.Title, l.Author, l.Temporary = title, author, temporary
	l.unpublished = []boundfs.File{}
	if kind == inPlace {
		l.Path, l.root, l.Images = path, original, images
	} else {
		l.managedName = sourceName
		if !markdown.IsDocument(path) {
			l.managedName = htmlSourceName
		}
		l.Path = filepath.Join(l.home, l.managedName)
		if err := l.bindManagedRoot(private); err != nil {
			return nil, errors.Join(err, l.Close())
		}
		source, err := publish(l.root, l.managedName, data)
		if source.Info != nil {
			l.unpublished = append(l.unpublished, source)
		}
		if err != nil {
			return nil, errors.Join(err, l.Close())
		}
	}
	id, created, err := review.PresentationID(l.root, filepath.Base(l.Path), kind != inPlace, l.validate)
	if kind != inPlace && created.Info != nil {
		l.unpublished = append(l.unpublished, created)
	}
	if err != nil {
		return nil, errors.Join(err, l.Close())
	}
	if len(id) > 256 || id == l.ReviewID {
		return nil, errors.Join(errors.New("presentation requires a distinct document ID of at most 256 bytes"), l.Close())
	}
	l.DocumentID = id
	if err := l.bind(); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}
