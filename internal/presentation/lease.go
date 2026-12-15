package presentation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

// Lease pins one registry entry and one document directory. Only servers and
// lifecycle changes hold the lifetime flock. Readers, including long-running
// hosts, recheck the binding on every store operation instead of blocking them.
type Lease struct {
	Record
	Store *review.Store

	registry     *registry
	home, homeID string
	dir, root    *boundfs.Root
	lock, meta   boundfs.File
	held         *os.File
	unarchive    bool
	unpublished  []boundfs.File
}

// The original storage class is also stamped on the stable lock, not just
// the mutable record. Only a scratch session can ever be cleaned up.
const (
	scratch = "temporary"
	kept    = "persistent"
	inPlace = "external"
)

func lease(id, kind string, exclusive bool) (*Lease, error) {
	if !validID(id) {
		return nil, errors.New("expected an exact presentation review ID")
	}
	create := kind != ""
	r, err := openRegistry(create)
	if err != nil {
		return nil, err
	}
	l := &Lease{registry: r, home: filepath.Join(r.path, id)}
	l.ReviewID = id
	l.dir, l.homeID, err = r.directory(id, create)
	if err != nil {
		r.Close()
		return nil, err
	}
	if create {
		l.lock, err = publish(l.dir, lockName, []byte(kind))
	} else {
		l.lock, err = l.dir.Read(lockName, 32)
	}
	if err == nil && !private(l.lock) {
		err = errors.New("unsafe presentation lock owner or permissions")
	}
	if err == nil && exclusive {
		l.held, err = l.lock.TryLock()
		if err != nil {
			err = fmt.Errorf("presentation active or lock unavailable: %w", err)
		}
	}
	if err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func (l *Lease) validate() error {
	if err := l.registry.validate(false); err != nil {
		return err
	}
	if _, err := directoryID(l.dir, ".", 0077); err != nil {
		return err
	}
	if err := l.lock.CheckIdentity(); err != nil {
		return errors.New("presentation lock changed")
	}
	if l.meta.Info != nil && l.meta.CheckIdentity() != nil {
		return errors.New("presentation binding changed; reopen the review")
	}
	return nil
}

func (l *Lease) bind() error {
	store, err := review.NewStore(l.root, filepath.Base(l.Path), l.DocumentID, false, l.validate)
	if err != nil {
		return err
	}
	if _, _, err := store.Read(nil); err != nil {
		return err
	}
	l.Store = store
	return nil
}

func cleanupName(id string) string { return ".cleanup-" + id }

func (l *Lease) load() error {
	if err := l.registry.Absent(filepath.Join(l.registry.path[1:], cleanupName(l.ReviewID))); err != nil {
		return errors.New("cannot rule out interrupted cleanup; retry doct cleanup before reopening")
	}
	reg, meta, err := readRegistration(l.dir, l.homeID, l.ReviewID)
	if err != nil {
		return err
	}
	if reg.Lock != lockIdentity(l.lock) {
		return errors.New("presentation lock does not match registration")
	}
	l.meta = meta
	l.Record = reg.Record
	kind := string(l.lock.Data)
	if l.Path == filepath.Join(l.home, sourceName) {
		if l.Temporary && kind != scratch || !l.Temporary && kind != kept {
			return errors.New("invalid managed storage class")
		}
		l.root = l.dir
	} else {
		if l.Temporary || kind != inPlace && kind != scratch {
			return errors.New("invalid persistent storage class")
		}
		if err := outsideRegistry(l.Path); err != nil {
			return err
		}
		l.root, err = boundfs.Open(filepath.Dir(l.Path))
		if err != nil {
			return err
		}
	}
	parent, err := directoryID(l.root, ".", 0)
	if err != nil || parent != reg.Parent {
		return errors.New("presentation source directory replaced")
	}
	return l.bind()
}

func reopen(id string, exclusive bool) (*Lease, error) {
	l, err := lease(id, "", exclusive)
	if err != nil {
		return nil, fmt.Errorf("open local presentation: %w", err)
	}
	if err := l.load(); err != nil {
		l.Close()
		return nil, fmt.Errorf("presentation unavailable: %w", err)
	}
	return l, nil
}

// Open checks the registered pair without activating or unarchiving it.
func Open(id string) (*Lease, error) { return reopen(id, false) }

func acquire(id string) (*Lease, error) { return reopen(id, true) }

// PrepareResume excludes another host but leaves the archived state untouched
// on disk until the listener succeeds and the caller invokes Activate.
func PrepareResume(id string) (*Lease, error) {
	l, err := acquire(id)
	if err != nil {
		return nil, err
	}
	l.unarchive = l.Archived
	l.Archived = false
	return l, nil
}

// Resume takes the serving lease and unarchives the review immediately.
func Resume(id string) (*Lease, error) { return activate(PrepareResume(id)) }

func activate(l *Lease, err error) (*Lease, error) {
	if err != nil {
		return nil, err
	}
	if err := l.Activate(); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Activate publishes readiness state after listen and before serving or
// announcing the URL. It must precede concurrent use of the Store.
func (l *Lease) Activate() error {
	if l.held == nil {
		return errors.New("not a serving lease")
	}
	check := func() error { return l.Store.Check(nil) }
	if l.meta.Info != nil && !l.unarchive {
		return check()
	}
	if err := l.save(l.Record, check); err != nil {
		return err
	}
	l.unarchive = false
	return nil
}

// MatchPath checks a host's launch target without following aliases or
// allowing a cleaned path to hide a symlink before a '..' component.
func (l *Lease) MatchPath(path string) bool {
	name, root, err := sourcePath(path)
	if err != nil {
		return false
	}
	defer root.Close()
	return name == l.Path && l.Store.Check(nil) == nil && root.Dir(".", false) == nil
}

// discard removes the lock and the now-empty directory. Never recursively
// delete, even for an unpublished session whose startup was interrupted.
func (l *Lease) discard() error {
	parent, _, err := l.registry.OpenDir(l.registry.path[1:])
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := l.dir.Absent(metaName); err != nil {
		return err
	}
	if err := l.lock.Remove(); err != nil {
		return err
	}
	if err := l.dir.Dir(".", false); err != nil {
		return err
	}
	return removeSession(parent, l.ReviewID)
}

func (l *Lease) abort() error {
	for _, file := range l.unpublished {
		if err := file.Check(); err != nil {
			return err
		}
	}
	for i := len(l.unpublished) - 1; i >= 0; i-- {
		if err := l.unpublished[i].Remove(); err != nil {
			return err
		}
	}
	return l.discard()
}

// Close releases the binding after its final user exits. Never remove a
// published session, or an in-place document or sidecar, on shutdown.
func (l *Lease) Close() error {
	var err error
	if l.held != nil && l.meta.Info == nil && l.unpublished != nil {
		err = l.abort()
	}
	if l.root != nil && l.root != l.dir {
		err = errors.Join(err, l.root.Close())
	}
	err = errors.Join(err, l.dir.Close(), l.registry.Close())
	if l.held != nil {
		err = errors.Join(err, l.held.Close())
	}
	return err
}
