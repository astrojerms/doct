//go:build linux || darwin

package revision

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
	"golang.org/x/sys/unix"
)

// The source directory lock serializes all operations on one binding. Use a
// checked root and its own pinned descriptor for the private storage writes.
type ledgerDir struct {
	root      *boundfs.Root
	rel, home string
	file      *os.File
}

func (d *ledgerDir) close() {
	if d.file != nil {
		d.file.Close()
	}
	d.root.Close()
}

func (d *ledgerDir) fd() int { return int(d.file.Fd()) }

func accessLedger(path string, create bool) (*ledgerDir, error) {
	root, err := boundfs.Open("/")
	if err != nil {
		return nil, err
	}
	d := &ledgerDir{root: root, rel: path[1:]}
	if create {
		// A crash here can strand metadata, never a payload or a broken
		// binding. Only publishInitial makes this directory discoverable.
		d.rel = filepath.Join(filepath.Dir(d.rel), ".doct-"+rand.Text())
	}
	if err := d.checkDir(create); err != nil {
		d.close()
		return nil, err
	}
	return d, nil
}

// Open existing directories unchanged. Only a writer may create missing
// config parents, and only a successful mkdir permits setting their mode.
func openStorageDir(root *boundfs.Root, name string, create bool) (*os.File, string, error) {
	file, home, err := root.OpenDir(name)
	if !create || !errors.Is(err, os.ErrNotExist) {
		return file, home, err
	}
	parent, _, err := openStorageDir(root, filepath.Dir(name), true)
	if err != nil {
		return nil, "", err
	}
	defer parent.Close()
	file, home, err = newStorageDir(root, parent, name)
	if err == unix.EEXIST {
		// A concurrent writer may have created a shared parent.
		return root.OpenDir(name)
	}
	return file, home, err
}

