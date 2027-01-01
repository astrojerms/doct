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
)

const (
	MaxImages      = 32
	MaxImageBytes  = 16 << 20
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
	return boundImages(root, document, names, nil)
}

// SnapshotImages admits the same explicit grants as BoundImages, also
// returning the exact original bytes in the caller's order.
func SnapshotImages(root *boundfs.Root, document string, names []string) (asset.Set, [][]byte, error) {
	if len(names) > MaxImages {
		return nil, nil, errAsset
	}
	originals := make([][]byte, len(names))
	images, err := boundImages(root, document, names, originals)
	if err != nil {
		return nil, nil, err
	}
	return images, originals, nil
}

// ValidImageNames checks live grant names without opening any file.
func ValidImageNames(document string, names []string) bool {
	return validImageNames(document, names, pathcheck.PrivateImage)
}

// ValidCheckpointImageNames checks stored Markdown evidence, not permission
// to read those names from disk.
func ValidCheckpointImageNames(document string, names []string) bool {
	if len(names) != 0 {
		switch strings.ToLower(filepath.Ext(document)) {
		case ".htm", ".html":
			return false
		}
	}
	return validImageNames(document, names, pathcheck.PrivateCheckpointImage)
}

func validImageNames(document string, names []string, private func(string) bool) bool {
	if len(names) == 0 {
		return true
	}
	if len(names) > MaxImages || !filepath.IsAbs(document) {
		return false
	}
	dir, base := filepath.Split(document)
	var configRoot string
	if config, err := os.UserConfigDir(); err == nil {
		configRoot = filepath.Join(config, "doct") + "/"
	}
	excluded := func(abs string) bool {
		return configRoot != "" && strings.HasPrefix(abs, configRoot) || private(abs)
	}
	seen := make(pathcheck.Paths)
	if seen.Check(base, imageKey, false) != nil || excluded(document) {
		return false
	}
	for _, name := range names {
		if !seen.Image(name, imageKey) || excluded(dir+name) {
			return false
		}
	}
	return true
}

func boundImages(root *boundfs.Root, document string, names []string, originals [][]byte) (asset.Set, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if !ValidImageNames(document, names) {
		return nil, errAsset
	}
	// boundfs requires exact spelling and a single link. Together with
	// reserved path checks this excludes review and journal aliases without
	// having to open either file on a document-only export.
	if root.CheckFile(filepath.Base(document), math.MaxInt64) != nil {
		return nil, errAsset
	}
	return decodeImages(names, func(i int, limit int64) ([]byte, error) {
		file, err := root.Read(names[i], limit)
		if err == nil && originals != nil {
			originals[i] = file.Data
		}
		return file.Data, err
	})
}

// DecodeImages validates a stored inventory against the same passive content
// and aggregate budgets as a live grant. Names never trigger file access.
func DecodeImages(document string, names []string, originals [][]byte) (asset.Set, error) {
	if len(originals) != len(names) || !ValidCheckpointImageNames(document, names) {
		return nil, errAsset
	}
	return decodeImages(names, func(i int, _ int64) ([]byte, error) {
		return originals[i], nil
	})
}

func decodeImages(names []string, read func(int, int64) ([]byte, error)) (asset.Set, error) {
	images := make(asset.Set, len(names))
	remaining, pixels := int64(MaxImageBytes), maxImagePixels
	for i, name := range names {
		data, err := read(i, min(remaining, asset.MaxBytes))
		if err != nil || int64(len(data)) > remaining {
			return nil, errAsset
		}
		image, err := asset.Decode(data)
		if err != nil || image.Pixels() > pixels {
			return nil, errAsset
		}
		remaining -= int64(len(data))
		pixels -= image.Pixels()
		images[name] = image
	}
	return images, nil
}

// Compare portable spellings without changing the exact names used for
// filesystem access and document lookup.
func imageKey(name string) string {
	return pathcheck.Fold(norm.NFD.String(name))
}
