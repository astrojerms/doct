//go:build darwin || linux

package boundfs

import (
	"errors"
	"fmt"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// CheckReviewLock reports whether the locked directory is a managed session.
// Run after flock, before staging anything. Cleanup commits under that same
// directory lock but its intent survives a process exit.
// Use the locked directory's actual spelling, not the supplied path (which
// may be relative or aliased). Probe only metadata relative to the descriptor;
// never open the reported path or follow a substituted marker.
func CheckReviewLock(fd int) (managed bool, err error) {
	name, err := descriptorPath(fd)
	var st unix.Stat_t
	if err != nil {
		// Ordinary single-file writes don't otherwise require /proc. A
		// managed pair always retains its lifetime lock until both files
		// and the registration have been removed.
		if unix.Fstatat(fd, "active.lock", &st, unix.AT_SYMLINK_NOFOLLOW) == unix.ENOENT {
			return false, nil
		}
		return false, err
	}
	if !ManagedSessionDir(name) {
		return false, nil
	}
	marker := "../" + CleanupName(path.Base(name))
	if unix.Fstatat(fd, marker, &st, unix.AT_SYMLINK_NOFOLLOW) != unix.ENOENT {
		return false, errors.New("cannot rule out interrupted cleanup; retry doct cleanup before writing")
	}
	return true, nil
}

// OpenDir returns an independent descriptor for the checked directory and an
// identity for comparing it across invocations. Close the descriptor after use.
func (r *Root) OpenDir(name string) (*os.File, string, error) {
	fd, err := r.directory(name, false)
	if err != nil {
		return nil, "", err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		unix.Close(fd)
		return nil, "", err
	}
	key := fmt.Sprintf("%d:%d:%d", st.Dev, st.Ino, birthTime(fd, &st))
	return os.NewFile(uintptr(fd), name), key, nil
}

// DiscardUnpublished uses the independently pinned session directory for
// teardown, not the serving root's live credentials. Keep the original
// snapshots and check the whole pair before removing either file.
func (r *Root) DiscardUnpublished(files []File) error {
	for _, f := range files {
		if f.root.name != r.name || path.Base(f.name) != f.name {
			return errChanged
		}
		// Check the original private-file exclusions and stamp before open.
		if err := f.matches(r.fd); err != nil {
			return err
		}
		f.root = r
		if err := f.Check(); err != nil {
			return err
		}
	}
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		f.root = r
		if err := f.Remove(); err != nil {
			return err
		}
	}
	return nil
}

// TryLock holds a nonblocking exclusive flock on this exact file until the
// returned descriptor closes. The caller must still recheck the binding at use.
func (f File) TryLock() (*os.File, error) {
	file, st, err := f.root.open(f.name, f.stat.size)
	if err != nil {
		return nil, err
	}
	if st != f.stat {
		file.Close()
		return nil, errChanged
	}
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err != unix.EINTR {
			break
		}
	}
	if err == nil {
		err = f.CheckIdentity()
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
