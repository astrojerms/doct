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

// UpdateDir publishes a flat private directory under the caller's root lock.
// Without old, publish exclusively. Otherwise exchange exactly the supplied
// snapshots for the new directory, or retire them if data is empty.
func (r *Root) UpdateDir(name string, data map[string][]byte, old ...File) error {
	if !valid(name) || name == "." || path.Base(name) != name {
		return fs.ErrInvalid
	}
	files := make([]File, 0, len(data))
	for base, content := range data {
		if !valid(base) || base == "." || path.Base(base) != base {
			return fs.ErrInvalid
		}
		files = append(files, File{name: base, Data: content})
	}
	parent, _, err := r.OpenDir(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := CheckWritableDir(parent); err != nil {
		return err
	}
	if len(old) == 0 {
		s, err := r.StageDir(name, files...)
		if err != nil {
			return err
		}
		defer s.Discard()
		return s.Publish(func() error { return r.Absent(name) })
	}

	// Writers inside the package lock it, not its parent. Never wait here:
	// the caller already holds the parent, possibly out of inode order.
	// Keep the original locked through revalidation, rename and cleanup.
	dir, _, err := r.OpenDir(name)
	if err != nil {
		return err
	}
	defer dir.Close()
	fd := int(dir.Fd())
	for {
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err != unix.EINTR {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", name, err)
	}
	if _, err := CheckReviewLock(fd); err != nil {
		return err
	}
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if info.Mode() != os.ModeDir|0700 || CheckOwner(info) != nil {
		return errUnsafe
	}
	if err := CheckWritableDir(dir); err != nil {
		return err
	}
	var stage *DirStage
	if len(files) != 0 {
		stage, err = r.stageDir(name, files)
		if err != nil {
			return err
		}
		defer stage.Discard()
		if err := unix.Fsync(stage.fd); err != nil {
			return err
		}
		if err := stage.Check(); err != nil {
			return err
		}
	}
	names := make([]string, len(old))
	for i, f := range old {
		if f.root != r || path.Dir(f.name) != name {
			return fs.ErrInvalid
		}
		if err := CheckOwner(f.Info); err != nil {
			return err
		}
		if err := f.CheckWritable(); err != nil {
			return err
		}
		if err := f.Check(); err != nil {
			return err
		}
		names[i] = path.Base(f.name)
	}
	if err := r.CheckEntries(name, names...); err != nil {
		return err
	}
	var retired string
	if stage == nil {
		retired = ".doct-" + rand.Text()
		err = publishExclusive(r.fd, name, r.fd, retired)
	} else {
		retired = stage.dir
		if !stage.bound(r.fd) {
			return errChanged
		}
		err = swapDirs(r.fd, name, retired)
	}
	if err == unix.EIO {
		return fmt.Errorf("inspect %s and %s: %w", name, retired, errors.Join(ErrRenameUncertain, err))
	}
	if err != nil {
		return err
	}
	if err := r.finishUpdate(name, retired, info, stage, names, old); err != nil {
		return fmt.Errorf("directory renamed; inspect %s and %s: %w", name, retired, err)
	}
	return nil
}

func (r *Root) finishUpdate(name, retired string, info os.FileInfo, stage *DirStage, names []string, old []File) error {
	if err := unix.Fsync(r.fd); err != nil {
		return err
	}
	// Both former path bindings are now stale. Check the new names with
	// fresh pins, keeping the original root and its ancestors pinned too.
	post, err := Open(r.name)
	if err != nil {
		return err
	}
	defer post.Close()
	post.private = r.private
	if err := r.Dir(".", false); err != nil {
		return err
	}
	if stage != nil {
		stage.published(post)
		if err := stage.Check(); err != nil {
			return err
		}
	} else if err := post.Absent(name); err != nil {
		return err
	}
	dir, _, err := post.OpenDir(retired)
	if err != nil {
		return err
	}
	defer dir.Close()
	moved, err := dir.Stat()
	if err != nil || !os.SameFile(info, moved) || moved.Mode() != info.Mode() || CheckOwner(moved) != nil {
		return errChanged
	}
	if err := post.CheckEntries(retired, names...); err != nil {
		return err
	}
	for i, f := range old {
		f.root, f.name = post, retired+"/"+names[i]
		if err := f.Check(); err != nil {
			return err
		}
	}
	for i, f := range old {
		f.root, f.name = post, retired+"/"+names[i]
		if err := f.Remove(); err != nil {
			return err
		}
	}
	return post.RemoveEmptyDir(retired)
}
