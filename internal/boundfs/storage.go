package boundfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// OutsideStorage excludes doct's private trees even after switching config
// roots. This is a lexical check only: callers must separately check all
// components of the original path without following links before use.
func OutsideStorage(abs string) error {
	if !filepath.IsAbs(abs) || filepath.Clean(abs) != abs {
		return errors.New("expected a clean absolute path")
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	private := filepath.Join(config, "doct")
	for dir := abs; ; {
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		base := filepath.Base(dir)
		if strings.EqualFold(dir, private) || strings.EqualFold(base, ".doct") || strings.EqualFold(base, ".doct-sync") ||
			strings.EqualFold(filepath.Base(parent), "doct") && (strings.EqualFold(base, "sessions") || strings.EqualFold(base, "revisions")) {
			return errors.New("cannot use private doct storage; choose a separate local path")
		}
		dir = parent
	}
}
