//go:build darwin || linux

package boundfs

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// Stage owns a private directory under the destination's parent. This keeps
// even a source with public final permissions private until publication.
type Stage struct {
	Info os.FileInfo

	root      *Root
	name      string
	data      []byte
	dir       string
	fd        int
	binding   identity
	file      *os.File
	stat      stamp
	published bool
}

const stagedName = "data"

// Stage writes and syncs the proposed bytes but does not publish. Keep data
// unchanged and defer Discard, including on successful publication.
func (r *Root) Stage(name string, data []byte, mode os.FileMode) (*Stage, error) {
	parent, err := r.parent(name)
	if err != nil {
		return nil, err
	}
	defer unix.Close(parent)
	if _, err := r.entry(parent, path.Base(name)); err != nil && err != unix.ENOENT {
		return nil, err
	}
	dir := ".doct-" + rand.Text()
	if err := unix.Mkdirat(parent, dir, 0700); err != nil {
		return nil, err
	}
	fd, st, err := openDir(parent, dir)
	if err != nil {
		return nil, err
	}
	if !privateDir(&st) {
		unix.Close(fd)
		return nil, errUnsafe
	}
	s := &Stage{root: r, name: name, data: data, dir: dir, fd: fd, binding: id(&st)}
	if err := s.prepare(mode.Perm()); err != nil {
		s.Discard()
		return nil, err
	}
	return s, nil
}

func privateDir(st *unix.Stat_t) bool {
	return st.Mode&unix.S_IFMT == unix.S_IFDIR && st.Mode&0077 == 0 && int(st.Uid) == os.Geteuid()
}

func (s *Stage) prepare(mode os.FileMode) error {
	fd, err := unix.Openat(s.fd, stagedName, openFlags|unix.O_CREAT|unix.O_EXCL|unix.O_RDWR, 0600)
	if err != nil {
		return err
	}
	s.file = os.NewFile(uintptr(fd), stagedName)
	if _, err := s.file.Write(s.data); err != nil {
		return err
	}
	if err := s.file.Chmod(mode); err != nil {
		return err
	}
	if err := s.file.Sync(); err != nil {
		return err
	}
	s.Info, err = s.file.Stat()
	if err != nil {
		return err
	}
	if s.Info.Size() != int64(len(s.data)) || s.Info.Mode().Perm() != mode {
		return errChanged
	}
	s.stat, err = descriptor(fd)
	return err
}

func (s *Stage) bound(parent int) bool {
	var st unix.Stat_t
	return unix.Fstatat(parent, s.dir, &st, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		privateDir(&st) && s.binding == id(&st)
}

// Discard never follows or removes a substituted path, even on failure.
func (s *Stage) Discard() {
	if s.fd < 0 {
		return
	}
	defer unix.Close(s.fd)
	if s.file != nil {
		defer s.file.Close()
	}
	parent, err := s.root.parent(s.name)
	if err == nil {
		defer unix.Close(parent)
		if s.bound(parent) {
			if !s.published && s.file != nil {
				entry, err := regular(s.fd, stagedName)
				opened, openErr := descriptor(int(s.file.Fd()))
				if err == nil && openErr == nil && entry == opened {
					unix.Unlinkat(s.fd, stagedName, 0)
				}
			}
			unix.Unlinkat(parent, s.dir, unix.AT_REMOVEDIR)
		}
	}
	s.fd = -1
}

// Publish replaces only the supplied snapshot, or publishes exclusively for
// nil. A non-nil result.Info means the rename committed even if a subsequent
// sync or check failed. Callers must then retain any recovery journal.
func (s *Stage) Publish(old *File) (File, error) {
	return s.PublishChecked(old, nil)
}

// PublishChecked rechecks the caller's preconditions after the potentially
// slow byte comparisons, before the final path checks and rename.
func (s *Stage) PublishChecked(old *File, check func() error) (File, error) {
	if s.fd < 0 || s.published {
		return File{}, fs.ErrClosed
	}
	if old != nil && (old.root != s.root || old.name != s.name) {
		return File{}, fs.ErrInvalid
	}
	if err := compare(s.file, s.data); err != nil {
		return File{}, err
	}
	if old != nil {
		if err := old.Check(); err != nil {
			return File{}, err
		}
	}
	if check != nil {
		if err := check(); err != nil {
			return File{}, err
		}
	}
	parent, err := s.root.parent(s.name)
	if err != nil {
		return File{}, err
	}
	defer unix.Close(parent)
	if st, err := regular(s.fd, stagedName); err != nil || st != s.stat || !s.bound(parent) {
		return File{}, errChanged
	}
	base := path.Base(s.name)
	if old == nil {
		err = publishExclusive(s.fd, stagedName, parent, base)
	} else {
		// As with legacy writers, the last check and rename are serialized
		// against cooperating writers; not against a racing external editor.
		if err := old.matches(parent); err != nil {
			return File{}, err
		}
		err = unix.Renameat(s.fd, stagedName, parent, base)
	}
	// POSIX excludes EIO from rename's unchanged-destination guarantee.
	if err == unix.EIO {
		return File{}, errors.Join(ErrRenameUncertain, err)
	}
	if err != nil {
		return File{}, err
	}
	s.published = true
	file := File{s.data, s.Info, s.root, s.name, s.stat}
	syncErr := unix.Fsync(parent)
	// Rename may change ctime but must preserve the staged inode and data.
	st, err := descriptor(int(s.file.Fd()))
	file.stat.ctime = st.ctime
	if err != nil || file.stat != st {
		return file, errors.Join(errChanged, syncErr)
	}
	return file, errors.Join(syncErr, file.CheckIdentity())
}
