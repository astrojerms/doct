//go:build darwin || linux

package boundfs

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"math"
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
	mode, uid, gid uint32
	size           int64
	mtime, ctime   unix.Timespec
}

func metadata(st *unix.Stat_t) (stamp, error) {
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Size < 0 {
		return stamp{}, errUnsafe
	}
	return stamp{id(st), uint32(st.Mode), st.Uid, st.Gid, st.Size, st.Mtim, st.Ctim}, nil
}

func (want stamp) match(name string, got stamp) error {
	if got == want {
		return nil
	}
	if got.identity != want.identity {
		return replacement(name)
	}
	if got.mode != want.mode || got.uid != want.uid || got.gid != want.gid {
		return errChanged
	}
	return modification{
		name:           name,
		contentChanged: got.size != want.size || got.mtime != want.mtime,
		grew:           got.size > want.size,
	}
}

func regular(fd int, base string) (stamp, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(fd, base, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return stamp{}, err
	}
	return namedMetadata(fd, base, &st)
}

func namedMetadata(fd int, base string, st *unix.Stat_t) (stamp, error) {
	if st.Nlink != 0 || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return metadata(st)
	}
	// A rename can unlink the inode between fstatat's lookup and getattr.
	// Check the name once more so callers comparing stamps can recognize
	// the replacement. Never substitute a new inode for an open descriptor.
	var next unix.Stat_t
	if err := unix.Fstatat(fd, base, &next, unix.AT_SYMLINK_NOFOLLOW); err != nil ||
		id(&next) == id(st) || next.Mode != st.Mode || next.Uid != st.Uid || next.Gid != st.Gid {
		return stamp{}, errUnsafe
	}
	return metadata(&next)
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
			return nil, disappearance(name)
		}
		return nil, err
	}
	if err := checkOpened(parent, fd, name, base, want); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), base), nil
}

func checkOpened(parent, fd int, name, base string, want stamp) error {
	var raw unix.Stat_t
	if err := unix.Fstat(fd, &raw); err != nil {
		return err
	}
	st, err := metadata(&raw)
	// Publication or cleanup can unlink the original descriptor before
	// fstat. Never read it, but distinguish that from an unsafe substitute.
	same := id(&raw) == want.identity
	sameMode := uint32(raw.Mode) == want.mode
	if err != nil && (raw.Nlink != 0 || !sameMode) {
		return err
	}
	if same && !sameMode {
		return errChanged
	}
	named := err == nil && exactName(fd, base)
	entry, err := regular(parent, base)
	// A regular file may have been populated or replaced and then
	// unlinked between the initial stat and this check.
	if err == unix.ENOENT && sameMode {
		return disappearance(name)
	}
	if err != nil {
		return errChanged
	}
	if entry.identity != want.identity {
		return replacement(name)
	}
	if !named || !same {
		return errChanged
	}
	if err := want.match(name, entry); err != nil {
		return err
	}
	return want.match(name, st)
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

func (r *Root) stat(name string) (stamp, error) {
	fd, err := r.parent(name)
	if err != nil {
		return stamp{}, err
	}
	defer unix.Close(fd)
	return r.entry(fd, path.Base(name))
}

// RegularOrAbsent probes only metadata before a possible retry. A present
// file still needs a fresh authorized open to check spelling and readability.
func (r *Root) RegularOrAbsent(name string, limit int64) bool {
	st, err := r.stat(name)
	return errors.Is(err, fs.ErrNotExist) || err == nil && st.size <= limit
}

// Absent succeeds only for a genuinely missing entry or an as-yet unbound
// missing parent, never a dangling link, lost binding or unreadable file.
func (r *Root) Absent(name string) error {
	_, err := r.stat(name)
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

// ReadUnchanged reopens a previously checked file for a bounded range
// check. A miss requires a fresh authorized read, never reuse of old data.
func (r *Root) ReadUnchanged(name string, limit int64, previous File, dst []byte, offset int64) (bool, error) {
	if r != previous.root || name != previous.name {
		return false, nil
	}
	f, st, err := r.open(name, limit)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if st != previous.stat {
		return false, nil
	}
	_, err = f.ReadAt(dst, offset)
	if changed := previous.CheckIdentity(); changed != nil {
		return false, changed
	}
	return err == nil, err
}

func (r *Root) Read(name string, limit int64) (File, error) {
	f, st, err := r.open(name, limit)
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	return r.readOpened(name, f, st)
}

// ReadOrStat returns checked metadata even when the file exceeds limit.
// In that case it skips the contents and returns a zero File, never a
// partial snapshot that could be mistaken for authority to replace it.
func (r *Root) ReadOrStat(name string, limit int64) (File, os.FileInfo, error) {
	f, st, err := r.open(name, math.MaxInt64)
	if err != nil {
		return File{}, nil, err
	}
	if st.size <= limit {
		defer f.Close()
		file, err := r.readOpened(name, f, st)
		return file, file.Info, err
	}

	info, err := f.Stat()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return File{}, nil, err
	}
	snapshot := File{root: r, name: name, stat: st}
	if err := snapshot.CheckIdentity(); err != nil {
		return File{}, nil, err
	}
	return File{}, info, nil
}

func (r *Root) readOpened(name string, f *os.File, st stamp) (File, error) {
	info, err := f.Stat()
	if err != nil {
		return File{}, err
	}
	// Don't stream until EOF: even a concurrently growing file must not
	// cause an allocation or read beyond the checked length.
	file := File{make([]byte, st.size), info, r, name, st}
	// Truncation can interrupt the read before the normal identity check.
	// Only the checked path can distinguish a save from a lost binding.
	_, err = io.ReadFull(f, file.Data)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return File{}, err
	}
	if changed := file.CheckIdentity(); changed != nil {
		return File{}, changed
	}
	if err != nil {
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
	if err == unix.ENOENT {
		return disappearance(f.name)
	}
	if err != nil {
		return errChanged
	}
	return f.stat.match(f.name, st)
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
