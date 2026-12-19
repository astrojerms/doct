package revision

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// The persistent key deliberately excludes the source inode. External
// editors can replace it without starting a different review.
type binding struct {
	Path       string `json:"path"`
	ParentID   string `json:"parent_id"`
	DocumentID string `json:"document_id"`
}

// A live observation is valid only during one directory lock. Across
// invocations pin Identity for a pending edit, never the sidecar inode:
// posting an ordinary reply replaces the sidecar.
type live struct {
	binding
	doc      review.Source
	Review   review.File
	Identity string
	// NoReview records that no adjacent review existed. Only rounds accept
	// that state, and they never create one.
	NoReview bool

	root    *boundfs.Root
	source  boundfs.File
	sidecar boundfs.File
}

func validateSource(data []byte) error {
	if len(data) > review.MaxSharedBytes {
		return errors.New("Markdown exceeds 16 MiB")
	}
	if !utf8.Valid(data) {
		return errors.New("Markdown is not valid UTF-8")
	}
	return nil
}

// MarkdownPath retains the uncleaned absolute parent for boundfs.Open; use
// the cleaned path as a binding only after opening that physical directory.
func MarkdownPath(name string) (dir, base, abs string, err error) {
	ext := strings.ToLower(filepath.Ext(name))
	if !utf8.ValidString(name) || strings.Contains(name, "://") || (ext != ".md" && ext != ".markdown") {
		return "", "", "", errors.New("choose a local UTF-8 Markdown path (.md or .markdown)")
	}
	// Don't erase a possible symlink before /.. when opening the parent.
	if !filepath.IsAbs(name) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", "", "", err
		}
		name = cwd + string(filepath.Separator) + name
	}
	abs = filepath.Clean(name)
	if !utf8.ValidString(abs) {
		return "", "", "", errors.New("expected an absolute UTF-8 source path")
	}
	dir, base = filepath.Split(name)
	return dir, base, abs, boundfs.OutsideStorage(abs)
}

func withLive(opts Options, fn func(*live) error) error {
	return withSource(opts, false, fn)
}

// withSource treats a missing adjacent review as one with no visible records
// when optional is set. Its absence is rechecked like a review's identity.
func withSource(opts Options, optional bool, fn func(*live) error) error {
	dir, base, abs, err := MarkdownPath(opts.Path)
	if err != nil {
		return err
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return fmt.Errorf("open Markdown directory; select the trusted real path without links: %w", err)
	}
	defer root.Close()
	unlock, err := root.Lock(".")
	if err != nil {
		return fmt.Errorf("lock Markdown directory: %w", err)
	}
	defer unlock()
	parent, id, err := root.OpenDir(".")
	if err != nil {
		return err
	}
	parent.Close()
	source, err := root.Read(base, review.MaxSharedBytes)
	if err != nil {
		return fmt.Errorf("open Markdown; select the trusted real path without links (16 MiB maximum): %w", err)
	}
	if err := validateSource(source.Data); err != nil {
		return err
	}
	l := live{
		binding:  binding{Path: abs, ParentID: id},
		doc:      review.NewSource(document.Snapshot{Path: abs, Markdown: source.Data}, nil),
		Identity: source.Fingerprint(), root: root, source: source,
	}
	sidecar, err := root.Read(review.ReviewPath(base, "", false), review.MaxSharedBytes)
	switch {
	case optional && errors.Is(err, os.ErrNotExist):
		l.Review, l.NoReview = review.File{Threads: []review.Thread{}}, true
	case errors.Is(err, os.ErrNotExist):
		return errors.New("no adjacent review; run doct init PATH for a new review or move the project review back first")
	case err != nil:
		return fmt.Errorf("open adjacent review; select the trusted real path without links (16 MiB maximum): %w", err)
	default:
		file, err := review.DecodeShared(sidecar.Data)
		if err != nil {
			return fmt.Errorf("invalid adjacent review: %w", err)
		}
		if err := l.doc.Validate(&file); err != nil {
			return err
		}
		l.DocumentID, l.Review, l.sidecar = file.DocumentID, file, sidecar
	}
	if err := fn(&l); err != nil {
		return err
	}
	if err := l.check(false); err != nil {
		return fmt.Errorf("cannot verify final state; inspect the file and history before continuing: %w", err)
	}
	return nil
}

// Checking the exact sidecar within the lock also protects a projection
// from a concurrent, non-cooperating replacement that removed a discussion.
func (l *live) check(write bool) error {
	if l.NoReview {
		if err := l.root.Absent(review.ReviewPath(filepath.Base(l.Path), "", false)); err != nil {
			return fmt.Errorf("adjacent review changed: %w", err)
		}
	} else if err := l.sidecar.Check(); err != nil {
		return fmt.Errorf("adjacent review changed: %w", err)
	}
	if err := l.source.Check(); err != nil {
		return fmt.Errorf("Markdown changed: %w", err)
	}
	if !write {
		return nil
	}
	if err := l.source.CheckWritable(); err != nil {
		return fmt.Errorf("Markdown is not writable: %w", err)
	}
	return l.uninterrupted()
}

func (l *live) uninterrupted() error {
	return review.CheckPending(l.root, filepath.Base(l.Path))
}

// Explicit checkpoints persist an observation but need no source write access.
func (l *live) checkpoint() error {
	if err := l.check(false); err != nil {
		return err
	}
	return l.uninterrupted()
}

// replace runs only after the ledger has made the preimage durable. A true
// result means the rename committed or cannot be ruled out. In either case
// the caller must preserve recovery evidence even on error.
func (l *live) replace(data []byte, verify func() error) (bool, error) {
	if err := validateSource(data); err != nil {
		return false, err
	}
	base := filepath.Base(l.Path)
	next := review.NewSource(document.Snapshot{Path: l.Path, Markdown: data}, nil)
	if err := next.Validate(&l.Review); err != nil {
		return false, err
	}
	stage, err := l.root.Stage(base, data, l.source.Info.Mode().Perm())
	if err != nil {
		return false, err
	}
	defer stage.Discard()
	result, err := stage.PublishChecked(&l.source, func() error {
		if err := verify(); err != nil {
			return err
		}
		return l.check(true)
	})
	if err != nil {
		return result.Info != nil || errors.Is(err, boundfs.ErrRenameUncertain), err
	}
	l.source, l.doc, l.Identity = result, next, result.Fingerprint()
	return true, nil
}
