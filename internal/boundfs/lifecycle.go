//go:build darwin || linux

package boundfs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"

	"golang.org/x/sys/unix"
)

// Fingerprint binds the checked path, identity, change stamp and bytes across
// invocations. Identical bytes alone must not authorize deleting a new file.
func (f File) Fingerprint() string {
	h := sha256.New()
	s := f.stat
	fmt.Fprintf(h, "%s:%d:%d:%d:%d:%d:%d:", f.name, s.dev, s.ino, s.mode, s.size, s.mtime.Nano(), s.ctime.Nano())
	h.Write(f.Data)
	return hex.EncodeToString(h.Sum(nil))
}

// CheckEntries requires the exact inventory of a managed directory. It does
// not authorize opening or deleting those names; use checked files for that.
func (r *Root) CheckEntries(dir string, names ...string) error {
	match, err := r.matchEntries(dir, names, false)
	if err != nil {
		return err
	}
	if !match {
		return errChanged
	}
	return nil
}

// MatchPrivateEntries requires an owner-private 0700 directory. Only an
// inventory mismatch returns false without an error; a lost binding or
// incomplete inspection is not evidence of extra or missing entries.
func (r *Root) MatchPrivateEntries(dir string, names ...string) (bool, error) {
	return r.matchEntries(dir, names, true)
}

func (r *Root) matchEntries(dir string, names []string, private bool) (bool, error) {
	fd, err := r.directory(dir, false)
	if err != nil {
		return false, err
	}
	f := os.NewFile(uintptr(fd), dir)
	defer f.Close()
	if private {
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			return false, err
		}
		if !privateDir(&st) || st.Mode != unix.S_IFDIR|0700 {
			return false, errUnsafe
		}
	}
	entries, err := f.Readdirnames(len(names) + 1)
	if err != nil && err != io.EOF {
		return false, err
	}
	if len(entries) != len(names) {
		return false, nil
	}
	for _, entry := range entries {
		if !slices.Contains(names, entry) {
			return false, nil
		}
	}
	return true, nil
}

// DirStage keeps the new directory locked across publication and any change
// to the caller's registration. Never release it by reopening a pathname.
type DirStage struct {
	root      *Root
	dir, name string
	fd        int
	binding   identity
	names     []string
	files     []File
	state     *checkoutFile
}

// StageDir copies checked snapshots under their basenames to a new private
// directory. Defer Discard even on success. Keep the snapshots unchanged.
func (r *Root) StageDir(name string, files ...File) (*DirStage, error) {
	if !valid(name) || name == "." || path.Base(name) != name || len(files) == 0 {
		return nil, fs.ErrInvalid
	}
	if err := r.Absent(name); err != nil {
		return nil, err
	}
	return r.stageDir(name, files)
}

func (r *Root) stageDir(name string, files []File) (*DirStage, error) {
	parent, err := r.parent(name)
	if err != nil {
		return nil, err
	}
	defer unix.Close(parent)
	dir := ".doct-" + rand.Text()
	fd, st, err := createStageDir(parent, dir)
	if err != nil {
		return nil, err
	}
	s := &DirStage{root: r, dir: dir, name: name, fd: fd, binding: id(&st), names: make([]string, 0, len(files)), files: make([]File, 0, len(files))}
	if err := r.bind(dir, fd, &st); err != nil {
		s.Discard()
		return nil, err
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		s.Discard()
		return nil, err
	}
	for _, file := range files {
		if err := s.add(file); err != nil {
			s.Discard()
			return nil, err
		}
	}
	return s, nil
}

func (s *DirStage) add(file File) error {
	base := path.Base(file.name)
	stage, err := s.root.Stage(s.dir+"/"+base, file.Data, 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	saved, err := stage.Publish(nil)
	if saved.Info != nil {
		s.files = append(s.files, saved)
		s.names = append(s.names, base)
	}
	return err
}

func (s *DirStage) bound(parent int) bool {
	var st unix.Stat_t
	return unix.Fstatat(parent, s.dir, &st, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		privateDir(&st) && id(&st) == s.binding
}

// Check verifies both the bytes and the directory through the current name.
func (s *DirStage) Check() error {
	if s.fd < 0 {
		return fs.ErrClosed
	}
	for _, file := range s.files {
		if err := file.Check(); err != nil {
			return err
		}
	}
	if s.state != nil {
		if err := s.checkState(); err != nil {
			return err
		}
	}
	if err := s.root.CheckEntries(s.dir, s.names...); err != nil {
		return err
	}
	if !s.bound(s.root.fd) {
		return errChanged
	}
	return nil
}

// Publish switches names atomically without replacing even an empty directory.
// A failed sync or recheck after rename leaves the entire copy in place.
func (s *DirStage) Publish(check func() error) error {
	if s.dir == s.name || s.fd < 0 {
		return fs.ErrClosed
	}
	if err := unix.Fsync(s.fd); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	if err := s.Check(); err != nil {
		return err
	}
	parent, err := s.root.parent(s.name)
	if err != nil {
		return err
	}
	defer unix.Close(parent)
	if !s.bound(parent) {
		return errChanged
	}
	if err := publishExclusive(parent, s.dir, parent, s.name); err != nil {
		return err
	}
	s.published(s.root)
	return errors.Join(unix.Fsync(parent), s.Check())
}

func (s *DirStage) published(root *Root) {
	s.dir = s.name
	s.root = root
	for i := range s.files {
		s.files[i].root = root
		s.files[i].name = s.dir + "/" + s.names[i]
	}
	if s.state != nil {
		s.state.file.name = s.dir + "/" + s.state.path
	}
}

// Discard only removes our checked, unpublished files. If someone changed
// the directory or added anything, never recurse or remove a replacement.
func (s *DirStage) Discard() {
	if s.fd < 0 {
		return
	}
	// The nested checkout state must still be checked and removed relative
	// to this descriptor before it is retired.
	defer func() {
		unix.Close(s.fd)
		s.fd = -1
	}()
	if s.dir == s.name {
		return
	}
	parent, err := s.root.parent(s.name)
	if err != nil {
		return
	}
	defer unix.Close(parent)
	if s.bound(parent) {
		for _, f := range s.files {
			f.Remove()
		}
		if s.state != nil {
			s.discardState()
		}
		if s.bound(parent) {
			unix.Unlinkat(parent, s.dir, unix.AT_REMOVEDIR)
		}
	}
}
