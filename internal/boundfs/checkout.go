//go:build darwin || linux

package boundfs

import (
	"io/fs"
	"path"

	"golang.org/x/sys/unix"
)

// A checkout has one private state file one level below the working files.
// Keep the exact inventory and directory identity through exclusive rename.
type checkoutFile struct {
	path   string
	parent identity
	file   File
}

// StageCheckout stages named working files and one nested state file. As for
// StageDir, keep the data unchanged and defer Discard even on success.
func (r *Root) StageCheckout(name string, files map[string][]byte, statePath string, data []byte) (*DirStage, error) {
	dir := path.Dir(statePath)
	if !valid(statePath) || dir == "." || path.Base(dir) != dir {
		return nil, fs.ErrInvalid
	}
	entries := make([]File, 0, len(files))
	for base, content := range files {
		if !valid(base) || base == "." || base == dir || path.Base(base) != base {
			return nil, fs.ErrInvalid
		}
		entries = append(entries, File{name: base, Data: content})
	}
	s, err := r.StageDir(name, entries...)
	if err != nil {
		return nil, err
	}
	if err := s.addState(dir, statePath, data); err != nil {
		s.Discard()
		return nil, err
	}
	return s, nil
}

func (s *DirStage) addState(dir, name string, data []byte) error {
	if err := unix.Mkdirat(s.fd, dir, 0700); err != nil {
		return err
	}
	fd, st, err := openDir(s.fd, dir)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	s.state = &checkoutFile{path: name, parent: id(&st)}
	s.names = append(s.names, dir)
	if !s.privateState() {
		return errUnsafe
	}
	stage, err := s.root.Stage(s.dir+"/"+name, data, 0600)
	if err != nil {
		return err
	}
	s.state.file, err = stage.Publish(nil)
	stage.Discard()
	if err != nil {
		return err
	}
	return unix.Fsync(fd)
}

func (s *DirStage) privateState() bool {
	var st unix.Stat_t
	return unix.Fstat(s.fd, &st) == nil && privateDir(&st) && st.Mode == unix.S_IFDIR|0700 &&
		unix.Fstatat(s.fd, path.Dir(s.state.path), &st, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		id(&st) == s.state.parent && privateDir(&st) && st.Mode == unix.S_IFDIR|0700
}

func (s *DirStage) checkState() error {
	if !s.privateState() {
		return errChanged
	}
	if err := s.state.file.Check(); err != nil {
		return err
	}
	return s.root.CheckEntries(path.Dir(s.state.file.name), path.Base(s.state.path))
}

func (s *DirStage) discardState() {
	if s.state.file.Info != nil {
		s.state.file.Remove()
	}
	if s.privateState() {
		unix.Unlinkat(s.fd, path.Dir(s.state.path), unix.AT_REMOVEDIR)
	}
}
