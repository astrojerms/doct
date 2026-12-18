package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/dirlock"
	"github.com/astrojerms/doct/internal/document"
)

const sidecarSuffix = ".doct.json"

// ErrRevisionChanged means the Markdown no longer matches the expected bytes.
var ErrRevisionChanged = errors.New("revision changed during update")

// ErrReviewCapacity means the candidate exceeded a shared review limit
// before staging. It does not describe failures reading an existing review.
var ErrReviewCapacity = errors.New("review storage limit exceeded")

// ErrPublicationUncertain marks a failed bound write whose replacement may
// already be visible, including failure to sync or verify a successful rename.
var ErrPublicationUncertain = errors.New("cannot confirm review publication")

// Load reads the review beside a Markdown path. A missing review has no ID.
func Load(path string) (File, error) {
	file, _, err := load(path+sidecarSuffix, false)
	if err != nil || file.Version < 5 {
		return file, err
	}
	doc, err := document.Read(path)
	if err != nil {
		return File{}, err
	}
	if err := file.ValidateSource(path, doc.Markdown); err != nil {
		return File{}, err
	}
	return file, nil
}

// LoadWithAssets checks the sidecar against the caller's exact snapshot,
// without reopening the source or looking up any images on disk.
func LoadWithAssets(doc document.Snapshot, images asset.Set) (Source, File, error) {
	file, _, err := load(doc.Path+sidecarSuffix, false)
	if err != nil {
		return Source{}, File{}, err
	}
	source := Source{Snapshot: doc, images: images}
	if err := source.validate(&file); err != nil {
		return Source{}, File{}, err
	}
	return source, file, nil
}

func load(name string, managed bool) (File, diskFile, error) {
	var original diskFile
	_, err := boundfs.LocalReviewPath(name, false)
	if err == nil {
		original, err = readRegular(name, managed)
	}
	if errors.Is(err, os.ErrNotExist) {
		return File{Version: 1, Threads: []Thread{}}, diskFile{name: name}, nil
	}
	if err != nil {
		return File{}, diskFile{}, err
	}
	decode := Decode
	if managed {
		decode = DecodeShared
	}
	file, err := decode(original.data)
	if err != nil {
		return File{}, diskFile{}, fmt.Errorf("invalid review %q: %w", name, err)
	}
	return file, original, nil
}

type diskFile struct {
	name  string
	info  os.FileInfo
	data  []byte
	bound *boundfs.File
}

func boundFile(name string, f boundfs.File) diskFile {
	return diskFile{name: name, info: f.Info, data: f.Data, bound: &f}
}

func readRegular(name string, managed bool) (diskFile, error) {
	if !managed {
		return readRegularLimit(name, -1)
	}
	file, err := readRegularLimit(name, MaxSharedBytes)
	if errors.Is(err, errFileTooLarge) {
		return diskFile{}, fmt.Errorf("presentation file exceeds %d byte limit", MaxSharedBytes)
	}
	return file, err
}

var errFileTooLarge = errors.New("file too large")

func readRegularLimit(name string, limit int64) (diskFile, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return diskFile{}, err
	}
	if !info.Mode().IsRegular() {
		return diskFile{}, fmt.Errorf("%q must be a regular file, not a link or special file", name)
	}
	f, err := os.OpenFile(name, os.O_RDONLY|reviewOpenFlags, 0)
	if err != nil {
		return diskFile{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return diskFile{}, err
	}
	if !opened.Mode().IsRegular() {
		return diskFile{}, fmt.Errorf("%q is not a regular file", name)
	}
	var r io.Reader = f
	if limit >= 0 {
		if opened.Size() > limit {
			return diskFile{}, errFileTooLarge
		}
		// Bound the read even if the file grows after Stat.
		r = io.LimitReader(f, limit+1)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return diskFile{}, err
	}
	if limit >= 0 && int64(len(data)) > limit {
		return diskFile{}, errFileTooLarge
	}
	return diskFile{name: name, info: opened, data: data}, nil
}

// Metadata alone misses same-size edits on filesystems with coarse timestamps.
// This detects intervening saves, not writers racing the final check and rename.
func (original diskFile) check() error {
	if original.bound != nil {
		return original.bound.Check()
	}
	current, err := readRegularLimit(original.name, int64(len(original.data)))
	if original.info == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil && !errors.Is(err, errFileTooLarge) {
		return err
	}
	if err != nil || original.info == nil || !os.SameFile(original.info, current.info) || !bytes.Equal(original.data, current.data) {
		return fmt.Errorf("%q changed during update", original.name)
	}
	// A rename during the read leaves our descriptor on the old inode.
	return original.checkIdentity()
}

func (original diskFile) checkIdentity() error {
	current, err := os.Lstat(original.name)
	if err != nil {
		return err
	}
	if !os.SameFile(original.info, current) || original.info.Mode() != current.Mode() ||
		original.info.Size() != current.Size() || !original.info.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("%q changed during update", original.name)
	}
	return nil
}

