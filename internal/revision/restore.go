package revision

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// The guard binds the observation, not the discussion. A reply may replace the
// sidecar without invalidating an otherwise current preview. Include *all*
// grants, even those referenced by only the proposed source or neither side.
func restoreGuard(l *live, revision string, selected Entry, g grants) string {
	h := sha256.New()
	h.Write([]byte("doct:restore:v1\x00"))
	// The input is entirely strings, structs and slices; a hash never fails a write.
	_ = json.NewEncoder(h).Encode(struct {
		Binding        binding
		File, Revision string
		Selected       Entry
		Grants         []Image
	}{l.binding, l.Identity, revision, selected, g.Images})
	return hex.EncodeToString(h.Sum(nil))
}

// Restore previews by default. A confirmation always targets a fresh read of
// the selected checkpoint and current file, never Markdown supplied by a caller.
func Restore(opts Options, id, confirm string) (Restoration, error) {
	if id == "current" || id == "" {
		return Restoration{}, errors.New("restore requires an entry ID from history")
	}
	choice := "ID"
	result, err := observe(opts, func(l *live) (Restoration, error) {
		store, err := openLedger(l.binding)
		if err != nil {
			return Restoration{}, err
		}
		selected, target, err := store.get(id)
		if err != nil {
			return Restoration{}, err
		}
		choice = selected.ID
		g, err := loadGrants(l, opts.Assets)
		if err != nil {
			return Restoration{}, err
		}
		result := Restoration{Meta: l.meta(opts.Path), Selected: selected}
		changed := !bytes.Equal(l.doc.Markdown, target.Markdown)
		guard := restoreGuard(l, result.Revision, selected, g)
		if confirm != "" {
			if confirm != guard {
				return Restoration{}, errors.New("restore conflict: stale confirmation")
			}
			if err := l.check(true); err != nil {
				return Restoration{}, err
			}
			if changed {
				entry, err := publish(l, store, g, target.Markdown, id)
				if err != nil {
					return Restoration{}, err
				}
				result.State, result.Entry, result.Revision = "restored", &entry, entry.Revision
				return result, nil
			}
		}

		// Historical pixels are evidence for Compare, not a promise that the
		// corresponding file will exist on disk after restoring the Markdown.
		result.State = "unchanged"
		before := g.snapshot(l.doc.Markdown).side("current", result.Revision)
		after := before
		after.Selector = id
		if changed {
			result.State, result.Guard = "preview", guard
			after = g.snapshot(target.Markdown).side(id, selected.Revision)
		}
		c, err := comparison(result.Meta, before, after, &l.Review)
		result.Comparison = &c
		return result, err
	})
	if err != nil && confirm != "" {
		return Restoration{}, fmt.Errorf("%w; inspect the file and history, compare with doct compare PATH current %s and preview again with doct restore PATH %s", err, choice, choice)
	}
	return result, err
}

// publish is shared by confirmed restores and editor saves. The ledger makes
// the preimage durable before calling replace; the final check runs with the
// replacement staged and the source directory still locked.
func publish(l *live, store *ledger, g grants, markdown []byte, restoredFrom string) (Entry, error) {
	before := g.snapshot(l.doc.Markdown)
	return store.commit(&before, g.snapshot(markdown), restoredFrom, func(checkHistory func() error) (bool, error) {
		return l.replace(markdown, func() error {
			if err := checkHistory(); err != nil {
				return err
			}
			return g.check(l)
		})
	})
}
