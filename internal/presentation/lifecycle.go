package presentation

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

// Take the nonblocking session lease first, then serialize with ordinary
// writers to the adjacent review. Keep both until the binding is settled.
func lockInactive(id string) (*Lease, func(), error) {
	l, err := acquire(id)
	if err != nil {
		return nil, nil, err
	}
	unlock, err := l.root.Lock(".")
	if err != nil {
		l.Close()
		return nil, nil, err
	}
	return l, func() {
		unlock()
		l.Close()
	}, nil
}

// Archive changes only the local listing. It does not finish a review.
func Archive(id string) (Record, error) {
	l, release, err := lockInactive(id)
	if err != nil {
		return Record{}, err
	}
	defer release()
	if l.Archived {
		return l.Record, nil
	}
	next := l.Record
	next.Archived = true
	if err := l.save(next, func() error { return l.Store.Check(nil) }); err != nil {
		return Record{}, err
	}
	return next, nil
}

type scratchPair struct {
	lease           *Lease
	source, sidecar boundfs.File
}

// Only the selected session's own fixed names can ever be removed. Read the
// raw sidecar rather than encoding a new copy of its decoded discussion.
func (l *Lease) scratch() (scratchPair, error) {
	name := l.managedName
	if !l.Temporary || name == "" {
		return scratchPair{}, errors.New("requires a temporary presentation")
	}
	source, err := l.root.Read(name, review.MaxSharedBytes)
	if err != nil {
		return scratchPair{}, err
	}
	if !utf8.Valid(source.Data) {
		return scratchPair{}, errors.New("invalid UTF-8 in temporary source")
	}
	sidecar, err := l.root.Read(review.ReviewPath(name, l.DocumentID, false), review.MaxSharedBytes)
	if err != nil {
		return scratchPair{}, err
	}
	if !owned(source.Info) || !owned(sidecar.Info) {
		return scratchPair{}, errors.New("temporary review files must belong to the current user")
	}
	file, err := review.DecodeShared(sidecar.Data)
	if err != nil || file.DocumentID != l.DocumentID || file.ValidateSource(name, source.Data) != nil {
		return scratchPair{}, errors.New("temporary review does not match the presentation")
	}
	p := scratchPair{l, source, sidecar}
	return p, p.check()
}

func (p scratchPair) check() error {
	if err := p.source.Check(); err != nil {
		return err
	}
	if err := p.sidecar.Check(); err != nil {
		return err
	}
	l := p.lease
	for _, name := range []string{
		review.JournalPath(l.managedName, l.DocumentID, false),
		review.JournalPath(l.managedName, l.DocumentID, true),
		review.ReviewPath(l.managedName, l.DocumentID, true),
	} {
		if err := l.root.Absent(name); err != nil {
			return errors.New("resolve interrupted acceptance or conflicting review storage first")
		}
	}
	return l.validate()
}

func (p scratchPair) remove() error {
	if err := p.sidecar.Check(); err != nil {
		return err
	}
	if err := p.source.Remove(); err != nil {
		return err
	}
	return p.sidecar.Remove()
}

// Promote publishes both files before switching the registry. A failure or
// interruption between those commits leaves an independently usable copy,
// not permission to overwrite it on retry.
func Promote(id, dir string) (Record, error) {
	l, release, err := lockInactive(id)
	if err != nil {
		return Record{}, err
	}
	defer release()
	pair, err := l.scratch()
	if err != nil {
		return Record{}, err
	}
	// Open the supplied parent before cleaning: link/../ must not erase a
	// component that would redirect the actual operation.
	dir = strings.TrimRight(dir, "/")
	parent, base := filepath.Split(dir)
	if parent == "" {
		parent = "."
	}
	root, err := boundfs.Open(parent)
	if err != nil {
		return Record{}, err
	}
	defer root.Close()
	absolute, err := filepath.Abs(dir)
	if err != nil || !utf8.ValidString(absolute) {
		return Record{}, errors.New("cannot obtain an absolute UTF-8 destination path")
	}
	next := l.Record
	next.Path = filepath.Join(absolute, l.managedName)
	next.Temporary = false
	if err := outsideRegistry(next.Path); err != nil {
		return Record{}, err
	}
	stage, err := root.StageDir(base, pair.source, pair.sidecar)
	if err != nil {
		return Record{}, fmt.Errorf("promotion needs a new directory under a safe parent: %w", err)
	}
	defer stage.Discard()
	if err := stage.Publish(pair.check); err != nil {
		return Record{}, fmt.Errorf("publish saved review: %w", err)
	}
	return pair.rebind(next, stage)
}

