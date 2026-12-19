package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/strictjson"
)

// A recovery marker must fit wherever the sidecar name fits.
const intentSuffix = ".doct.txn"

// The journal is evidence, never instructions. In particular, no path or
// replacement comes from it. Bind both reviews byte-for-byte, not just by ID.
type acceptIntent struct {
	ID           string `json:"suggestion_id"`
	Before       string `json:"before"`
	After        string `json:"after"`
	OriginalFile string `json:"original_file"`
	EditedFile   string `json:"edited_file"`
	Pending      string `json:"pending_review"`
	Accepted     string `json:"accepted_review"`
	Checksum     string `json:"checksum,omitempty"`
}

// After a rename the old inode or exact pending JSON may no longer exist.
// Detect damage to that evidence too; this is not authentication.
func (intent acceptIntent) checksum() string {
	intent.Checksum = ""
	data, _ := json.Marshal(intent) // strings only
	return digest(data)
}

func interrupted(path string) error {
	return fmt.Errorf("interrupted acceptance at %q: inspect both files and retry accept with the same suggestion ID", path+intentSuffix)
}

func digest(data []byte) string {
	return (document.Snapshot{Markdown: data}).Revision()
}

// Accept applies an exact proposal to a local file, or finishes a verified
// interrupted publication without writing the Markdown again.
func Accept(path, id, revision string) (Suggestion, error) {
	edit, err := LocalWriter{Path: path}.AcceptChecked(id, revision, AcceptGuard{}, nil)
	if err != nil {
		return Suggestion{}, err
	}
	return *edit.Suggestion, nil
}

// AcceptedEdit holds the published snapshot, without a second racy read.
type AcceptedEdit struct {
	File       *File
	Thread     *Thread
	Suggestion *Suggestion
	Markdown   []byte
	Revision   string
}

// AcceptGuard restricts the discussion containing the selected suggestion.
type AcceptGuard struct {
	Thread            string
	RequireAnswerFree bool
}

// AcceptChecked checks authority and the inspected whole-thread guard under
// the same lock that protects both replacements. As in UpdateChecked, check
// sees the actual review ID, never a caller-supplied identity.
func (local LocalWriter) AcceptChecked(id, revision string, guard AcceptGuard, check func(string) error) (AcceptedEdit, error) {
	path := local.Path
	lock, managed, err := lockReview(path)
	if err != nil {
		return AcceptedEdit{}, err
	}
	defer lock.Close()

	// During recovery the source may already be the edited version. Check
	// it before completing the decision or clearing any journal.
	started := time.Now()
	source, err := readRegular(path, managed)
	if err == nil && !utf8.Valid(source.data) {
		err = fmt.Errorf("%q is not valid UTF-8", path)
	}
	if err != nil {
		if local.Observe != nil {
			local.Observe(started, "", err)
		}
		return AcceptedEdit{}, err
	}
	file, review, err := local.load(managed)
	if err != nil {
		return AcceptedEdit{}, err
	}
	tx := acceptance{writeSet: writeSet{dir: lock.Name(), managed: managed, source: source, review: review}}
	return tx.accept(file, id, revision, guard, check)
}

type acceptance struct {
	writeSet
	marker    diskFile
	after     string
	authorize func() error
}

func (tx *acceptance) accept(file File, id, revision string, guard AcceptGuard, check func(string) error) (AcceptedEdit, error) {
	if check != nil {
		tx.authorize = func() error { return check(file.DocumentID) }
		if err := tx.authorize(); err != nil {
			return AcceptedEdit{}, err
		}
	}
	source := Source{Snapshot: tx.snapshot()}
	if err := source.Validate(&file); err != nil {
		return AcceptedEdit{}, err
	}
	current := source.Revision()
	if revision != "" && revision != current {
		return AcceptedEdit{}, fmt.Errorf("stale revision: %w", ErrRevisionChanged)
	}
	t, s, err := file.Suggestion(id)
	if err != nil {
		return AcceptedEdit{}, fmt.Errorf("%w: %v", ErrStale, err)
	}
	if guard.Thread != "" && guard.Thread != file.Project(Access{}).ThreadGuard(t) {
		return AcceptedEdit{}, ErrStale
	}
	if guard.RequireAnswerFree && file.IsAnswerThread(t.ID) {
		return AcceptedEdit{}, ErrAnswerThread
	}
	if os.SameFile(tx.source.info, tx.review.info) {
		return AcceptedEdit{}, errors.New("review and document refer to the same file")
	}
	if tx.store != nil {
		tx.marker, err = tx.store.marker()
	} else {
		tx.marker, err = readRegular(tx.source.name+intentSuffix, tx.managed)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return AcceptedEdit{}, err
	}
	if isSyncMarker(tx.marker.data) {
		return AcceptedEdit{}, ErrSyncPending
	}
	if err := tx.apply(current, &file, t, s); err != nil {
		return AcceptedEdit{}, err
	}
	return AcceptedEdit{&file, t, s, tx.source.data, tx.after}, nil
}