func lockReview(name string) (*os.File, bool, error) {
	if _, err := boundfs.LocalReviewPath(name, false); err != nil {
		return nil, false, err
	}
	// Unlike filepath.Dir, Split preserves symlink/.. path components.
	dir, _ := filepath.Split(name)
	if dir == "" {
		dir = "."
	}
	lock, err := dirlock.Lock(dir)
	if err != nil {
		return nil, false, fmt.Errorf("lock review directory %q: %w", dir, err)
	}
	managed, err := boundfs.CheckReviewLock(int(lock.Fd()))
	if err != nil {
		lock.Close()
		return nil, false, err
	}
	return lock, managed, nil
}

// Update applies fn to the latest review under a directory lock. A failed
// update never publishes the candidate, including on first initialization.
func Update(doc document.Snapshot, fn func(*File) error) error {
	return UpdateChecked(doc, nil, func(f *File) (bool, error) { return true, fn(f) })
}

// UpdateChecked checks the original review ID ("" before initialization)
// under lock, both before fn and at publication. Returning false, nil from
// fn verifies the same preconditions but skips a redundant publication.
func UpdateChecked(doc document.Snapshot, check func(string) error, fn func(*File) (bool, error)) error {
	return LocalWriter{Path: doc.Path}.update(doc, check, nil, func(_ *Source, f *File) (bool, error) { return fn(f) })
}

// LocalWriter targets one adjacent review. Observe is optional and receives
// only filesystem observations, never a client's expected ID or a candidate
// that has not yet been published.
type LocalWriter struct {
	Path    string
	Observe func(time.Time, string, error)
}

// Start after acquiring the lock: a participant may have joined while we
// waited. Report the loaded ID before checking any grant or write guard.
func (local LocalWriter) load(managed bool) (File, diskFile, error) {
	started := time.Now()
	file, original, err := load(local.Path+sidecarSuffix, managed)
	if local.Observe != nil {
		local.Observe(started, file.DocumentID, err)
	}
	return file, original, err
}

// UpdateWithAssets shares the checked source inventory with the update.
func (local LocalWriter) UpdateWithAssets(check func(string) error, images asset.Set, fn func(*Source, *File) (bool, error)) error {
	started := time.Now()
	doc, err := document.Read(local.Path)
	if err != nil {
		if local.Observe != nil {
			local.Observe(started, "", err)
		}
		return err
	}
	return local.update(doc, check, images, fn)
}

func (local LocalWriter) update(doc document.Snapshot, check func(string) error, images asset.Set, fn func(*Source, *File) (bool, error)) error {
	name := doc.Path + sidecarSuffix
	lock, managed, err := lockReview(name)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := checkLocalPending(doc.Path); err != nil {
		return err
	}

	if managed && len(doc.Markdown) > MaxSharedBytes {
		return fmt.Errorf("presentation source exceeds %d byte limit", MaxSharedBytes)
	}
	file, original, err := local.load(managed)
	if err != nil {
		return err
	}
	w := writeSet{
		dir:     lock.Name(),
		managed: managed,
		source:  diskFile{name: doc.Path, data: doc.Markdown},
		review:  original,
	}
	if local.Observe != nil && original.info == nil {
		w.initialized = local.Observe
	}
	return w.update(file, check, images, fn)
}

// A writeSet belongs to one locked operation. Single-file callers supply
// their inspected Markdown; a workspace loads both files under its locks.
type writeSet struct {
	store          *Store
	dir            string // single-file staging directory, preserving symlink/..
	managed        bool   // ordinary path writer in a locked presentation directory
	source, review diskFile
	initialized    func(time.Time, string, error)
}

func (w *writeSet) bounded() bool {
	return w.store != nil || w.managed
}

func (w *writeSet) snapshot() document.Snapshot {
	return document.Snapshot{Path: w.source.name, Markdown: w.source.data}
}

func (w *writeSet) encode(file *File) ([]byte, error) {
	data, err := encodeReview(file)
	if err != nil {
		return nil, err
	}
	if err := checkReviewOutput(data, w.bounded()); err != nil {
		return nil, err
	}
	return data, nil
}

func checkReviewOutput(data []byte, bounded bool) error {
	if bounded {
		if err := checkSharedLimits(data); err != nil {
			return fmt.Errorf("%w: %w", ErrReviewCapacity, err)
		}
	}
	return nil
}

