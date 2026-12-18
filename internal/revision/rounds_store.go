//go:build linux || darwin

package revision

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/strictjson"
	"golang.org/x/sys/unix"
)

// A pass holds at most maxPassRecs 128-digit fingerprints plus its binding.
const maxPassBytes = 8 << 20

// passDir pins doct/rounds, a sibling of the revision ledgers. The source
// directory lock serializes every reader and writer of one binding's passes.
type passDir struct {
	root *boundfs.Root
	rel  string
	file *os.File
}

func (d *passDir) close() {
	if d.file != nil {
		d.file.Close()
	}
	d.root.Close()
}

func (d *passDir) fd() int { return int(d.file.Fd()) }

func (d *passDir) path(name string) string { return "/" + d.rel + "/" + name }

func passDirectory() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	config = strings.TrimRight(config, "/")
	if !filepath.IsAbs(config) || filepath.Clean(config) != config || !utf8.ValidString(config) {
		return "", errors.New("expected an absolute user configuration directory without dot components")
	}
	return filepath.Join(config, "doct", "rounds"), nil
}

// openPassDir applies the revision ledger's trust checks to the config
// parents and requires doct/rounds itself to be private. Only a mark creates it.
func openPassDir(create bool) (*passDir, error) {
	path, err := passDirectory()
	if err != nil {
		return nil, err
	}
	root, err := boundfs.Open("/")
	if err != nil {
		return nil, err
	}
	d := &passDir{root: root, rel: path[1:]}
	doct := filepath.Dir(d.rel)
	for _, name := range []string{filepath.Dir(doct), doct, d.rel} {
		if create {
			if err := root.Dir(name, true); err != nil {
				d.close()
				return nil, err
			}
		}
		file, _, err := root.OpenDir(name)
		if err != nil {
			d.close()
			return nil, err
		}
		info, err := file.Stat()
		if err != nil || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() || info.Mode().Perm()&0522 != 0500 ||
			name == d.rel && info.Mode() != os.ModeDir|0700 {
			file.Close()
			d.close()
			return nil, errors.New("review passes require trusted user-owned config parents and a private " + path + " directory (chmod 700)")
		}
		if name != d.rel {
			file.Close()
			continue
		}
		d.file = file
	}
	return d, nil
}

func readPass(b binding, handle string) (passState, error) {
	d, err := openPassDir(false)
	if errors.Is(err, os.ErrNotExist) {
		return passState{state: passMissing, identity: "absent"}, nil
	}
	if err != nil {
		return passState{state: passUnusable, identity: "unusable", reason: "private pass storage is not trusted; it requires user-owned config parents and a private doct/rounds directory (chmod 700)"}, nil
	}
	defer d.close()
	return d.read(b, passKey(b, handle)), nil
}

func privatePassFile(st *unix.Stat_t) bool {
	return st.Mode == unix.S_IFREG|0600 && st.Nlink == 1 && int(st.Uid) == os.Geteuid()
}

// read never discloses a record's contents in its reason. It explains how to
// remove only this pass, leaving history, review and source alone.
func (d *passDir) read(b binding, key string) passState {
	unusable := func(problem string) passState {
		return passState{
			state: passUnusable, identity: "unusable", file: d.path(key),
			reason: "the review pass record is " + problem + "; to start this reviewer's passes again, remove only the pass file",
		}
	}
	var st unix.Stat_t
	err := unix.Fstatat(d.fd(), key, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err == unix.ENOENT {
		return passState{state: passMissing, identity: "absent"}
	}
	if err != nil || !privatePassFile(&st) {
		return unusable("unsafe (expected a private regular file (chmod 600) without links)")
	}
	if st.Size > maxPassBytes {
		return unusable("oversized")
	}
	f, err := d.root.Read(d.rel+"/"+key, maxPassBytes)
	if err != nil {
		return unusable("unreadable")
	}
	rec, err := decodePass(f.Data, b, key)
	if err != nil {
		return unusable("damaged or bound to another document or reviewer")
	}
	return passState{state: passPresent, record: rec, identity: f.Fingerprint(), file: d.path(key)}
}

// Include the expected opaque filename so a valid record moved between
// handles fails verification without storing the handle. As with the
// ledger, this detects corruption, not forgery by the storage owner.
func passChecksum(key string, data []byte) (sum [sha256.Size]byte) {
	h := sha256.New()
	h.Write([]byte(key))
	h.Write(data)
	h.Sum(sum[:0])
	return sum
}

func encodePass(r passRecord, key string) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil || len(data)+sha256.Size > maxPassBytes {
		return nil, errors.New("review pass limit exceeded")
	}
	h := passChecksum(key, data)
	return append(data, h[:]...), nil
}

func decodePass(data []byte, b binding, key string) (passRecord, error) {
	var r passRecord
	if len(data) < sha256.Size {
		return r, errLedger
	}
	body := data[:len(data)-sha256.Size]
	if passChecksum(key, body) != [sha256.Size]byte(data[len(body):]) || strictjson.Decode(body, &r, nil) != nil || r.validate(b) != nil {
		return passRecord{}, errLedger
	}
	return r, nil
}

var syncPassDirectory = (*os.File).Sync

// writePass replaces one pass atomically: a complete, synced temporary file
// renamed over the key. A crash leaves the previous or the new pass, never a
// mixture. Recheck the live inputs and the staged file before the rename.
func writePass(b binding, handle string, prior passState, r passRecord, check func() error) (err error) {
	key := passKey(b, handle)
	data, err := encodePass(r, key)
	if err != nil {
		return err
	}
	d, err := openPassDir(true)
	if err != nil {
		return err
	}
	defer d.close()
	temp := key + ".new"
	// Only a crashed writer of this binding and handle leaves this name, and
	// the source directory lock excludes a live one.
	var st unix.Stat_t
	switch err := unix.Fstatat(d.fd(), temp, &st, unix.AT_SYMLINK_NOFOLLOW); {
	case err == unix.ENOENT:
	case err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || int(st.Uid) != os.Geteuid():
		return errors.New("unexpected file at " + d.path(temp) + "; remove it before marking again")
	default:
		if err := unix.Unlinkat(d.fd(), temp, 0); err != nil {
			return err
		}
	}
	fd, err := unix.Openat(d.fd(), temp, unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	removeTemp := true
	defer func() {
		if removeTemp {
			err = errors.Join(err, unix.Unlinkat(d.fd(), temp, 0))
		}
	}()
	file := os.NewFile(uintptr(fd), temp)
	_, err = file.Write(data)
	if err == nil {
		// A restrictive umask can strip owner permissions from Openat.
		err = file.Chmod(0600)
	}
	if err == nil {
		err = file.Sync()
	}
	if err == nil {
		err = unix.Fstat(fd, &st)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if d.read(b, key).identity != prior.identity {
		return ErrStaleGuard
	}
	if err := check(); err != nil {
		return err
	}
	var staged unix.Stat_t
	if err := unix.Fstatat(d.fd(), temp, &staged, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if !privatePassFile(&staged) || staged.Dev != st.Dev || staged.Ino != st.Ino || staged.Size != int64(len(data)) {
		return errors.New("cannot publish an unsafe or changed review pass")
	}
	if err := unix.Renameat(d.fd(), temp, d.fd(), key); err != nil {
		// EIO is the exception to POSIX's unchanged-destination guarantee.
		if err == unix.EIO {
			removeTemp = false
			return errors.Join(ErrMarkUncertain, err)
		}
		return err
	}
	removeTemp = false
	if err := syncPassDirectory(d.file); err != nil {
		return errors.Join(ErrMarkUncertain, err)
	}
	return nil
}
