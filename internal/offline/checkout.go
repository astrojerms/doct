package offline

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

func createCheckout(hub, dir string) (Result, error) {
	// Pin every supplied component before cleaning for display. In particular,
	// a link followed by /.. must not disappear from the authorization check.
	dir = strings.TrimRight(dir, "/")
	parent, base := filepath.Split(dir)
	if base == "" || base == "." || base == ".." || strings.Contains(dir, "://") || strings.Contains(dir, `\`) || strings.EqualFold(base, checkoutIDPath) || strings.HasSuffix(strings.ToLower(base), ".doct.txn") {
		return Result{}, errors.New("choose a new local checkout directory under an existing trusted parent")
	}
	if parent == "" {
		parent = "."
	}
	root, err := boundfs.Open(parent)
	if err != nil {
		return Result{}, fmt.Errorf("open checkout parent: %w", err)
	}
	defer root.Close()
	parentDir, _, err := root.OpenDir(".")
	if err != nil {
		return Result{}, err
	}
	defer parentDir.Close()
	if err := boundfs.CheckWritableDir(parentDir); err != nil {
		return Result{}, fmt.Errorf("choose a writable checkout parent: %w", err)
	}
	absolute, err := filepath.Abs(dir)
	if err != nil || !utf8.ValidString(absolute) {
		return Result{}, errors.New("cannot obtain an absolute UTF-8 checkout path")
	}
	if err := boundfs.OutsideStorage(absolute); err != nil {
		return Result{}, err
	}
	if err := root.Absent(base); err != nil {
		return Result{}, fmt.Errorf("checkout needs a new directory: %w", err)
	}
	var result Result
	err = withHub(hub, func(p *pair) error {
		var id [32]byte
		rand.Read(id[:])
		h := stateHeader{Version: 1, ID: hex.EncodeToString(id[:]), Hub: p.Path, HubDir: p.ParentID}
		state, shared, err := h.project(p.Source.Data, p.Review.Data)
		if err != nil {
			return err
		}
		stage, err := root.StageCheckout(base, map[string][]byte{
			p.Name:                               p.Source.Data,
			review.ReviewPath(p.Name, "", false): shared,
			checkoutIDPath:                       []byte(h.ID),
		}, statePath, state)
		if err != nil {
			return fmt.Errorf("prepare private checkout: %w", err)
		}
		defer stage.Discard()
		if err := stage.Publish(func() error {
			if err := p.finalCheck(); err != nil {
				return err
			}
			return boundfs.CheckWritableDir(parentDir)
		}); err != nil {
			return fmt.Errorf("publish checkout; inspect the destination before retrying: %w", err)
		}
		result = Result{Work: filepath.Join(absolute, p.Name), Hub: p.Path, DocumentID: p.DocumentID, State: "checkout", WorkRevision: p.Revision, HubRevision: p.Revision}
		return nil
	})
	return result, err
}
