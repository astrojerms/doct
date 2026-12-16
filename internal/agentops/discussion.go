package agentops

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type LinkResult struct {
	Path       string `json:"path,omitempty"` // workspace label or single-review session URL
	Revision   string `json:"revision"`
	DocumentID string `json:"document_id"`
	Link       string `json:"link"`
	Kind       string `json:"kind,omitempty"`
	ThreadID   string `json:"thread_id,omitempty"`
	MessageID  string `json:"message_id,omitempty"`
	Start      *int   `json:"start,omitempty"`
	End        *int   `json:"end,omitempty"`
}

type TrashResult struct {
	Path       string           `json:"path"`
	Revision   string           `json:"revision"`
	DocumentID string           `json:"document_id"`
	Trash      []review.Control `json:"trash"`
}

func (q *operation) inspect(ctx context.Context) (any, error) {
	if q.doc != nil && q.Op != "trash" {
		return q.reference(ctx)
	}
	if q.Op == "follow" {
		return nil, errors.New("follow requires a workspace")
	}
	v, err := q.view(ctx, session.ThreadFilter{})
	if err != nil {
		return nil, err
	}
	if q.Op == "trash" {
		if v.Trash == nil {
			v.Trash = []review.Control{}
		}
		return TrashResult{Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Trash: v.Trash}, nil
	}
	link, err := v.MessageLink(q.path, q.ID)
	if err != nil {
		return nil, err
	}
	r := LinkResult{Revision: v.Revision, DocumentID: v.DocumentID, Link: link}
	if session.Remote(q.path) {
		r.Path = q.path
	}
	return r, nil
}

// A command selects one target or supplies one fragment, never both.
func (q *Request) destination() (catalog.Target, error) {
	passage := q.Revision != "" || q.Start != nil || q.End != nil
	t := catalog.Target{DocumentID: q.DocumentID}
	switch {
	case q.Op == "follow":
		if q.ID != "" || q.ThreadID != "" || passage {
			return catalog.Target{}, catalog.ErrInvalidLink
		}
		return catalog.Parse(q.Fragment)
	case q.Fragment != "" || q.ID != "" && q.ThreadID != "":
		return catalog.Target{}, catalog.ErrInvalidLink
	case passage:
		if q.ID != "" || q.ThreadID != "" || q.Revision == "" || q.Start == nil || q.End == nil {
			return catalog.Target{}, catalog.ErrInvalidLink
		}
		t.Kind, t.Revision, t.Start, t.End = "passage", q.Revision, *q.Start, *q.End
	case q.ID != "":
		t.Kind, t.MessageID = "message", q.ID
	case q.ThreadID != "":
		t.Kind, t.ThreadID = "thread", q.ThreadID
	default:
		t.Kind = "document"
	}
	return t, nil
}

// Resolve against a current authorized view even when making a link. No
// placement or discussion data is needed for document and passage links.
func (q *operation) reference(ctx context.Context) (LinkResult, error) {
	t, err := q.destination()
	if err != nil {
		return LinkResult{}, err
	}
	if t.DocumentID != q.DocumentID {
		return LinkResult{}, catalog.ErrUnavailable
	}
	v, err := q.view(ctx, session.ThreadFilter{ID: t.ThreadID, SourceOnly: t.Kind == "document" || t.Kind == "passage"})
	if err != nil {
		return LinkResult{}, err
	}
	t, err = catalog.Resolve(v, t)
	if err != nil {
		return LinkResult{}, err
	}
	fragment, err := t.Fragment()
	if err != nil {
		return LinkResult{}, err
	}
	r := LinkResult{
		Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID, Link: fragment,
		Kind: t.Kind, ThreadID: t.ThreadID, MessageID: t.MessageID,
	}
	if t.Kind == "passage" {
		r.Start, r.End = &t.Start, &t.End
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
	_, file, err := review.LoadWithAssets(doc, nil)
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
