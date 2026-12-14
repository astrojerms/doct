package agentops

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type LinkResult struct {
	Path       string `json:"path,omitempty"` // session URL only; a local reference is portable
	Revision   string `json:"revision"`
	DocumentID string `json:"document_id"`
	Link       string `json:"link"`
}

type TrashResult struct {
	Path       string           `json:"path"`
	Revision   string           `json:"revision"`
	DocumentID string           `json:"document_id"`
	Trash      []review.Control `json:"trash"`
}

func inspect(ctx context.Context, path string, q Request) (any, error) {
	var v session.View
	var err error
	if session.Remote(path) {
		v, err = session.Read(ctx, path)
	} else {
		v, err = session.LocalViewAs(path, q.Access)
	}
	if err != nil {
		return nil, err
	}
	if q.Op == "trash" {
		if v.Trash == nil {
			v.Trash = []review.Control{}
		}
		return TrashResult{Path: path, Revision: v.Revision, DocumentID: v.DocumentID, Trash: v.Trash}, nil
	}
	link, err := v.MessageLink(path, q.ID)
	if err != nil {
		return nil, err
	}
	r := LinkResult{Revision: v.Revision, DocumentID: v.DocumentID, Link: link}
	if session.Remote(path) {
		r.Path = path
	}
	return r, nil
}

type PurgeResult struct {
	Path       string `json:"path"`
	Revision   string `json:"revision"`
	DocumentID string `json:"document_id"`
	ID         string `json:"id"`
	ThreadID   string `json:"thread_id,omitempty"`
	Scope      string `json:"scope"`
	Guard      string `json:"guard,omitempty"`
	Warning    string `json:"warning,omitempty"`
	Purged     bool   `json:"purged,omitempty"`
}

// Purge needs no source placement or discussion text in the preview. Only a
// message under a visible thread or an entire deleted thread may be selected.
func purgeControl(file *review.File, id string) (review.Control, string) {
	for i := range file.Threads {
		t := &file.Threads[i]
		if t.Hidden() && t.ID == id {
			for _, c := range file.Trash(review.Access{}) {
				if c.ID == id {
					return c, ""
				}
			}
			break
		}
		for j := range t.Messages {
			if t.Messages[j].ID == id {
				return file.Controls(t, review.Access{})[j+1], t.ID
			}
		}
	}
	return review.Control{}, ""
}

func purge(ctx context.Context, path string, q Request) (PurgeResult, error) {
	if q.Access.Role != "" {
		return PurgeResult{}, session.ErrDenied
	}
	doc, err := document.Read(path)
	if err != nil {
		return PurgeResult{}, err
	}
	revision := doc.Revision()
	if q.Revision != "" && q.Revision != revision {
		return PurgeResult{}, fmt.Errorf("%w: current Markdown revision is %s", session.ErrStale, revision)
	}
	file, err := review.Load(path)
	if err != nil {
		return PurgeResult{}, err
	}
	c, threadID := purgeControl(&file, q.ID)
	r := PurgeResult{Path: path, Revision: revision, DocumentID: file.DocumentID, ID: q.ID, ThreadID: threadID, Scope: "message"}
	if threadID == "" {
		r.Scope = "thread"
	}
	// The model guard already binds the document, target and its history.
	// Separate irreversible confirmation from ordinary management controls.
	confirmation := fmt.Sprintf("purge:%x", sha256.Sum256([]byte("doct-purge-v1\x00"+r.Scope+"\x00"+revision+"\x00"+c.Guard)))
	if q.Guard == "" {
		if !c.Purge {
			return PurgeResult{}, errors.New("no retained content to purge: select a message with history or a deleted thread")
		}
		r.Guard = confirmation
		r.Warning = "Permanently discard the message's entire retained history, keeping its current state. "
		if r.Scope == "thread" {
			r.Warning = "Permanently discard the deleted thread and all descendants, including messages, suggestions and retained history. "
		}
		r.Warning += "Undo will stop working for this scope. Git history, other branches, backups, archives, old exports and recipients' copies are not erased. This is not secure disk erasure."
		return r, nil
	}
	if !c.Purge || q.Guard != confirmation {
		return PurgeResult{}, fmt.Errorf("%w: purge confirmation does not match the current scope; preview again", session.ErrStale)
	}
	// Recheck the exact guard and revision under the ordinary write lock.
	if _, err := session.Apply(ctx, path, session.Action{Op: "purge", ID: q.ID, Guard: c.Guard, Revision: revision}); err != nil {
		return PurgeResult{}, err
	}
	r.Purged = true
	return r, nil
}