func (w *writeSet) update(file File, check func(string) error, images asset.Set, fn func(*Source, *File) (bool, error)) error {
	documentID := file.DocumentID
	if check != nil {
		if err := check(documentID); err != nil {
			return err
		}
	}
	source := Source{Snapshot: w.snapshot(), images: images}
	if w.review.info == nil {
		file = NewFile()
	} else if err := source.validate(&file); err != nil {
		return err
	}
	write, err := fn(&source, &file)
	if err != nil {
		return err
	}
	if w.store != nil && file.DocumentID != documentID {
		return errWrongReview
	}
	var tmp stagedFile
	if write {
		if err := source.validate(&file); err != nil {
			return err
		}
		data, err := w.encode(&file)
		if err != nil {
			return err
		}
		tmp, err = w.stage(w.review.name, data, 0600)
		if err != nil {
			return fmt.Errorf("save review %q: %w", w.review.name, err)
		}
		defer tmp.discard()
	}
	if err := w.checkUpdate(write); err != nil {
		return err
	}
	commit := func() error {
		if check != nil {
			if err := check(documentID); err != nil {
				return err
			}
		}
		if w.store == nil {
			return checkLocalPending(w.source.name)
		}
		if err := w.store.ready(); err != nil {
			return err
		}
		if err := w.store.uninterrupted(); err != nil {
			return err
		}
		if err := w.source.bound.CheckIdentity(); err != nil {
			return fmt.Errorf("%w: %w", ErrRevisionChanged, err)
		}
		if !write {
			return w.review.bound.CheckIdentity()
		}
		return nil
	}
	if !write {
		return commit()
	}
	if w.initialized == nil {
		return tmp.replace(&w.review, commit)
	}
	started := time.Now()
	if err := tmp.replace(&w.review, commit); err != nil {
		return err
	}
	w.initialized(started, file.DocumentID, nil)
	return nil
}

func (w *writeSet) checkUpdate(write bool) error {
	if w.store != nil {
		if err := w.source.check(); err != nil {
			return fmt.Errorf("%w: %w", ErrRevisionChanged, err)
		}
		if write {
			// Bound publication rechecks the destination before rename.
			return nil
		}
		return w.review.check()
	}
	if err := w.review.check(); err != nil {
		return err
	}
	if w.review.info != nil {
		info, err := os.Stat(w.source.name)
		if err != nil {
			return err
		}
		if os.SameFile(info, w.review.info) {
			return errors.New("review and document refer to the same file")
		}
	}
	current, err := document.Read(w.source.name)
	if err != nil {
		return err
	}
	if !bytes.Equal(w.source.data, current.Markdown) {
		return fmt.Errorf("document %q %w", w.source.name, ErrRevisionChanged)
	}
	return nil
}

func encodeReview(file *File) ([]byte, error) {
	if err := file.Validate(); err != nil {
		return nil, fmt.Errorf("invalid review update: %w", err)
	}
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(file); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

type stagedFile struct {
	diskFile
	privateDir string
	prepared   *boundfs.Stage
}

func (w *writeSet) stage(name string, data []byte, mode os.FileMode) (stagedFile, error) {
	if w.store == nil {
		return stage(w.dir, data, mode)
	}
	tmp, err := w.store.root.Stage(name, data, mode)
	if err != nil {
		return stagedFile{}, err
	}
	return stagedFile{diskFile: diskFile{info: tmp.Info, data: data}, prepared: tmp}, nil
}

func stage(dir string, data []byte, mode os.FileMode) (stagedFile, error) {
	var staged stagedFile
	if mode&0077 != 0 {
		// Install the final permissions before rename, but keep even a
		// crash leftover inaccessible until the rename publishes it.
		private, err := os.MkdirTemp(dir, ".doct-*")
		if err != nil {
			return stagedFile{}, err
		}
		staged.privateDir = private
		dir = private
	}
	tmp, err := os.CreateTemp(dir, ".doct-*")
	if err == nil {
		staged.diskFile, err = writeNew(tmp, data, mode)
	}
	if err != nil {
		staged.discard()
		return stagedFile{}, err
	}
	return staged, nil
}

// writeNew takes ownership of a newly created file, never an existing path.
func writeNew(f *os.File, data []byte, mode os.FileMode) (diskFile, error) {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	var info os.FileInfo
	if err == nil {
		info, err = f.Stat()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return diskFile{}, errors.Join(err, os.Remove(f.Name()))
	}
	return diskFile{name: f.Name(), info: info, data: data}, nil
}

func (tmp *stagedFile) publish(name string) error {
	if err := tmp.checkIdentity(); err != nil {
		return err
	}
	if err := os.Rename(tmp.name, name); err != nil {
		return err
	}
	tmp.name = ""
	return nil
}

// Even when a directory sync fails, report a successful rename to the
// acceptance protocol: from that point on, recovery needs the journal.
func (tmp *stagedFile) replace(dest *diskFile, check func() error) error {
	if tmp.prepared != nil {
		published, err := tmp.prepared.PublishChecked(dest.bound, check)
		if published.Info != nil {
			*dest = boundFile(dest.name, published)
		}
		if err != nil && (published.Info != nil || errors.Is(err, boundfs.ErrRenameUncertain)) {
			return fmt.Errorf("%w: %w", ErrPublicationUncertain, err)
		}
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := tmp.publish(dest.name); err != nil {
		return err
	}
	dest.info, dest.data = tmp.info, tmp.data
	return nil
}

func (tmp *stagedFile) discard() {
	if tmp.prepared != nil {
		tmp.prepared.Discard()
		return
	}
	if tmp.name != "" {
		if info, err := os.Lstat(tmp.name); err == nil && os.SameFile(info, tmp.info) {
			os.Remove(tmp.name)
		}
		tmp.name = ""
	}
	if tmp.privateDir != "" {
		os.Remove(tmp.privateDir)
		tmp.privateDir = ""
	}
}
