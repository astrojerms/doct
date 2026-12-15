//go:build darwin || linux

package boundfs

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

// File is a checked snapshot. Data belongs to the snapshot; do not mutate it.
type File struct {
	Data []byte
	Info os.FileInfo
	root *Root
	name string
	stat stamp
}

// Ignore access time: the checks themselves may update it.
type stamp struct {
	identity
	mode         uint32
	size         int64
	mtime, ctime unix.Timespec
}

func metadata(st *unix.Stat_t) (stamp, error) {
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Size < 0 {
		return stamp{}, errUnsafe
	}
	return stamp{id(st), uint32(st.Mode), st.Size, st.Mtim, st.Ctim}, nil
}

func regular(fd int, base string) (stamp, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(fd, base, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return stamp{}, err
	}
	return metadata(&st)
}

func descriptor(fd int) (stamp, error) {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return stamp{}, err
	}
	return metadata(&st)
}

func (r *Root) entry(fd int, base string) (stamp, error) {
	st, err := regular(fd, base)
	if err != nil {
		return stamp{}, err
	}
	for _, c := range r.private {
		if c.file.identity == st.identity {
			return stamp{}, errUnsafe
		}
	}
	return st, nil
}

// Always check the entry before open (devices), use nonblocking no-follow
// open (a FIFO or link swapped in meanwhile), then check both sides again.
func openRegular(parent int, name string, want stamp) (*os.File, error) {
	base := path.Base(name)
	fd, err := unix.Openat(parent, base, openFlags|unix.O_RDONLY, 0)
	if err != nil {
		if err == unix.ENOENT {
			return nil, errChanged
		}
		return nil, err
	}
	st, err := descriptor(fd)
	opened := err == nil && st == want && exactName(fd, base)
	// A rename may already have unlinked the opened descriptor. Check
	// the directory entry even then, without reading either file.
	entry, err := regular(parent, base)
	if opened && err == nil && entry == want {
		return os.NewFile(uintptr(fd), base), nil
	}
	unix.Close(fd)
	if err == nil && entry.identity != want.identity {
		return nil, replacement(name)
	}
	return nil, errChanged
}

// OpenPrivate is solely for the server's own credential loaders. Only a
// registered path still referring to the same private file may be opened.
func (r *Root) OpenPrivate(name string) (*os.File, error) {
	if r.fd < 0 {
		return nil, fs.ErrClosed
	}
	abs, err := absolute(name)
	if err != nil {
		return nil, err
	}
	dir, base := path.Split(abs)
	for _, c := range r.private {
		if dir == c.dir && base == c.base {
			fd, err := r.absoluteDir(dir)
			if err != nil {
				return nil, errChanged
			}
			defer unix.Close(fd)
			if st, err := regular(fd, base); err != nil || st != c.file {
				return nil, errChanged
			}
			return openRegular(fd, base, c.file)
		}
	}
	return nil, errUnsafe
}

// Absent succeeds only for a genuinely missing entry or an as-yet unbound
// missing parent, never a dangling link, lost binding or unreadable file.
func (r *Root) Absent(name string) error {
	fd, err := r.parent(name)
	if err == nil {
		defer unix.Close(fd)
		_, err = r.entry(fd, path.Base(name))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		return fs.ErrExist
	}
	return err
}

func (r *Root) open(name string, limit int64) (*os.File, stamp, error) {
	fd, err := r.parent(name)
	if err != nil {
		return nil, stamp{}, err
	}
	defer unix.Close(fd)
	base := path.Base(name)
	st, err := r.entry(fd, base)
	if err != nil {
		return nil, stamp{}, err
	}
	if st.size > limit {
		return nil, stamp{}, errors.New("workspace file too large")
	}
	file, err := openRegular(fd, name, st)
	return file, st, err
}

// CheckFile checks readability, binding and size without loading any bytes.
func (r *Root) CheckFile(name string, limit int64) error {
	f, _, err := r.open(name, limit)
	if err != nil {
		return err
	}
	return f.Close()
}

func (r *Root) Read(name string, limit int64) (File, error) {
	f, st, err := r.open(name, limit)
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return File{}, err
	}
	// Don't stream until EOF: even a concurrently growing file must not
	// cause an allocation or read beyond the checked length.
	file := File{make([]byte, st.size), info, r, name, st}
	if _, err := io.ReadFull(f, file.Data); err != nil {
		return File{}, err
	}
	if err := file.CheckIdentity(); err != nil {
		return File{}, err
	}
	return file, nil
}

// CheckIdentity compares the current path entry, including change time, with
// the snapshot. For writes, use Check to catch same-size edits even where
// timestamps are coarse.
func (f File) CheckIdentity() error {
	fd, err := f.root.parent(f.name)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	return f.matches(fd)
}

func (f File) matches(fd int) error {
	st, err := f.root.entry(fd, path.Base(f.name))
	if err == nil && st.identity != f.stat.identity {
		return replacement(f.name)
	}
	if err != nil || st != f.stat {
		return errChanged
	}
	return nil
}

func compare(file *os.File, want []byte) error {
	var buf [32 * 1024]byte
	for off := 0; off < len(want); {
		end := min(off+len(buf), len(want))
		part := buf[:end-off]
		if _, err := file.ReadAt(part, int64(off)); err != nil {
			return err
		}
		if !bytes.Equal(part, want[off:end]) {
			return errChanged
		}
		off = end
	}
	return nil
}

func (f File) Check() error { return f.verify(false) }

// Sync verifies and flushes a file and its directory. A resumed migration
// must do this even if an earlier invocation already published the copy.
func (f File) Sync() error { return f.verify(true) }

func (f File) verify(sync bool) error {
	file, st, err := f.root.open(f.name, f.stat.size)
	if err != nil {
		return err
	}
	defer file.Close()
	if st != f.stat {
		return errChanged
	}
	if err := compare(file, f.Data); err != nil {
		return err
	}
	if !sync {
		return f.CheckIdentity()
	}
	if err := file.Sync(); err != nil {
		return err
	}
	fd, err := f.root.parent(f.name)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := f.matches(fd); err != nil {
		return err
	}
	return unix.Fsync(fd)
}

// Remove is deliberately not an unlink-by-name API.
func (f File) Remove() error {
	if err := f.Check(); err != nil {
		return err
	}
	fd, err := f.root.parent(f.name)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := f.matches(fd); err != nil {
		return err
	}
	if err := unix.Unlinkat(fd, path.Base(f.name), 0); err != nil {
		return err
	}
	return unix.Fsync(fd)
}
