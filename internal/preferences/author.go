// Package preferences stores terminal defaults outside the shared review.
package preferences

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Keep one preference per file. Changing or clearing the author must not
// overwrite any other setting, even across concurrent CLI and TUI sessions.
func authorPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("expected an absolute user configuration directory")
	}
	return filepath.Join(dir, "doct", "author"), nil
}

func checkFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("author preference %q must be a regular file, not a link or special file", path)
	}
	return nil
}

func validate(name string) error {
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" {
		return errors.New("expected a nonblank UTF-8 display author")
	}
	return nil
}

// Author returns the saved display name only, or "" when none is configured.
func Author() (string, error) {
	path, err := authorPath()
	if err != nil {
		// Processes without a home or config directory have no saved default.
		return "", nil
	}
	data, err := readAuthor(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	name := string(data)
	if err := validate(name); err != nil {
		return "", fmt.Errorf("invalid author preference %q: %w", path, err)
	}
	return name, nil
}

func readAuthor(path string) ([]byte, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// SetAuthor saves a display name verbatim. An empty name clears the default.
func SetAuthor(name string) error {
	path, err := authorPath()
	if err != nil {
		return err
	}
	if err := checkFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if name == "" {
		if err := os.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := validate(name); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".author-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(name)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
