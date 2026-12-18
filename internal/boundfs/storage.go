package boundfs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Named private trees under any doct directory, including one from a
// previous config root: sessions, revision ledgers, review passes and saved
// comparison passes.
var namedStorage = []string{"sessions", "revisions", "rounds", "passes"}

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
			strings.EqualFold(filepath.Base(parent), "doct") && slices.ContainsFunc(namedStorage, func(name string) bool { return strings.EqualFold(base, name) }) {
			return errors.New("cannot use private doct storage; choose a separate local path")
		}
		dir = parent
	}
}
