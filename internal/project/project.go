package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

// Project retains one policy for its lifetime. Candidate parents are pinned
// on first approved use, never by opening every document at startup.
type Project struct {
	root      *boundfs.Root
	policy    boundfs.File
	invalid   atomic.Bool
	storage   string
	documents []Document
	byID      map[string]int
}

// The workspace root may itself be inside a private tree, or supply the
// "doct" component of a reserved document path. Open checks links first.
func checkStorage(root string, docs []Document) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := boundfs.OutsideHistory(filepath.Join(abs, doc.Path)); err != nil {
			return err
		}
	}
	return nil
}

// Open registers any private credential files before reading the project.
// It never requires a selected review to already exist at its destination.
func Open(root string, privatePaths ...string) (*Project, error) {
	r, err := boundfs.Open(root, privatePaths...)
	if err != nil {
		return nil, err
	}
	policy, err := r.Read(Filename, maxConfig)
	if err != nil {
		r.Close()
		return nil, fmt.Errorf("cannot open %s (maximum 1 MiB): %w", Filename, err)
	}
	c, err := decode(policy.Data)
	if err == nil {
		err = checkStorage(root, c.Documents)
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	p := &Project{root: r, policy: policy, storage: c.Storage, documents: c.Documents, byID: make(map[string]int, len(c.Documents))}
	for i, doc := range c.Documents {
		p.byID[doc.DocumentID] = i
	}
	return p, nil
}

func (p *Project) Close() error {
	p.invalid.Store(true)
	return p.root.Close()
}

var errChanged = errors.New("workspace configuration unavailable or changed; review it and reopen the workspace")

// Check revalidates the pinned root, configuration entry and exact bytes.
// A detected change revokes even previously issued stores until reopen.
func (p *Project) Check() error {
	if !p.invalid.Load() && p.policy.Check() != nil {
		p.invalid.Store(true)
	}
	if p.invalid.Load() {
		return errChanged
	}
	return nil
}

// OpenPrivate reopens only a credential registered at startup. This is for
// server policy and TLS loading, not access through a document binding.
func (p *Project) OpenPrivate(name string) (*os.File, error) {
	return p.root.OpenPrivate(name)
}

func (p *Project) Storage() string { return p.storage }

// Documents returns a copy of included metadata in path order. Callers must
// narrow it by grant before Store and project a current view before disclosure.
func (p *Project) Documents() []Document {
	if p.invalid.Load() {
		return nil
	}
	return slices.Clone(p.documents)
}

func (p *Project) document(id string) (Document, error) {
	i, ok := p.byID[id]
	if !ok {
		return Document{}, errors.New("document unavailable in workspace")
	}
	return p.documents[i], nil
}

// Store binds only an exact included ID, and shares the project's lifetime.
func (p *Project) Store(id string) (*review.Store, error) {
	doc, err := p.document(id)
	if err != nil {
		return nil, err
	}
	return review.NewStore(p.root, doc.Path, doc.DocumentID, p.storage == Shared, p.Check)
}

// Init publishes the configuration exclusively after validating every explicit
// source and its existing adjacent review. No document is initialized here.
func Init(root string, paths []string) error {
	if len(paths) > MaxDocuments {
		return fmt.Errorf("expected at most %d workspace documents", MaxDocuments)
	}
	c := config{Version: 1, Storage: Adjacent, Documents: make([]Document, len(paths))}
	for i, name := range paths {
		c.Documents[i].Path = name
	}
	if err := checkPaths(c.Documents); err != nil {
		return err
	}
	r, err := boundfs.Open(root)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := checkStorage(root, c.Documents); err != nil {
		return err
	}
	if err := r.Absent(Filename); err != nil {
		return fmt.Errorf("cannot create %s: %w", Filename, err)
	}
	seen := make(documentIDs, len(paths))
	for i, name := range paths {
		id, err := review.AdjacentID(r, name)
		if err != nil {
			return fmt.Errorf("workspace entry %d needs a readable source and initialized adjacent review: %w", i+1, err)
		}
		if err := seen.add(id, i); err != nil {
			return err
		}
		c.Documents[i].DocumentID = id
	}
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	if data.Len() > maxConfig {
		return errors.New("workspace exceeds 1 MiB configuration limit")
	}
	stage, err := r.Stage(Filename, data.Bytes(), 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	_, err = stage.Publish(nil)
	return err
}
