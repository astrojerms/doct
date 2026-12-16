package offline

import (
	"bytes"
	"errors"
	"os"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

// Call under both writer locks. Never replace an existing journal, even one
// with the same bytes. A failed directory sync can leave a visible marker.
func createMarker(p *pair, id string) (*boundfs.File, error) {
	name := review.JournalPath(p.Name, "", false)
	stage, err := p.Root.Stage(name, review.SyncMarker(id, p.ParentID, p.Path), 0600)
	if err != nil {
		return nil, err
	}
	defer stage.Discard()
	f, err := stage.PublishChecked(nil, p.check)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// Absence is meaningful only to the caller checking publication progress.
// Re-establish durability after an uncertain rename. Keep this exact file
// for further checks and Remove, never unlink by name.
func readMarker(p *pair, id string) (*boundfs.File, error) {
	want := review.SyncMarker(id, p.ParentID, p.Path)
	f, err := p.Root.Read(review.JournalPath(p.Name, "", false), int64(len(want)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || f.Info.Mode() != 0600 || boundfs.CheckOwner(f.Info) != nil || !bytes.Equal(f.Data, want) {
		return nil, errors.New("cannot verify sync marker; preserve both files and restore the original recovery evidence")
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	return &f, nil
}