func (tx *acceptance) interrupted() error {
	if tx.store != nil {
		return interrupted(tx.store.stem)
	}
	return interrupted(tx.source.name)
}

func (tx *acceptance) apply(current string, file *File, t *Thread, s *Suggestion) error {
	a := s.Anchor
	pending := s.Status == "pending"
	if !pending && !(s.Status == "accepted" && tx.marker.info != nil) {
		return fmt.Errorf("%w: suggestion %q is not pending", ErrStale, s.ID)
	}
	original := current == a.Revision
	edited := tx.source.data
	tx.after = current
	if original {
		// A move between identical quotes changes neither the source digest
		// nor the saved bytes. Never infer permission from those alone.
		loc := t.Anchor.Locate(edited, current)
		if !MatchesTarget(current, loc, t.Anchor.Quote, a.Revision, a.Start, a.Quote) {
			return fmt.Errorf("%w: suggestion no longer matches the thread placement", ErrStale)
		}
		var err error
		edited, err = tx.splice(a.Start, a.Quote, s.Replacement)
		if err != nil {
			return err
		}
		// The edit may restore a different thread's reviewed revision.
		next := Source{Snapshot: document.Snapshot{Path: tx.source.name, Markdown: edited}}
		if err := next.Validate(file); err != nil {
			return err
		}
		tx.after = next.Revision()
	} else if tx.marker.info == nil {
		return fmt.Errorf("stale revision for suggestion %q: %w", s.ID, ErrRevisionChanged)
	}

	var saved acceptIntent
	if tx.marker.info != nil {
		if err := strictjson.Decode(tx.marker.data, &saved, nil); err != nil {
			return fmt.Errorf("invalid acceptance journal %q: %w", tx.marker.name, err)
		}
	}
	s.Status = "accepted"
	if pending {
		version := file.Version
		if tx.marker.info != nil && version < 7 {
			// A journal from an earlier release commits to the exact legacy
			// acceptance. Finish that decision as it was, with an unknown
			// result and without upgrading the review.
			legacy, err := tx.encode(file)
			if err != nil {
				return err
			}
			if saved.Accepted == digest(legacy) {
				return tx.finish(saved, a.Revision, file, s, original, pending, edited, legacy)
			}
		}
		s.AppliedRevision = tx.after
		file.Version = max(version, 7)
	}
	accepted, err := tx.encode(file)
	if err != nil {
		return err
	}
	return tx.finish(saved, a.Revision, file, s, original, pending, edited, accepted)
}

// finish verifies any interrupted operation against the exact accepted
// review, then publishes the edited source and the decision.
func (tx *acceptance) finish(saved acceptIntent, before string, file *File, s *Suggestion, original, pending bool, edited, accepted []byte) error {
	intent := acceptIntent{
		ID: s.ID, Before: before, After: tx.after,
		Pending: digest(tx.review.data), Accepted: digest(accepted),
	}
	if tx.marker.info != nil {
		if err := tx.verify(saved, intent, file, s, original, pending); err != nil {
			return err
		}
		if !pending || original {
			// Both renames completed, or neither happened. In the latter
			// case restage under a fresh journal and reauthorize at commit.
			if err := tx.checkFiles(nil); err != nil {
				return err
			}
			if tx.authorize != nil {
				if err := tx.authorize(); err != nil {
					return err
				}
			}
			if err := tx.clear(); err != nil || !pending {
				return err
			}
		}
	}

	// Prepare both files before touching either destination. Once Markdown
	// has been published, never roll it back over a possible editor save.
	sidecar, err := tx.stage(tx.review.name, accepted, 0600)
	if err != nil {
		return err
	}
	defer sidecar.discard()
	if original {
		source, err := tx.stage(tx.source.name, edited, tx.source.info.Mode().Perm())
		if err != nil {
			return err
		}
		defer source.discard()
		if err := tx.record(intent, source.info); err != nil {
			return err
		}
		if err := tx.publish(&source, &tx.source); err != nil {
			if os.SameFile(tx.source.info, source.info) {
				// Renamed but not synced: retain the only recovery evidence.
				return errors.Join(tx.interrupted(), err)
			}
			return errors.Join(err, tx.clear())
		}
	}
	if err := tx.publish(&sidecar, &tx.review); err != nil {
		return errors.Join(tx.interrupted(), err)
	}
	return tx.clear()
}

func (tx *acceptance) splice(start int, from, to string) ([]byte, error) {
	data := tx.source.data
	if start < 0 || start > len(data)-len(from) || string(data[start:start+len(from)]) != from {
		return nil, errors.New("suggestion quote does not match its byte range")
	}
	size := len(data) - len(from) + len(to)
	if tx.bounded() && size > MaxSharedBytes {
		return nil, fmt.Errorf("source would exceed %d byte limit", MaxSharedBytes)
	}
	result := make([]byte, 0, size)
	result = append(result, data[:start]...)
	result = append(result, to...)
	return append(result, data[start+len(from):]...), nil
}

