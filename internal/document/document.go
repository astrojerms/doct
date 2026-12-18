package document

import (
	"crypto/sha256"
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
)

type Snapshot struct {
	Path     string
	Markdown []byte
}

func Read(path string) (Snapshot, error) {
	if _, err := boundfs.LocalReviewPath(path, true); err != nil {
		return Snapshot{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Snapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("%q is not a regular file", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}
	if !utf8.Valid(data) {
		return Snapshot{}, fmt.Errorf("%q is not valid UTF-8", path)
	}
	return Snapshot{Path: path, Markdown: data}, nil
}

func (s Snapshot) Revision() string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256(s.Markdown))
}
