//go:build darwin || linux

package boundfs

import (
	"crypto/rand"
	"errors"
	"fmt"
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
	return r.stage(name, data, mode, nil)
}

func (r *Root) stage(name string, data []byte, mode os.FileMode, group *uint32) (*Stage, error) {
	parent, err := r.parent(name)
	if err != nil {
		return nil, err
	}
	defer unix.Close(parent)
	if _, err := r.entry(parent, path.Base(name)); err != nil && err != unix.ENOENT {
		return nil, err
	}
	dir := ".doct-" + rand.Text()
	fd, st, err := freshStageDir(parent, dir)
	if err != nil {
		return nil, err
	}
	s := &Stage{root: r, name: name, data: data, dir: dir, fd: fd, binding: id(&st)}
	if err := s.prepare(mode.Perm(), &st, group); err != nil {
		s.Discard()
		return nil, err
	}
	return s, nil
}

// A team directory can pass setgid to subdirectories despite mkdir's mode.
// Accept that bit only on a newly created, owner-private directory.
func freshStageDir(parent int, name string) (int, unix.Stat_t, error) {
	if err := unix.Mkdirat(parent, name, 0700); err != nil {
		return -1, unix.Stat_t{}, err
	}
	fd, st, err := openDir(parent, name)
	if err != nil {
		return -1, st, err
	}
	if !privateDir(&st) || st.Mode&^unix.S_ISGID != unix.S_IFDIR|0700 {
		unix.Close(fd)
		return -1, st, errUnsafe
	}
	return fd, st, nil
}

func clearStageSetgid(fd int, st *unix.Stat_t) error {
	if st.Mode&unix.S_ISGID == 0 {
		return nil
	}
	if err := unix.Fchmod(fd, 0700); err != nil {
		return err
	}
	if err := unix.Fstat(fd, st); err != nil {
		return err
	}
	if !privateDir(st) || st.Mode != unix.S_IFDIR|0700 {
		return errUnsafe
	}
	return nil
}

// Private directory trees must not propagate setgid to their children.
func createStageDir(parent int, name string) (int, unix.Stat_t, error) {
	fd, st, err := freshStageDir(parent, name)
	if err != nil {
		return -1, st, err
	}
	if err := clearStageSetgid(fd, &st); err != nil {
		unix.Close(fd)
		return -1, st, err
	}
	return fd, st, nil
}

func privateDir(st *unix.Stat_t) bool {
	return st.Mode&unix.S_IFMT == unix.S_IFDIR && st.Mode&0077 == 0 && int(st.Uid) == os.Geteuid()
}

func (s *Stage) prepare(mode os.FileMode, dir *unix.Stat_t, group *uint32) error {
	// Allow setgid inheritance before clearing the directory bit. The
	// inherited group need not be the group of the file being replaced.
	fd, err := unix.Openat(s.fd, stagedName, openFlags|unix.O_CREAT|unix.O_EXCL|unix.O_RDWR, 0600)
	if err != nil {
		return err
	}
	s.file = os.NewFile(uintptr(fd), stagedName)
	if err := clearStageSetgid(s.fd, dir); err != nil {
		return err
	}
	if group != nil {
		st, err := descriptor(fd)
		if err != nil {
			return err
		}
		// Change only our new, still empty 0600 file. In particular,
		// never copy the old owner's UID or repair a retained stage.
		if st.gid != *group {
			if err := unix.Fchown(fd, -1, int(*group)); err != nil {
				return fmt.Errorf("cannot preserve the original file group: %w", err)
			}
		}
	}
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
	if err == nil && group != nil && s.stat.gid != *group {
		return errChanged
	}
	return err
}

func (s *Stage) owned(parent int, st *unix.Stat_t) bool {
	return unix.Fstatat(parent, s.dir, st, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		s.binding == id(st) && int(st.Uid) == os.Geteuid()
}

func (s *Stage) bound(parent int) bool {
	var st unix.Stat_t
	return s.owned(parent, &st) && st.Mode == unix.S_IFDIR|0700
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
	parent, err := s.root.pinnedParent(s.name)
	if err == nil {
		defer unix.Close(parent)
		// A mode change can itself be why handoff failed. Still discard
		// our own plaintext through the original directory descriptor.
		var st unix.Stat_t
		if s.owned(parent, &st) {
			if !s.published && s.file != nil {
				entry, err := s.root.entry(s.fd, stagedName)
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
