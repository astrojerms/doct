package presentation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
)

// Lease pins one registry entry and one document directory. Only servers and
// lifecycle changes hold the lifetime flock. Readers, including long-running
// hosts, recheck the binding on every store operation instead of blocking them.
type Lease struct {
	Record
	Store  *review.Store
	Images asset.Set `json:"-"` // Launch-local snapshot, never part of Record.

	registry     *registry
	home, homeID string
	managedName  string // fixed source name for a verified session-directory binding
	dir, root    *boundfs.Root
	lock, meta   boundfs.File
	binding      registration // original, verified registration of a reopened lease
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
	if !boundfs.ValidSessionID(id) {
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
		// A lifetime lock excludes even an archive change. Only readers
		// can span one, and must verify the replacement from scratch.
		if l.held != nil || !l.sameBinding() {
			return errors.New("presentation binding changed; reopen the review")
		}
	}
	return l.checkCleanup()
}

// Archive and resume replace session.json, possibly more than once between
// reads. Compare against the original evidence, never against the last file
// seen by another caller sharing this store. Do not follow a new path.
func (l *Lease) sameBinding() bool {
	reg, meta, err := readRegistration(l.dir, l.homeID, l.binding.ReviewID)
	if err != nil || meta.Info.Mode() != l.meta.Info.Mode() {
		return false
	}
	reg.Archived = l.binding.Archived
	return reg == l.binding
}

// Cleanup publishes its intent under the review directory lock. Recheck it
// on every store validation, including a writer that waited for that lock.
func (l *Lease) checkCleanup() error {
	if err := l.registry.Absent(l.registry.cleanupPath(filepath.Base(l.home))); err != nil {
		return errors.New("cannot rule out interrupted cleanup; retry doct cleanup before reopening")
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

func (l *Lease) bindManagedRoot(private *boundfs.Root) error {
	l.root = l.dir
	if private == nil {
		return nil
	}
	// Keep the registry root independent of credential changes, including
	// when a failed launch must discard an unpublished managed copy.
	root, err := boundfs.Open(l.home)
	if err != nil {
		return err
	}
	root.ProtectFrom(private)
	if id, err := directoryID(root, ".", 0077); err != nil || id != l.homeID {
		root.Close()
		return errors.New("presentation directory changed")
	}
	l.root = root
	return nil
}

func (l *Lease) load(privateRoot *boundfs.Root) error {
	if err := l.checkCleanup(); err != nil {
		return err
	}
	reg, meta, err := readRegistration(l.dir, l.homeID, l.ReviewID)
	if err != nil {
		return err
	}
	if reg.Lock != lockIdentity(l.lock) {
		return errors.New("presentation lock does not match registration")
	}
	l.meta = meta
	l.binding = reg
	l.Record = reg.Record
	kind := string(l.lock.Data)
	l.managedName = managedSource(l.home, l.Path)
	if l.managedName != "" {
		if l.Temporary && kind != scratch || !l.Temporary && kind != kept {
			return errors.New("invalid managed storage class")
		}
		if err := l.bindManagedRoot(privateRoot); err != nil {
			return err
		}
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
		if privateRoot != nil {
			l.root.ProtectFrom(privateRoot)
		}
	}
	parent, err := directoryID(l.root, ".", 0)
	if err != nil || parent != reg.Parent {
		return errors.New("presentation source directory replaced")
	}
	return l.bind()
}

func reopen(id string, exclusive bool, private *boundfs.Root) (*Lease, error) {
	l, err := lease(id, "", exclusive)
	if err != nil {
		return nil, fmt.Errorf("open local presentation: %w", err)
	}
	if err := l.load(private); err != nil {
		l.Close()
		return nil, fmt.Errorf("presentation unavailable: %w", err)
	}
	return l, nil
}

// Open checks the registered pair without activating or unarchiving it.
func Open(id string) (*Lease, error) { return reopen(id, false, nil) }

func acquire(id string) (*Lease, error) { return reopen(id, true, nil) }

// OpenPrivate opens a registered credential without exposing it to the
// source, review, or image operations on this lease.
func (l *Lease) OpenPrivate(path string) (*os.File, error) {
	return l.root.OpenPrivate(path)
}

// Ordinary reads permit inspecting interrupted operations for recovery.
// A serving lease must also be able to accept submissions and finish.
func (l *Lease) checkJournal() error {
	return review.CheckPending(l.root, l.Store.Path())
}

// BindImages admits a launch's explicit grants under the verified source
// directory. Call once after opening and matching the review, before use.
func (l *Lease) BindImages(assets ...string) error {
	if len(assets) == 0 {
		return nil
	}
	// Persistent stdin is managed too. A promoted file now has its own
	// verified directory outside the registry.
	if l.managedName != "" || !markdown.IsDocument(l.Path) {
		return errManagedAssets
	}
	images, err := portable.BoundImages(l.root, l.Path, assets)
	if err != nil {
		return err
	}
	if err := l.Store.Check(nil); err != nil {
		return err
	}
	l.Images = images
	return nil
}

// PrepareResume excludes another host but leaves the archived state untouched
// on disk until the listener succeeds and the caller invokes Activate.
func PrepareResume(id string, assets ...string) (*Lease, error) {
	return (LaunchOptions{Assets: assets}).PrepareResume(id)
}

func (o LaunchOptions) PrepareResume(id string) (*Lease, error) {
	private, err := o.privateRoot()
	if err != nil {
		return nil, err
	}
	if private != nil {
		defer private.Close()
	}
	l, err := reopen(id, true, private)
	if err != nil {
		return nil, err
	}
	if err = l.checkJournal(); err == nil {
		err = l.BindImages(o.Assets...)
	}
	if err != nil {
		l.Close()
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
	if _, err := l.Activate(context.Background()); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Activate registers or unarchives a serving lease and returns the revision
// to announce. Call after listen and before concurrent use of the Store.
func (l *Lease) Activate(ctx context.Context) (string, error) {
	if l.held == nil {
		return "", errors.New("not a serving lease")
	}
	// A local acceptance or sync may have started since preparation.
	// Serialize final admission and registration with publication.
	unlock, err := l.root.LockContext(ctx, ".")
	if err != nil {
		return "", err
	}
	defer unlock()
	var revision string
	check := func() error {
		// An editor may have replaced the source while we waited. Check
		// the actual bytes, not just the binding, before publishing.
		doc, _, err := l.Store.Read(nil)
		if err != nil {
			return err
		}
		if err := l.checkJournal(); err != nil {
			return err
		}
		revision = doc.Revision()
		return ctx.Err()
	}
	if l.meta.Info != nil && !l.unarchive {
		err = check()
	} else {
		err = l.save(l.Record, check)
	}
	if err != nil {
		return "", err
	}
	l.unarchive = false
	return revision, nil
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
