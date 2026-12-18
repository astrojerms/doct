package boundfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errPrivateStorage = errors.New("cannot use private doct storage; choose a separate local path")

// OutsideHistory excludes private revision ledgers and passes, even under a
// previous config root. Unlike managed sessions these trees can never hold a
// review. Callers supply a clean path, or a canonical portable name.
func OutsideHistory(name string) error {
	var parent string
	for part := range strings.SplitSeq(filepath.ToSlash(name), "/") {
		if strings.EqualFold(parent, "doct") && (strings.EqualFold(part, "revisions") ||
			strings.EqualFold(part, "rounds") || strings.EqualFold(part, "passes")) {
			return errPrivateStorage
		}
		parent = part
	}
	return nil
}

// LocalReviewPath checks the chosen and physical locations for ordinary
// local operations that permit parent links. Resolve before cleaning so a
// link followed by /.. retains its meaning. Only plain source reads follow
// the final link; a sidecar or output may not even exist yet.
func LocalReviewPath(name string, followFinal bool) (string, error) {
	if !filepath.IsAbs(name) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		name = cwd + string(filepath.Separator) + name
	}
	chosen := filepath.Clean(name)
	if err := OutsideHistory(chosen); err != nil {
		return "", err
	}
	var base string
	if !followFinal {
		name, base = filepath.Split(name)
	}
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	if base != "" {
		real = filepath.Join(real, base)
	}
	if real != chosen {
		if err := OutsideHistory(real); err != nil {
			return "", err
		}
	}
	return real, nil
}

// OutsideStorage excludes doct's private trees even after switching config
// roots. This is a lexical check only: callers must separately check all
// components of the original path without following links before use.
func OutsideStorage(abs string) error {
	return outsideStorage(abs, false)
}

// OutsideStorageAllowMissingHome performs the same checks for paths that can
// be used without HOME. Always exclude named storage trees, even when there
// is no user configuration directory.
func OutsideStorageAllowMissingHome(abs string) error {
	return outsideStorage(abs, true)
}

func outsideStorage(abs string, allowMissingHome bool) error {
	if !filepath.IsAbs(abs) || filepath.Clean(abs) != abs {
		return errors.New("expected a clean absolute path")
	}
	if err := OutsideHistory(abs); err != nil {
		return err
	}
	config, err := os.UserConfigDir()
	if err != nil && (!allowMissingHome || os.Getenv("HOME") != "") {
		return err
	}
	var private string
	if config != "" {
		private = filepath.Join(config, "doct")
	}
	for dir := abs; ; {
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		base := filepath.Base(dir)
		if strings.EqualFold(dir, private) || strings.EqualFold(base, ".doct") || strings.EqualFold(base, ".doct-sync") ||
			strings.EqualFold(filepath.Base(parent), "doct") && strings.EqualFold(base, "sessions") {
			return errPrivateStorage
		}
		dir = parent
	}
}
