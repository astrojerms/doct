package portable

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/portable/pathcheck"
	"github.com/astrojerms/doct/internal/project"
)

const (
	maxImages      = 32
	maxImageBytes  = 16 << 20
	maxImagePixels = 64 << 20
)

// Never wrap a path, credential or decoder error in a grant diagnostic.
var errAsset = errors.New("cannot grant image assets: check relative paths, file safety, image formats and limits")

// Images admits only the host's explicit grants. Private files (e.g. the
// access policy and TLS credentials) are excluded by name and identity.
func Images(document string, names []string, private ...string) (asset.Set, error) {
	if len(names) == 0 {
		return nil, nil
	}
	dir, _, err := split(document)
	if err != nil {
		return nil, errAsset
	}
	// Check every component before cleaning the document path, even /../.
	root, err := boundfs.Open(dir, private...)
	if err != nil {
		return nil, errAsset
	}
	defer root.Close()
	abs, err := filepath.Abs(document)
	if err != nil {
		return nil, errAsset
	}
	return BoundImages(root, abs, names)
}

// BoundImages uses the caller's existing binding to the absolute document's
// parent. A presentation can thus admit grants before initializing a review.
func BoundImages(root *boundfs.Root, document string, names []string) (asset.Set, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if len(names) > maxImages || !filepath.IsAbs(document) {
		return nil, errAsset
	}
	switch strings.ToLower(filepath.Ext(document)) {
	case ".htm", ".html":
		return nil, errAsset
	}
	dir, base := filepath.Split(document)
	var configRoot string
	if config, err := os.UserConfigDir(); err == nil {
		configRoot = filepath.Join(config, "doct") + "/"
	}
	seen := make(pathcheck.Paths)
	if seen.Check(base, imageKey, false) != nil || privateImagePath(document, configRoot) {
		return nil, errAsset
	}
	for _, name := range names {
		if seen.Check(name, imageKey, false) != nil || strings.ContainsAny(name, "#%") ||
			strings.HasPrefix(name, ".") || strings.Contains(name, "/.") || privateImagePath(dir+name, configRoot) {
			return nil, errAsset
		}
	}
	// boundfs requires exact spelling and a single link. Together with
	// reserved path checks this excludes review and journal aliases without
	// having to open either file on a document-only export.
	if root.CheckFile(base, math.MaxInt64) != nil {
		return nil, errAsset
	}
	images := make(asset.Set, len(names))
	remaining, pixels := int64(maxImageBytes), maxImagePixels
	for _, name := range names {
		file, err := root.Read(name, min(remaining, asset.MaxBytes))
		if err != nil {
			return nil, errAsset
		}
		image, err := asset.Decode(file.Data)
		if err != nil || image.Pixels() > pixels {
			return nil, errAsset
		}
		remaining -= int64(len(file.Data))
		pixels -= image.Pixels()
		images[name] = image
	}
	return images, nil
}

// Compare portable spellings without changing the exact names used for
// filesystem access and Markdown lookup.
func imageKey(name string) string {
	return pathcheck.Fold(norm.NFD.String(name))
}

func privateImagePath(abs, configRoot string) bool {
	if configRoot != "" && strings.HasPrefix(abs, configRoot) {
		return true
	}
	// The registry remains private even if the host changes config roots
	// or selects a document inside the registry itself.
	var previous string
	for part := range strings.SplitSeq(abs, "/") {
		if strings.EqualFold(part, ".doct") || strings.HasPrefix(part, ".doct-") ||
			strings.EqualFold(part, project.Filename) || pathcheck.Reserved(part) ||
			strings.EqualFold(previous, "doct") && strings.EqualFold(part, "sessions") {
			return true
		}
		previous = part
	}
	return false
}