// Both cooperating directory locks are held. Keep the old pair until the
// replacement record is durable, even when the destination is already visible.
func (pair scratchPair) rebind(next Record, stage *boundfs.DirStage) (Record, error) {
	if err := pair.lease.save(next, func() error {
		if err := pair.check(); err != nil {
			return err
		}
		return stage.Check()
	}); err != nil {
		return Record{}, fmt.Errorf("saved directory published; check the session binding before retrying: %w", err)
	}
	// Never roll back a published directory or consult stale registration
	// metadata. Only the original verified files are eligible for removal.
	if err := stage.Check(); err != nil {
		return Record{}, err
	}
	if err := pair.remove(); err != nil {
		return Record{}, fmt.Errorf("review promoted, but could not retire temporary files: %w", err)
	}
	return next, nil
}

// The intent lives beside the session, not inside it: it remains available
// even after the registration, lifetime lock or directory itself is gone.
// No pathname from the intent is used for I/O.
type cleanupIntent struct {
	ReviewID string   `json:"review_id"`
	Home     string   `json:"home"`
	Files    []string `json:"files"`
}

// Unlink in this order. Only an exact suffix can survive an interruption.
func cleanupNames(source string) []string {
	return []string{source, review.ReviewPath(source, "", false), metaName, lockName}
}

func (r *registry) cleanupPath(id string) string {
	return filepath.Join(r.path[1:], boundfs.CleanupName(id))
}

func (l *Lease) beginCleanup() (boundfs.File, []boundfs.File, error) {
	if !l.Archived {
		return boundfs.File{}, nil, errors.New("archive the temporary presentation before cleanup")
	}
	pair, err := l.scratch()
	if err != nil {
		return boundfs.File{}, nil, err
	}
	if err := l.dir.CheckEntries(".", cleanupNames(l.managedName)...); err != nil {
		return boundfs.File{}, nil, fmt.Errorf("unexpected entries in temporary storage; keeping the session: %w", err)
	}
	files := []boundfs.File{pair.source, pair.sidecar, l.meta, l.lock}
	intent := cleanupIntent{ReviewID: l.ReviewID, Home: l.homeID, Files: make([]string, len(files))}
	for i, file := range files {
		intent.Files[i] = file.Fingerprint()
	}
	data, err := json.Marshal(intent)
	if err != nil {
		return boundfs.File{}, nil, err
	}
	stage, err := l.registry.Stage(l.registry.cleanupPath(l.ReviewID), data, 0600)
	if err != nil {
		return boundfs.File{}, nil, err
	}
	defer stage.Discard()
	marker, err := stage.PublishChecked(nil, pair.check)
	return marker, files, err
}

// Cleanup is explicit, never recursive and never accepts a filesystem path.
func Cleanup(id string) error {
	if !boundfs.ValidSessionID(id) {
		return errors.New("expected an exact presentation review ID")
	}
	r, err := openRegistry(false)
	if err != nil {
		return err
	}
	marker, err := r.Read(r.cleanupPath(id), maxRecord)
	if err == nil {
		defer r.Close()
		return r.retryCleanup(id, marker)
	}
	r.Close()
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	l, release, err := lockInactive(id)
	if err != nil {
		return err
	}
	defer release()
	marker, files, err := l.beginCleanup()
	if err != nil {
		return err
	}
	held, err := marker.TryLock()
	if err != nil {
		return err
	}
	defer held.Close()
	return l.registry.finishCleanup(id, marker, l.dir, cleanupNames(l.managedName), files)
}

