package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/astrojerms/doct/internal/document"
)

const sidecarSuffix = ".doct.json"

// ErrRevisionChanged means the Markdown changed before Update could publish.
var ErrRevisionChanged = errors.New("revision changed during update")

// Load reads the review beside a Markdown path. A missing review has no ID.
func Load(path string) (File, error) {
	file, _, err := load(path + sidecarSuffix)
	return file, err
}

func load(name string) (File, os.FileInfo, error) {
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return File{Version: 1, Threads: []Thread{}}, nil, nil
	}
	if err != nil {
		return File{}, nil, err
	}
	if !info.Mode().IsRegular() {
		return File{}, nil, fmt.Errorf("review %q must be a regular file, not a link or special file", name)
	}

	f, err := os.OpenFile(name, os.O_RDONLY|reviewOpenFlags, 0)
	if err != nil {
		return File{}, nil, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return File{}, nil, err
	}
	if !info.Mode().IsRegular() {
		return File{}, nil, fmt.Errorf("review %q is not a regular file", name)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return File{}, nil, err
	}
	file, err := decodeFile(data)
	if err != nil {
		return File{}, nil, fmt.Errorf("invalid review %q: %w", name, err)
	}
	return file, info, nil
}

// Update applies fn to the latest review under a directory lock. A failed
// update never publishes the candidate, including on first initialization.
func Update(doc document.Snapshot, fn func(*File) error) error {
	name := doc.Path + sidecarSuffix
	// Unlike filepath.Dir, Split preserves symlink/.. path components.
	dir, _ := filepath.Split(name)
	if dir == "" {
		dir = "."
	}
	lock, err := lockDirectory(dir)
	if err != nil {
		return fmt.Errorf("lock review directory %q: %w", dir, err)
	}
	defer lock.Close()

	file, original, err := load(name)
	if err != nil {
		return err
	}
	if original == nil {
		file = NewFile()
	}
	if err := fn(&file); err != nil {
		return err
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("invalid review update: %w", err)
	}
	if err := publish(dir, name, &file, doc, original); err != nil {
		return fmt.Errorf("save review %q: %w", name, err)
	}
	return nil
}

func publish(dir, name string, file *File, doc document.Snapshot, original os.FileInfo) (err error) {
	tmp, err := os.CreateTemp(dir, ".doct-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err = enc.Encode(file); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := checkDestination(name, original, doc.Path); err != nil {
		return err
	}
	current, err := document.Read(doc.Path)
	if err != nil {
		return err
	}
	if !bytes.Equal(doc.Markdown, current.Markdown) {
		return fmt.Errorf("document %q %w", doc.Path, ErrRevisionChanged)
	}
	return os.Rename(tmp.Name(), name)
}

// Notice replacements while preparing the update. This is not a lock on
// external writers: only cooperating updates serialize the check and rename.
func checkDestination(name string, original os.FileInfo, source string) error {
	current, err := os.Lstat(name)
	if original == nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if original == nil || !current.Mode().IsRegular() || !os.SameFile(original, current) ||
		original.Size() != current.Size() || !original.ModTime().Equal(current.ModTime()) {
		return errors.New("review changed during update")
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if os.SameFile(info, current) {
		return errors.New("review and document refer to the same file")
	}
	return nil
}
