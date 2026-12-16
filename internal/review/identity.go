package review

import (
	"errors"
	"os"
)

// PresenceID verifies a readable single-file review without reading Markdown
// or creating a sidecar. The empty identity is only valid before initialization.
// This does not validate source-dependent targets and cannot authorize a view.
func PresenceID(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", ErrDenied
	}
	source, err := os.OpenFile(path, os.O_RDONLY|reviewOpenFlags, 0)
	if err != nil {
		return "", err
	}
	defer source.Close()
	opened, err := source.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", ErrBusy
	}
	file, original, err := load(path+sidecarSuffix, false)
	if err != nil {
		return "", err
	}
	if original.info != nil {
		if err := original.checkIdentity(); err != nil {
			return "", ErrBusy
		}
	} else if _, err := os.Lstat(original.name); !errors.Is(err, os.ErrNotExist) {
		return "", ErrBusy
	}
	return file.DocumentID, nil
}

// CheckPresence verifies the actual bound review ID and access to both files.
// Unlike Check, it needs neither the Markdown nor any target evidence.
func (s *Store) CheckPresence(authorized func() bool) error {
	for range 2 {
		if !authorized() {
			return ErrDenied
		}
		_, sidecar, err := s.currentReview()
		if err == nil {
			err = s.root.CheckFile(s.source, MaxSharedBytes)
		}
		if err == nil {
			err = s.checkRead(sidecar)
		}
		if !s.snapshotChanged(err) {
			return err
		}
	}
	return ErrBusy
}
