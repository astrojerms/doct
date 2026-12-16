//go:build darwin || linux

package boundfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"syscall"

	"golang.org/x/sys/unix"
)

// CheckOwner checks ownership of a snapshot from a checked open.
func CheckOwner(info os.FileInfo) error {
	if int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return fs.ErrPermission
	}
	return nil
}

// AccessGroup identifies the group selected by the permission bits. A
// private file grants nothing to group or others, so its GID is immaterial.
// Even 0604 needs the original group: its members must not gain other-read.
func (f File) AccessGroup() uint32 {
	if f.Info.Mode().Perm()&0077 == 0 {
		return 0
	}
	return f.Info.Sys().(*syscall.Stat_t).Gid
}

// StageReplacement prepares an exchange stage with this destination's
// permissions. Other staging (including private backups) inherits as usual.
func (f File) StageReplacement(data []byte) (*Stage, error) {
	mode := f.Info.Mode().Perm()
	if mode&0077 == 0 {
		return f.root.Stage(f.name, data, mode)
	}
	gid := f.AccessGroup()
	return f.root.stage(f.name, data, mode, &gid)
}

// CheckWritableDir probes the directory itself, without a trial write. As for
// CheckWritable, respect removed permissions even for privileged processes.
func CheckWritableDir(dir *os.File) error {
	var st unix.Stat_t
	fd := int(dir.Fd())
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&0444 == 0 || st.Mode&0222 == 0 || st.Mode&0111 == 0 ||
		int(st.Uid) == os.Geteuid() && st.Mode&0700 != 0700 {
		return fs.ErrPermission
	}
	return unix.Faccessat(fd, ".", unix.R_OK|unix.W_OK|unix.X_OK, unix.AT_EACCESS)
}

// LockPair uses the same numeric device/inode order and locks as Lock, but
// the two directories have independently checked paths. Refuse aliases.
func LockPair(a, b *Root) (func(), error) {
	return lockDirs(context.Background(), false, []string{".", "."}, func(i int) *Root {
		if i == 0 {
			return a
		}
		return b
	}, true)
}

// ObjectID binds a persistent stage across rename. Unlike Fingerprint it
// excludes the name and change time; callers check mode and bytes separately.
func (f File) ObjectID() string {
	return fmt.Sprintf("%d:%d:%d", f.stat.dev, f.stat.ino, f.stat.mtime.Nano())
}

// BirthTime returns the checked file's creation time in nanoseconds, or zero
// when unavailable. Unlike mtime it survives an in-place edit, and helps
// distinguish a new file allocated the same inode after an unlink.
func (f File) BirthTime() (int64, error) {
	file, st, err := f.root.open(f.name, f.stat.size)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if st != f.stat {
		return 0, errChanged
	}
	fd := int(file.Fd())
	var raw unix.Stat_t
	if err := unix.Fstat(fd, &raw); err != nil {
		return 0, err
	}
	return birthTime(fd, &raw), nil
}

// Keep makes a private stage durable for an exchange that can outlive the
// process. Validate the retained name and snapshot before handing cleanup
// to the caller. Defer Discard as usual for all failures before handoff.
// The returned File shares the staged data; keep it unchanged.
func (s *Stage) Keep(check func(name string) error) (File, error) {
	if s.fd < 0 || s.published {
		return File{}, fs.ErrClosed
	}
	parent, err := s.root.parent(s.name)
	if err != nil {
		return File{}, err
	}
	defer unix.Close(parent)
	if err := unix.Fsync(s.fd); err != nil {
		return File{}, err
	}
	if err := unix.Fsync(parent); err != nil {
		return File{}, err
	}
	name := path.Join(path.Dir(s.name), s.dir, stagedName)
	if check != nil {
		if err := check(name); err != nil {
			return File{}, err
		}
	}
	f := File{s.data, s.Info, s.root, name, s.stat}
	if err := f.Check(); err != nil {
		return File{}, err
	}
	if !s.bound(parent) {
		return File{}, errChanged
	}
	s.file.Close()
	unix.Close(s.fd)
	s.fd = -1
	return f, nil
}

// RemoveEmptyDir removes only a pinned, private, empty staging directory.
func (r *Root) RemoveEmptyDir(name string) error {
	r.mu.Lock()
	_, pinned := r.pins[name]
	r.mu.Unlock()
	if !pinned {
		return errChanged
	}
	parent, err := r.parent(name)
	if err != nil {
		return err
	}
	defer unix.Close(parent)
	fd, err := r.directory(name, false)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var opened, entry unix.Stat_t
	base := path.Base(name)
	if unix.Fstat(fd, &opened) != nil || unix.Fstatat(parent, base, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		id(&opened) != id(&entry) || !privateDir(&entry) || entry.Mode&07777 != 0700 {
		return errChanged
	}
	if err := unix.Unlinkat(parent, base, unix.AT_REMOVEDIR); err != nil {
		return err
	}
	return unix.Fsync(parent)
}

// ReplaceChecked publishes a retained local stage over exactly old. Both
// names must be bound under the same root. As for PublishChecked, a non-nil
// result.Info means rename committed even if later verification failed.
func (f File) ReplaceChecked(old File, check func() error) (File, error) {
	if f.root != old.root || f.name == old.name {
		return File{}, fs.ErrInvalid
	}
	stage, st, err := f.root.open(f.name, f.stat.size)
	if err != nil {
		return File{}, err
	}
	defer stage.Close()
	if st != f.stat {
		return File{}, errChanged
	}
	if err := compare(stage, f.Data); err != nil {
		return File{}, err
	}
	if err := old.Check(); err != nil {
		return File{}, err
	}
	if check != nil {
		if err := check(); err != nil {
			return File{}, err
		}
	}
	from, err := f.root.parent(f.name)
	if err != nil {
		return File{}, err
	}
	defer unix.Close(from)
	var dir unix.Stat_t
	if unix.Fstat(from, &dir) != nil || !privateDir(&dir) || dir.Mode&07777 != 0700 {
		return File{}, errChanged
	}
	to, err := old.root.parent(old.name)
	if err != nil {
		return File{}, err
	}
	defer unix.Close(to)
	if err := f.matches(from); err != nil {
		return File{}, err
	}
	if err := old.matches(to); err != nil {
		return File{}, err
	}
	err = unix.Renameat(from, path.Base(f.name), to, path.Base(old.name))
	if err == unix.EIO {
		return File{}, errors.Join(ErrRenameUncertain, err)
	}
	if err != nil {
		return File{}, err
	}
	f.name = old.name
	syncErr := errors.Join(unix.Fsync(to), unix.Fsync(from))
	st, err = descriptor(int(stage.Fd()))
	f.stat.ctime = st.ctime
	if err != nil || f.stat != st {
		return f, errors.Join(errChanged, syncErr)
	}
	return f, errors.Join(syncErr, f.CheckIdentity())
}
