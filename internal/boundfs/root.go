//go:build darwin || linux

// Package boundfs provides the filesystem boundary for explicit workspaces.
// It does not discover documents or decide who is allowed to open one.
package boundfs

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
	"golang.org/x/text/unicode/norm"
)

const (
	openFlags = unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_NOCTTY
	dirFlags  = openFlags | unix.O_RDONLY | unix.O_DIRECTORY
)

type identity struct{ dev, ino uint64 }

func id(st *unix.Stat_t) identity { return identity{uint64(st.Dev), uint64(st.Ino)} }

// Root pins the chosen directory, not the current working directory. Names
// below it are pinned lazily, only after a caller selects an allowed review.
// Close after all users (including staged files and locks) have finished.
type Root struct {
	name    string
	fd      int
	private []credential

	mu   sync.Mutex
	pins map[string]pin
}

type pin struct {
	identity
	birth int64
	fd    int
}

type credential struct {
	dir, base string
	parent    identity
	file      stamp
}

// Open registers every private path before opening even the project file.
// Only metadata is needed: never read a key, certificate or access policy.
func Open(name string, private ...string) (*Root, error) {
	abs, err := absolute(name)
	if err != nil {
		return nil, err
	}
	r := &Root{name: abs, fd: -1, pins: make(map[string]pin)}
	r.fd, err = r.absoluteDir(abs)
	if err == nil {
		for _, file := range private {
			var c credential
			c, err = r.credential(file)
			if err != nil {
				break
			}
			r.private = append(r.private, c)
		}
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// ProtectFrom applies an already registered set of private files to this
// root before any content access. Call only during setup, before sharing the
// root. The other root can be closed immediately after the call.
func (r *Root) ProtectFrom(other *Root) {
	r.private = other.private
}

func (r *Root) Close() error {
	var err error
	if r.fd >= 0 {
		err = unix.Close(r.fd)
		r.fd = -1
	}
	for _, p := range r.pins {
		if p.fd >= 0 {
			err = errors.Join(err, unix.Close(p.fd))
		}
	}
	r.pins = nil
	return err
}

// Do not use filepath.Abs or Join here. They can erase a symlink followed
// by /.. before we check it. Only the owner's input may contain dot paths.
func absolute(name string) (string, error) {
	if name == "" || strings.IndexByte(name, 0) >= 0 {
		return "", fs.ErrInvalid
	}
	if path.IsAbs(name) {
		return name, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return cwd + "/" + name, nil
}

func valid(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\\x00")
}

func (r *Root) credential(name string) (credential, error) {
	abs, err := absolute(name)
	if err != nil {
		return credential{}, err
	}
	dir, base := path.Split(abs)
	fd, err := r.absoluteDir(dir)
	if err != nil {
		return credential{}, err
	}
	defer unix.Close(fd)
	var parent unix.Stat_t
	if err := unix.Fstat(fd, &parent); err != nil {
		return credential{}, err
	}
	st, err := regular(fd, base)
	if err != nil {
		return credential{}, err
	}
	return credential{dir, base, id(&parent), st}, nil
}

func (r *Root) checkPrivate() error {
	if r.fd < 0 {
		return fs.ErrClosed
	}
	for _, c := range r.private {
		fd, err := r.absoluteDir(c.dir)
		if err != nil {
			return errChanged
		}
		st, err := regular(fd, c.base)
		unix.Close(fd)
		if err != nil || st != c.file {
			return errChanged
		}
	}
	return nil
}

// Dir binds a directory without enumerating it. Only an explicit migration
// creates missing storage directories. Never recreate a lost binding.
func (r *Root) Dir(name string, create bool) error {
	fd, err := r.directory(name, create)
	if err != nil {
		return err
	}
	return unix.Close(fd)
}

func (r *Root) directory(name string, create bool) (int, error) {
	if err := r.checkPrivate(); err != nil {
		return -1, err
	}
	return r.pinnedDirectory(name, create)
}

func (r *Root) pinnedDirectory(name string, create bool) (int, error) {
	if !valid(name) {
		return -1, fs.ErrInvalid
	}
	if r.fd < 0 {
		return -1, fs.ErrClosed
	}
	// Rewalk the original path as well as anchoring the operation to the
	// open root. An open descriptor alone would silently follow a move.
	current, err := r.absoluteDir(r.name)
	if err != nil {
		return -1, errChanged
	}
	unix.Close(current)
	fd, err := unix.Openat(r.fd, ".", dirFlags, 0)
	if err != nil {
		return -1, err
	}
	return r.walk(fd, name, create)
}

func (r *Root) absoluteDir(name string) (int, error) {
	fd, err := unix.Open("/", dirFlags, 0)
	if err != nil {
		return -1, err
	}
	return r.walk(fd, name, false)
}

// walk takes ownership of fd. Keys for owner paths start with '/', keys for
// project-relative paths never do. No path component is followed implicitly.
func (r *Root) walk(fd int, name string, create bool) (int, error) {
	end := -1
	for part := range strings.SplitSeq(name, "/") {
		end += len(part) + 1
		if part == "" || part == "." {
			continue
		}
		key := name[:end]
		next, st, err := openDir(fd, part)
		if err == unix.ENOENT {
			r.mu.Lock()
			_, pinned := r.pins[key]
			r.mu.Unlock()
			if pinned {
				err = errChanged
			} else if create {
				err = unix.Mkdirat(fd, part, 0700)
				if err == nil || err == unix.EEXIST {
					err = unix.Fsync(fd)
				}
				if err == nil {
					next, st, err = openDir(fd, part)
				}
			}
		}
		unix.Close(fd)
		if err != nil {
			return -1, err
		}
		if err := r.bind(key, next, &st); err != nil {
			unix.Close(next)
			return -1, err
		}
		fd = next
	}
	return fd, nil
}

// A birth time distinguishes inode reuse after deleting an empty directory.
// Where unavailable keep a reference instead. Avoid one permanent descriptor
// per ancestor of every listed document on filesystems with birth times.
func (r *Root) bind(key string, fd int, st *unix.Stat_t) error {
	birth := birthTime(fd, st)
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.pins[key]; ok {
		if p.identity != id(st) || p.birth != birth {
			return errChanged
		}
		return nil
	}
	p := pin{id(st), birth, -1}
	if birth == 0 {
		dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
		if err != nil {
			return err
		}
		p.fd = dup
	}
	r.pins[key] = p
	return nil
}

// Ask the kernel for the opened object's spelling, including on case-folding
// volumes. Never open a path returned here or enumerate a directory.
func exactName(fd int, base string) bool {
	name, err := descriptorPath(fd)
	return err == nil && path.Base(name) == base
}

func openDir(parent int, base string) (int, unix.Stat_t, error) {
	var st, entry unix.Stat_t
	fd, err := unix.Openat(parent, base, dirFlags, 0)
	if err != nil {
		return -1, st, err
	}
	if unix.Fstat(fd, &st) != nil || unix.Fstatat(parent, base, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		entry.Mode&unix.S_IFMT != unix.S_IFDIR || id(&entry) != id(&st) || base != ".." && !exactName(fd, base) {
		unix.Close(fd)
		return -1, st, errChanged
	}
	return fd, st, nil
}

// parent excludes private names even when a caller is testing absence or
// about to publish. Existing files are also rejected by inode in entry.
func (r *Root) parent(name string) (int, error) {
	if err := r.checkPrivate(); err != nil {
		return -1, err
	}
	return r.pinnedParent(name)
}

// Only teardown may use this directly. Keep path pins and private-name
// exclusion even if a credential has disappeared since staging.
func (r *Root) pinnedParent(name string) (int, error) {
	if !valid(name) || name == "." {
		return -1, fs.ErrInvalid
	}
	fd, err := r.pinnedDirectory(path.Dir(name), false)
	if err != nil {
		return -1, err
	}
	if len(r.private) != 0 {
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			unix.Close(fd)
			return -1, err
		}
		for _, c := range r.private {
			if c.parent == id(&st) && strings.EqualFold(norm.NFC.String(c.base), norm.NFC.String(path.Base(name))) {
				unix.Close(fd)
				return -1, errUnsafe
			}
		}
	}
	return fd, nil
}
