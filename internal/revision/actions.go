package revision

import (
	"errors"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func sourceRevision(markdown []byte) string {
	return document.Snapshot{Markdown: markdown}.Revision()
}

func (l *live) meta(path string) Meta {
	return Meta{Path: path, DocumentID: l.DocumentID, Revision: l.doc.Revision()}
}

// A selected checkpoint or draft may be the only available copy of the
// reviewed Markdown. The live observation already checked today's revision.
func (m Meta) checkAnswers(file *review.File, revision string, markdown []byte) error {
	if revision == m.Revision {
		return nil
	}
	source := review.NewSource(document.Snapshot{Path: m.Path, Markdown: markdown}, nil)
	return source.ValidateAnswers(file)
}

// Don't return any selected data if withLive's final binding check fails.
func observe[T any](opts Options, action func(*live) (T, error)) (T, error) {
	return observeSource(opts, false, action)
}

// observeSource accepts a missing adjacent review when optional is set.
func observeSource[T any](opts Options, optional bool, action func(*live) (T, error)) (T, error) {
	var result T
	err := withSource(opts, optional, func(l *live) error {
		var err error
		result, err = action(l)
		return err
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}

func History(opts Options) (Listing, error) {
	if len(opts.Assets) != 0 {
		return Listing{}, errors.New("history does not accept image grants")
	}
	return observe(opts, func(l *live) (Listing, error) {
		store, err := openLedger(l.binding)
		if err != nil {
			return Listing{}, err
		}
		list := Listing{Meta: l.meta(opts.Path), Directory: store.directory, Entries: store.entries}
		const recovery = "\nHistory writes are blocked. Stop writers, inspect doct show PATH current and preserve wanted copies privately. To start fresh, move the whole inactive history directory to a private location."
		switch {
		case store.interrupted:
			list.Interrupted = true
			list.Recovery = "Interrupted write; outcome unknown. Compare current with the last entry (verified outgoing version)." + recovery
			if records := store.index.Records; records[len(records)-1].Kind == "sync" {
				list.Recovery = "Interrupted sync. The last entry is the outgoing version. Keep this history in place and run doct sync recover WORK HUB."
			}
		case store.dirty:
			list.IncompleteStaging = true
			list.Recovery = "Incomplete staging; private files may contain plaintext. Only committed entries are listed. None is verified as the previous version for this attempt." + recovery
			if err := l.uninterrupted(); err != nil {
				list.Recovery = "Incomplete staging; keep this history in place. " + err.Error()
			}
		}
		return list, nil
	})
}

func Checkpoint(opts Options) (Recorded, error) {
	return observe(opts, func(l *live) (Recorded, error) {
		if err := l.checkpoint(); err != nil {
			return Recorded{}, err
		}
		g, err := loadGrants(l, opts.Assets)
		if err != nil {
			return Recorded{}, err
		}
		store, err := openLedger(l.binding)
		if err != nil {
			return Recorded{}, err
		}
		entry, err := store.commit(nil, g.snapshot(l.doc.Markdown), "", func(checkHistory func() error) (bool, error) {
			if err := checkHistory(); err != nil {
				return false, err
			}
			if err := g.check(l); err != nil {
				return false, err
			}
			err := l.checkpoint()
			return err == nil, err
		})
		return l.recorded(opts.Path, entry), err
	})
}

func (l *live) recorded(path string, entry Entry) Recorded {
	return Recorded{Meta: Meta{Path: path, DocumentID: l.DocumentID, Revision: entry.Revision}, Entry: entry}
}

func Show(opts Options, selector string) (Shown, error) {
	if len(opts.Assets) != 0 {
		return Shown{}, errors.New("show does not accept image grants")
	}
	return observe(opts, func(l *live) (Shown, error) {
		meta := l.meta(opts.Path)
		markdown, rev := l.doc.Markdown, meta.Revision
		if selector != "current" {
			store, err := openLedger(l.binding)
			if err != nil {
				return Shown{}, err
			}
			entry, s, err := store.get(selector)
			if err != nil {
				return Shown{}, err
			}
			markdown, rev = s.Markdown, entry.Revision
			if err := meta.checkAnswers(&l.Review, rev, markdown); err != nil {
				return Shown{}, err
			}
		}
		return Shown{Meta: meta, Version: Version{Selector: selector, Revision: rev, Markdown: string(markdown)}}, nil
	})
}

func (g grants) snapshot(markdown []byte) snapshot {
	return snapshot{Markdown: markdown, Media: g.capture(markdown)}
}

func (s snapshot) side(selector, revision string) Side {
	return Side{Selector: selector, Revision: revision, Markdown: s.Markdown, Images: s.Media.Images, Assets: s.Media.Assets}
}

func Compare(opts Options, from, to string) (Comparison, error) {
	if len(opts.Assets) != 0 && from != "current" && to != "current" {
		return Comparison{}, errors.New("compare requires a current side to use image grants")
	}
	return observe(opts, func(l *live) (Comparison, error) {
		meta := l.meta(opts.Path)
		var store *ledger
		if from != "current" || to != "current" {
			var err error
			store, err = openLedger(l.binding)
			if err != nil {
				return Comparison{}, err
			}
		}
		selectSide := func(selector string) (Side, error) {
			if selector == "current" {
				g, err := loadGrants(l, opts.Assets)
				if err != nil {
					return Side{}, err
				}
				return g.snapshot(l.doc.Markdown).side(selector, meta.Revision), nil
			}
			entry, s, err := store.get(selector)
			return s.side(selector, entry.Revision), err
		}
		before, err := selectSide(from)
		if err != nil {
			return Comparison{}, err
		}
		after := before
		if from != to {
			after, err = selectSide(to)
			if err != nil {
				return Comparison{}, err
			}
		}
		return comparison(meta, before, after, &l.Review)
	})
}