func (r *registry) retryCleanup(id string, marker boundfs.File) error {
	var intent cleanupIntent
	names := cleanupNames(sourceName)
	if !private(marker) || strictjson.Decode(marker.Data, &intent, nil) != nil ||
		intent.ReviewID != id || intent.Home == "" || len(intent.Files) != len(names) {
		return errors.New("invalid cleanup record")
	}
	for _, token := range intent.Files {
		if _, err := hex.DecodeString(token); len(token) != 64 || err != nil {
			return errors.New("invalid cleanup fingerprint")
		}
	}
	// Serialize retries even when the lifetime lock has already been removed.
	held, err := marker.TryLock()
	if err != nil {
		return err
	}
	defer held.Close()
	// A failed publication sync may still have left a visible intent.
	if err := marker.Sync(); err != nil {
		return err
	}
	dir, home, err := r.directory(id, false)
	if errors.Is(err, os.ErrNotExist) {
		// Directory removal committed; only the registry marker remains.
		if err := r.validate(false); err != nil {
			return err
		}
		return marker.Remove()
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	if home != intent.Home {
		return errors.New("temporary presentation directory replaced")
	}
	lock, err := dir.Read(lockName, 32)
	if err == nil {
		if !private(lock) || string(lock.Data) != scratch {
			return errors.New("temporary presentation lock changed")
		}
		active, err := lock.TryLock()
		if err != nil {
			return fmt.Errorf("presentation active or lock unavailable: %w", err)
		}
		defer active.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	unlock, err := dir.LockForCleanup()
	if err != nil {
		return err
	}
	defer unlock()

	// The checked registration selects the fixed pair. If it is already
	// gone, only a format-independent suffix (the lock or nothing) may remain.
	first := 0
	reg, meta, err := readRegistration(dir, home, id)
	if err == nil {
		name := managedSource(filepath.Join(r.path, id), reg.Path)
		if name == "" || !reg.Archived || !reg.Temporary || reg.Parent != home ||
			lock.Info == nil || reg.Lock != lockIdentity(lock) {
			return errors.New("temporary presentation registration changed")
		}
		names = cleanupNames(name)
	} else if errors.Is(err, os.ErrNotExist) {
		first = len(names) - 1
	} else {
		return errors.New("temporary presentation registration changed")
	}

	for first < len(names) && dir.Absent(names[first]) == nil {
		first++
	}
	if lock.Info == nil && first != len(names) {
		return errors.New("temporary presentation lock missing")
	}
	if err := dir.CheckEntries(".", names[first:]...); err != nil {
		return fmt.Errorf("unexpected entries during interrupted cleanup: %w", err)
	}
	files := make([]boundfs.File, len(names))
	for i := first; i < len(names); i++ {
		var file boundfs.File
		switch names[i] {
		case lockName:
			file = lock
		case metaName:
			file = meta
		default:
			file, err = dir.Read(names[i], review.MaxSharedBytes)
			if err != nil {
				return err
			}
		}
		if !owned(file.Info) || file.Fingerprint() != intent.Files[i] {
			return errors.New("temporary presentation file changed during cleanup")
		}
		files[i] = file
	}
	return r.finishCleanup(id, marker, dir, names, files[first:])
}

func (r *registry) finishCleanup(id string, marker boundfs.File, dir *boundfs.Root, names []string, files []boundfs.File) error {
	for {
		if err := r.validate(false); err != nil {
			return err
		}
		if _, err := directoryID(dir, ".", 0077); err != nil {
			return err
		}
		if err := marker.Check(); err != nil {
			return err
		}
		if err := dir.CheckEntries(".", names[len(names)-len(files):]...); err != nil {
			return err
		}
		if len(files) == 0 {
			break
		}
		for _, file := range files[1:] {
			if err := file.CheckIdentity(); err != nil {
				return err
			}
		}
		if err := files[0].Remove(); err != nil {
			return err
		}
		files = files[1:]
	}
	parent, _, err := r.OpenDir(r.path[1:])
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := dir.Dir(".", false); err != nil {
		return err
	}
	if err := removeSession(parent, id); err != nil {
		return err
	}
	return marker.Remove()
}
