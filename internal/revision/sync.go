package revision

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// SyncHistory is the small, non-content part of one endpoint's recovery
// journal. The exchange owns both document directory locks and verifies the
// binding and the source rename separately. A matching digest is not proof
// that a rename happened. The zero value denotes an unchanged source.
type SyncHistory struct {
	Path       string    `json:"path"`
	ParentID   string    `json:"parent_id"`
	DocumentID string    `json:"document_id"`
	Before     string    `json:"before"`
	After      string    `json:"after"`
	Inventory  string    `json:"inventory"`
	Initial    bool      `json:"initial"`
	Count      int       `json:"count"`
	IDs        [2]string `json:"ids"`
	Next       [2]string `json:"next"`
	Created    string    `json:"created"`
	Reuse      bool      `json:"reuse"`
}

// PlanSync preflights one history without creating storage. Call it for both
// endpoints before publishing the journal. Sync never grants image access.
func PlanSync(path, parentID, documentID string, before, after []byte) (SyncHistory, error) {
	if bytes.Equal(before, after) {
		return SyncHistory{}, nil
	}
	if err := validateSource(before); err != nil {
		return SyncHistory{}, err
	}
	if err := validateSource(after); err != nil {
		return SyncHistory{}, err
	}
	l, err := openLedger(binding{Path: path, ParentID: parentID, DocumentID: documentID})
	if err != nil {
		return SyncHistory{}, err
	}
	if err := l.checkWritable(); err != nil {
		return SyncHistory{}, fmt.Errorf("cannot write private revision history; check permissions on the storage directory or its nearest existing parent: %w", err)
	}
	added, _, err := l.plan(&snapshot{Markdown: before}, snapshot{Markdown: after}, "")
	if err != nil {
		return SyncHistory{}, err
	}
	h := SyncHistory{Path: path, ParentID: parentID, DocumentID: documentID,
		Before: sourceRevision(before), After: added[len(added)-1].Revision,
		Initial: l.index.Home == "", Count: len(l.entries), IDs: l.index.Next,
		Next: reserveIDs(), Created: added[0].CreatedAt, Reuse: len(added) == 1}
	h.Inventory, err = syncDigest(l.directory, l.index)
	return h, err
}

// Bind the storage location as well as the exact ordered inventory. A
// different configuration home must not start a new history on restart.
func syncDigest(directory string, idx ledgerIndex) (string, error) {
	data, err := idx.encode()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(directory))
	h.Write(data[len(data)-sha256.Size:])
	return hex.EncodeToString(h.Sum(nil)), nil
}