func newStorageDir(root *boundfs.Root, parent *os.File, name string) (*os.File, string, error) {
	fd, base := int(parent.Fd()), filepath.Base(name)
	if err := unix.Mkdirat(fd, base, 0700); err != nil {
		return nil, "", err
	}
	var created unix.Stat_t
	if err := unix.Fstatat(fd, base, &created, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, "", err
	}
	if created.Mode&unix.S_IFMT != unix.S_IFDIR || int(created.Uid) != os.Geteuid() {
		return nil, "", errLedger
	}
	file, home, err := root.OpenDir(name)
	if err == nil {
		var opened unix.Stat_t
		err = unix.Fstat(int(file.Fd()), &opened)
		if err == nil && (opened.Dev != created.Dev || opened.Ino != created.Ino || opened.Mode != created.Mode ||
			opened.Uid != created.Uid || opened.Mode&^0700 != unix.S_IFDIR) {
			err = errLedger
		}
		if err == nil && opened.Mode != unix.S_IFDIR|0700 {
			// Repair only umask-stripped owner bits via the pinned descriptor.
			if err = file.Chmod(0700); err == nil {
				err = unix.Fstat(int(file.Fd()), &opened)
			}
			if err == nil && opened.Mode != unix.S_IFDIR|0700 {
				err = errLedger
			}
			if err == nil {
				err = file.Sync()
			}
		}
		if err == nil {
			err = parent.Sync()
		}
		if err == nil {
			return file, home, nil
		}
		file.Close()
	}
	var current unix.Stat_t
	if unix.Fstatat(fd, base, &current, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		current.Dev == created.Dev && current.Ino == created.Ino && current.Uid == created.Uid {
		err = errors.Join(err, unix.Unlinkat(fd, base, unix.AT_REMOVEDIR))
	}
	return nil, "", err
}

// Match the presentation registry trust boundary for shared config parents.
// Neither a missing directory on a read nor a link permits initialization.
func (d *ledgerDir) checkDir(create bool) error {
	revisions := filepath.Dir(d.rel)
	doct := filepath.Dir(revisions)
	for _, name := range []string{filepath.Dir(doct), doct, revisions, d.rel} {
		file, home, err := openStorageDir(d.root, name, create)
		if err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() || info.Mode().Perm()&0522 != 0500 ||
			(name == revisions || name == d.rel) && info.Mode() != os.ModeDir|0700 {
			file.Close()
			return errors.New("revision history requires trusted user-owned config parents and private directories (chmod 700)")
		}
		if name == d.rel {
			if d.file == nil {
				d.home, d.file = home, file
				return nil
			}
			// After the exclusive rename this is a new path for the
			// already pinned directory, not authority to bind another one.
			file.Close()
			if home != d.home {
				return errLedger
			}
			return nil
		}
		if create && name == revisions {
			d.file, d.home, err = newStorageDir(d.root, file, d.rel)
			file.Close()
			return err
		}
		file.Close()
	}
	return nil
}

func stamp(st *unix.Stat_t) string {
	return fmt.Sprintf("%d:%d:%d:%d", st.Dev, st.Ino, st.Mtim.Nano(), st.Ctim.Nano())
}

func (d *ledgerDir) stat(name string) (unix.Stat_t, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(d.fd(), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return st, err
	}
	if st.Mode != unix.S_IFREG|0600 || st.Nlink != 1 || int(st.Uid) != os.Geteuid() || st.Size < 0 {
		return st, errLedger
	}
	return st, nil
}

func (d *ledgerDir) read(name string, limit int64) (boundfs.File, error) {
	st, err := d.stat(name)
	if err != nil || st.Size > limit {
		return boundfs.File{}, errLedger
	}
	f, err := d.root.Read(d.rel+"/"+name, limit)
	if err != nil {
		return boundfs.File{}, errLedger
	}
	return f, nil
}

func (d *ledgerDir) inventory(idx ledgerIndex, extras ...string) error {
	if err := d.checkDir(false); err != nil {
		return errLedger
	}
	names := make([]string, 0, len(idx.Records)+2)
	names = append(names, "index")
	names = append(names, extras...)
	for _, r := range idx.Records {
		st, err := d.stat(r.ID)
		if err != nil || st.Size != int64(r.bytes()) || stamp(&st) != r.Stamp {
			return errLedger
		}
		names = append(names, r.ID)
	}
	if d.root.CheckEntries(d.rel, names...) != nil {
		return errLedger
	}
	return nil
}

// A process can die after creating a reserved file but before publishing the
// pending inventory. Never select those files or overwrite them on retry.
func (d *ledgerDir) incomplete(idx ledgerIndex) ([]string, error) {
	var dirty []string
	for _, name := range []string{idx.Next[0], idx.Next[1], "preparing"} {
		st, err := d.stat(name)
		if err == unix.ENOENT {
			continue
		}
		if err != nil || st.Size > review.MaxSharedBytes+portable.MaxImageBytes || name == "preparing" && st.Size > maxIndex {
			return nil, errLedger
		}
		dirty = append(dirty, name)
	}
	return dirty, nil
}

func openLedger(b binding) (*ledger, error) {
	path, err := ledgerPath(b)
	if err != nil {
		return nil, err
	}
	l := &ledger{binding: b, directory: path, entries: []Entry{}}
	d, err := accessLedger(path, false)
	if errors.Is(err, os.ErrNotExist) {
		l.index = ledgerIndex{Version: 1, Binding: b, Records: []record{}, Next: reserveIDs()}
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open private revision history: %w", err)
	}
	defer d.close()
	file, err := d.read("index", maxIndex)
	if err != nil {
		return nil, err
	}
	idx, err := decodeIndex(file.Data, b, d.home)
	if err != nil {
		return nil, err
	}
	l.index = idx
	var extras []string
	visible := len(idx.Records)
	if _, err := d.stat("pending"); err != unix.ENOENT {
		pending, err := d.read("pending", maxIndex)
		if err != nil {
			return nil, err
		}
		next, err := decodeIndex(pending.Data, b, d.home)
		if err != nil || !idx.precedes(next) {
			return nil, errLedger
		}
		idx, extras, l.interrupted = next, []string{"pending"}, true
		// The pending result is never a selectable observation, even if
		// today's disk bytes happen to match it.
		visible = len(idx.Records) - 1
		l.index = idx
	} else {
		extras, err = d.incomplete(idx)
		if err != nil {
			return nil, err
		}
		l.dirty = len(extras) > 0
	}
	if err := d.inventory(idx, extras...); err != nil {
		return nil, err
	}
	l.entries = make([]Entry, visible)
	for i := range l.entries {
		l.entries[i] = idx.Records[i].Entry
	}
	if l.interrupted {
		if _, _, err := l.get(l.entries[visible-1].ID); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (idx ledgerIndex) precedes(next ledgerIndex) bool {
	n := len(idx.Records)
	delta := len(next.Records) - n
	if delta < 1 || delta > 2 || !reflect.DeepEqual(next.Records[:n], idx.Records) {
		return false
	}
	added := next.Records[n:]
	for i, r := range added {
		if r.ID != idx.Next[i] {
			return false
		}
	}
	kind := added[delta-1].Kind
	return replacement(kind) && (delta == 1 || added[0].Kind == "before")
}

func (l *ledger) get(id string) (Entry, snapshot, error) {
	for i, e := range l.entries {
		if id != e.ID {
			continue
		}
		d, err := accessLedger(l.directory, false)
		if err != nil {
			return Entry{}, snapshot{}, errLedger
		}
		defer d.close()
		r := l.index.Records[i]
		file, err := d.read(id, int64(r.bytes()))
		if err != nil || d.home != l.index.Home {
			return Entry{}, snapshot{}, errLedger
		}
		st, err := d.stat(id)
		if err != nil || stamp(&st) != r.Stamp {
			return Entry{}, snapshot{}, errLedger
		}
		s, err := r.unpack(l.Path, file.Data)
		if err != nil {
			return Entry{}, snapshot{}, err
		}
		return e, s, nil
	}
	return Entry{}, snapshot{}, errors.New("unknown revision entry; choose a complete ID from doct history")
}
