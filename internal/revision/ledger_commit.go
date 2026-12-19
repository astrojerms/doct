//go:build linux || darwin

package revision

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

// Always create exclusively. Until the index rename the newly reserved names
// are staging data only. Write original images directly after the Markdown
// rather than making another full-sized copy or encoding them in JSON.
func (d *ledgerDir) write(name string, data []byte, images ...[]byte) (string, error) {
	st, err := writePrivate(d.fd(), name, data, images...)
	if err != nil {
		return "", err
	}
	return stamp(&st), nil
}

// The caller owns the staged name only on success. An owner-restricting
// umask must not strand an unreadable payload or inventory in the ledger.
func writePrivate(parent int, name string, data []byte, images ...[]byte) (unix.Stat_t, error) {
	var opened unix.Stat_t
	fd, err := unix.Openat(parent, name, unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_WRONLY, 0600)
	if err != nil {
		return opened, err
	}
	file := os.NewFile(uintptr(fd), name)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	for _, image := range images {
		if err != nil {
			break
		}
		_, err = file.Write(image)
	}
	if err == nil {
		err = file.Sync()
	}
	statErr := unix.Fstat(fd, &opened)
	err = errors.Join(err, statErr, file.Close())
	// Verify identity separately from permissions: a failed chmod still
	// leaves our exclusively created file to remove, never a substitute.
	var named unix.Stat_t
	if statErr != nil || unix.Fstatat(parent, name, &named, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		!sameStagedFile(&named, &opened) || named.Ctim != opened.Ctim {
		return opened, errors.Join(err, errLedger)
	}
	if named.Mode != unix.S_IFREG|0600 || named.Size < 0 {
		err = errors.Join(err, errLedger)
	}
	if err != nil {
		err = errors.Join(err, unix.Unlinkat(parent, name, 0))
	}
	return named, err
}

func sameStagedFile(named, opened *unix.Stat_t) bool {
	return named.Dev == opened.Dev && named.Ino == opened.Ino && named.Mtim == opened.Mtim && named.Size == opened.Size &&
		named.Mode&unix.S_IFMT == unix.S_IFREG && named.Nlink == 1 && int(named.Uid) == os.Geteuid()
}

func (d *ledgerDir) pin(name string, want []byte) (func() error, error) {
	f, err := d.read(name, int64(len(want)))
	if err != nil || !bytes.Equal(f.Data, want) {
		return nil, errLedger
	}
	return f.CheckIdentity, nil
}

// Report a possible rename separately from its durability. Only a definite
// refusal permits cleanup; EIO can leave either name visible.
func (d *ledgerDir) move(name, to string) (bool, error) {
	if err := unix.Renameat(d.fd(), name, d.fd(), to); err != nil {
		return err == unix.EIO, err
	}
	return true, d.file.Sync()
}

// Forget only our own staging files and only before possible source
// publication. Make removal of the pending inventory durable first.
func (d *ledgerDir) abort(extra string, data []byte, added []record) error {
	if extra != "" {
		f, err := d.read(extra, int64(len(data)))
		if err != nil || !bytes.Equal(f.Data, data) {
			return errLedger
		}
		if err := f.Remove(); err != nil {
			return err
		}
	}
	for _, r := range added {
		st, err := d.stat(r.ID)
		if err != nil || stamp(&st) != r.Stamp {
			return errLedger
		}
		if err := unix.Unlinkat(d.fd(), r.ID, 0); err != nil {
			return err
		}
	}
	return d.file.Sync()
}

// Publish an empty inventory bound to the staged directory's identity. The
// directory rename preserves that identity. Never replace even an empty
// destination, and never roll back a rename if syncing its parent fails.
func (d *ledgerDir) publishInitial(path string, idx ledgerIndex, data []byte) (err error) {
	parent, _, err := d.root.OpenDir(filepath.Dir(d.rel))
	if err != nil {
		return err
	}
	defer parent.Close()
	fd := int(parent.Fd())
	stage := filepath.Base(d.rel)
	target := path[1:]
	_, err = d.write("index", data)
	written := err == nil
	defer func() {
		if d.rel == target || d.checkDir(false) != nil {
			return
		}
		if written {
			err = errors.Join(err, d.abort("index", data, nil))
		}
		err = errors.Join(err, unix.Unlinkat(fd, stage, unix.AT_REMOVEDIR))
	}()
	if err != nil {
		return err
	}
	if err := d.file.Sync(); err != nil {
		return err
	}
	if _, err := d.pin("index", data); err != nil || d.inventory(idx) != nil {
		return errLedger
	}
	if err := publishLedger(fd, stage, filepath.Base(target)); err != nil {
		return err
	}
	d.rel = target
	return parent.Sync()
}

// commit runs under the same directory lock as review decisions. publish
// must check the staged inventory alongside its live preconditions and return
// true whenever a source rename might have happened. For a checkpoint it
// only validates the live observation. Neither recovery nor an error path
// attempts to infer a committed source change from its bytes.
func (l *ledger) commit(before *snapshot, after snapshot, from string, publish func(func() error) (bool, error)) (entry Entry, err error) {
	added, sources, err := l.plan(before, after, from)
	if err != nil {
		return Entry{}, err
	}
	return l.stage(added, sources, reserveIDs(), publish)
}

// A sync stages both histories before replacing either source. In that case
// leave the pending inventory for the exchange journal to finish explicitly.
func (l *ledger) stage(added []record, sources []snapshot, nextIDs [2]string, publish func(func() error) (bool, error)) (entry Entry, err error) {
	first := l.index.Home == ""
	d, err := accessLedger(l.directory, first)
	if err != nil {
		return Entry{}, fmt.Errorf("open private revision history: %w", err)
	}
	defer d.close()
	old := l.index
	if first {
		old.Home = d.home
	}
	index, err := old.encode()
	if err != nil {
		return Entry{}, err
	}
	if first {
		if err := d.publishInitial(l.directory, old, index); err != nil {
			return Entry{}, err
		}
	}
	checkOld, err := d.pin("index", index)
	if err != nil || old.Home != d.home || d.inventory(old) != nil {
		return Entry{}, errLedger
	}

	var data []byte
	extra := ""
	written := 0
	keep := false
	defer func() {
		if !keep && written > 0 {
			if cleanup := d.abort(extra, data, added[:written]); cleanup != nil {
				err = errors.Join(err, fmt.Errorf("inspect private revision staging: %w", cleanup))
			}
		}
	}()
	for i, s := range sources {
		added[i].Stamp, err = d.write(added[i].ID, s.Markdown, s.Media.Originals...)
		if err != nil {
			return Entry{}, fmt.Errorf("retain private revision: %w", err)
		}
		written++
	}
	next := old
	next.Records = append(slices.Clip(old.Records), added...)
	next.Next = nextIDs
	if err := next.validate(l.binding, d.home); err != nil {
		return Entry{}, err
	}
	data, err = next.encode()
	if err != nil {
		return Entry{}, err
	}
	if _, err := d.write("preparing", data); err != nil {
		return Entry{}, err
	}
	extra = "preparing"
	// Persist every payload name before publishing the pending index.
	if err := d.file.Sync(); err != nil {
		return Entry{}, err
	}
	checkpoint := added[len(added)-1].Kind == "checkpoint"
	if !checkpoint {
		if moved, err := d.move(extra, "pending"); err != nil {
			keep = moved
			return Entry{}, fmt.Errorf("could not prepare revision; inspect history before retrying: %w", err)
		}
		extra = "pending"
	}
	checkNext, err := d.pin(extra, data)
	if err != nil {
		return Entry{}, err
	}
	check := func() error {
		if checkOld() != nil || checkNext() != nil {
			return errLedger
		}
		return d.inventory(next, extra)
	}
	if publish == nil {
		if err := check(); err != nil {
			return Entry{}, err
		}
		keep = true
		return added[len(added)-1].Entry, nil
	}
	published, err := publish(check)
	if !published {
		return Entry{}, err
	}
	// The checkpoint callback only validates live inputs. No source was
	// replaced, so the staging files remain ours until the index rename.
	keep = !checkpoint
	if err != nil {
		return Entry{}, errors.Join(errInterrupted, err)
	}
	if err = check(); err == nil {
		var moved bool
		moved, err = d.move(extra, "index")
		keep = keep || moved
	}
	if err != nil {
		return Entry{}, fmt.Errorf("cannot confirm revision publication; inspect the current file and doct history before continuing: %w", err)
	}
	return added[len(added)-1].Entry, nil
}
