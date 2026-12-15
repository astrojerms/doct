//go:build darwin || linux

package boundfs

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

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
