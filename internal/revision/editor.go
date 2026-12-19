package revision

import (
	"bytes"
	"errors"
	"slices"
)

// Editor keeps the initial observation, not a lock. Comparison never changes
// this base; only explicit reload or a successfully published edit can do so.
type Editor struct {
	opts     Options
	bound    binding
	identity string
	source   []byte
	images   []Image
}

func OpenEditor(opts Options) (*Editor, error) {
	opts.Assets = slices.Clone(opts.Assets)
	e := &Editor{opts: opts}
	if err := e.Reload(); err != nil {
		return nil, err
	}
	return e, nil
}

// Source returns the read-only base for the draft.
func (e *Editor) Source() []byte { return e.source }

func (e *Editor) grants(l *live) (grants, error) {
	if e.bound != (binding{}) && e.bound != l.binding {
		return grants{}, errors.New("edit conflict: file location or review changed; cannot continue with a different review")
	}
	return loadGrants(l, e.opts.Assets)
}

func (e *Editor) Reload() error {
	next, err := observe(e.opts, func(l *live) (Editor, error) {
		g, err := e.grants(l)
		if err != nil {
			return Editor{}, err
		}
		return Editor{opts: e.opts, bound: l.binding, identity: l.Identity, source: l.doc.Markdown, images: g.Images}, nil
	})
	if err == nil {
		*e = next
	}
	return err
}

// Compare uses the latest disk version and grants on both sides, including
// after an external save has made this editor's original observation stale.
func (e *Editor) Compare(draft []byte) (Comparison, error) {
	if err := validateSource(draft); err != nil {
		return Comparison{}, err
	}
	return observe(e.opts, func(l *live) (Comparison, error) {
		g, err := e.grants(l)
		if err != nil {
			return Comparison{}, err
		}
		meta := l.meta(e.opts.Path)
		before := g.snapshot(l.doc.Markdown).side("current", meta.Revision)
		after := g.snapshot(draft).side("draft", sourceRevision(draft))
		return comparison(meta, before, after, &l.Review)
	})
}

// Save requires the same observation even when the draft has not changed.
// An empty entry ID means no write or checkpoint was necessary.
func (e *Editor) Save(draft []byte) (Recorded, error) {
	if err := validateSource(draft); err != nil {
		return Recorded{}, err
	}
	var published string
	result, err := observe(e.opts, func(l *live) (Recorded, error) {
		g, err := e.grants(l)
		if err != nil {
			return Recorded{}, err
		}
		// The file fingerprint covers both the inode and the exact source bytes.
		if l.Identity != e.identity || !slices.Equal(g.Images, e.images) {
			return Recorded{}, errors.New("edit conflict: file or images changed; compare the draft with disk before reloading")
		}
		if err := l.check(true); err != nil {
			return Recorded{}, err
		}
		if bytes.Equal(l.doc.Markdown, draft) {
			return Recorded{Meta: l.meta(e.opts.Path)}, nil
		}
		store, err := openLedger(l.binding)
		if err != nil {
			return Recorded{}, err
		}
		entry, err := publish(l, store, g, draft, "")
		if err != nil {
			return Recorded{}, err
		}
		published = l.Identity
		return l.recorded(e.opts.Path, entry), nil
	})
	if err == nil && result.Entry.ID != "" {
		e.identity = published
		e.source = bytes.Clone(draft)
	}
	return result, err
}