func (tx *acceptance) record(intent acceptIntent, edited os.FileInfo) error {
	intent.OriginalFile = fileIdentity(tx.source.info)
	intent.EditedFile = fileIdentity(edited)
	intent.Checksum = intent.checksum()
	data, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	if tx.store != nil {
		if len(data) > MaxSharedBytes {
			return errors.New("workspace acceptance journal too large")
		}
		name := tx.store.stem + intentSuffix
		tmp, err := tx.store.root.Stage(name, data, 0600)
		if err != nil {
			return err
		}
		defer tmp.Discard()
		marker, err := tmp.PublishChecked(nil, tx.store.ready)
		if err != nil {
			return err
		}
		tx.marker = boundFile(name, marker)
		return nil
	}
	f, err := os.OpenFile(tx.source.name+intentSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	tx.marker, err = writeNew(f, data, 0600)
	return err
}

// Verify the phase from the current files. The staged inode distinguishes a
// rename from a manual save of identical text. Even with a forged journal,
// reversing the exact edit must reproduce the selected Markdown revision.
func (tx *acceptance) verify(saved, want acceptIntent, file *File, s *Suggestion, original, pending bool) error {
	conflict := fmt.Errorf("%w; files do not match the recorded operation", tx.interrupted())
	if saved.ID != want.ID || saved.Before != want.Before || saved.After != want.After || saved.Accepted != want.Accepted ||
		!validDigest(saved.Pending) || saved.Pending == saved.Accepted || saved.Checksum != saved.checksum() {
		return conflict
	}
	// The sidecar on disk may be either the original pending review, or
	// the exact accepted bytes if cleanup was the only interrupted step.
	expectedReview := saved.Pending
	if !pending {
		expectedReview = saved.Accepted
	}
	if expectedReview != want.Pending {
		return conflict
	}
	if original {
		if !pending || !validFilePair(tx.source.info, saved.OriginalFile, saved.EditedFile) {
			return conflict
		}
		return nil
	}
	if !validFilePair(tx.source.info, saved.EditedFile, saved.OriginalFile) {
		return conflict
	}
	before, err := tx.splice(s.Anchor.Start, s.Replacement, s.Anchor.Quote)
	if err != nil || digest(before) != s.Anchor.Revision {
		return conflict
	}
	prior := Source{Snapshot: document.Snapshot{Path: tx.source.name, Markdown: before}, revision: s.Anchor.Revision}
	return prior.Validate(file)
}

func (tx *acceptance) checkFiles(dest *diskFile) error {
	if tx.store != nil && dest == nil {
		// Cleanup of an existing marker has no publish callback.
		if err := tx.store.ready(); err != nil {
			return err
		}
	}
	// The bound publisher compares destination bytes; check its identity
	// here too so a prior source save reports a stale revision.
	if dest != &tx.review {
		if err := tx.review.check(); err != nil {
			return err
		}
	}
	if dest == &tx.source && tx.store != nil {
		if err := tx.source.bound.CheckIdentity(); err != nil {
			return fmt.Errorf("%w: %w", ErrRevisionChanged, err)
		}
	} else if err := tx.source.check(); err != nil {
		return fmt.Errorf("%w: %w", ErrRevisionChanged, err)
	}
	if dest == &tx.review && tx.store == nil {
		return tx.review.check()
	}
	return nil
}

func (tx *acceptance) publish(tmp *stagedFile, dest *diskFile) error {
	if tmp.prepared == nil {
		// The rooted publisher verifies its private stage and destination.
		if err := tmp.check(); err != nil {
			return err
		}
	}
	// Bound publications recheck the marker's identity in the callback;
	// local publications compare the complete marker there instead.
	if tx.store != nil {
		if err := tx.marker.check(); err != nil {
			return err
		}
	}
	if err := tx.checkFiles(dest); err != nil {
		return err
	}
	// Authorize after staging and verifying both files, including when
	// recovering just the sidecar. Once the first rename succeeds the
	// decision must be recorded even if the login then expires.
	return tmp.replace(dest, func() error {
		if tx.authorize != nil {
			if err := tx.authorize(); err != nil {
				return err
			}
			tx.authorize = nil
		}
		if tx.store == nil {
			return tx.marker.check()
		}
		if err := tx.store.ready(); err != nil {
			return err
		}
		if err := tx.marker.bound.CheckIdentity(); err != nil {
			return err
		}
		// The publisher rechecks dest after this callback. Keep the
		// other half of this decision bound across the same interval.
		if dest == &tx.source {
			return tx.review.bound.CheckIdentity()
		}
		if err := tx.source.bound.CheckIdentity(); err != nil {
			return fmt.Errorf("%w: %w", ErrRevisionChanged, err)
		}
		return nil
	})
}

func (tx *acceptance) clear() error {
	if tx.marker.bound != nil {
		return tx.marker.bound.Remove()
	}
	if err := tx.marker.check(); err != nil {
		return err
	}
	return os.Remove(tx.marker.name)
}
