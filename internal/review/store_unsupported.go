//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package review

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

const reviewOpenFlags = 0

// Unreachable: acceptance requires a directory lock.
func fileIdentity(os.FileInfo) string {
	panic(errors.ErrUnsupported)
}

func validFilePair(os.FileInfo, string, string) bool {
	panic(errors.ErrUnsupported)
}

func lockDirectory(string) (*os.File, error) {
	return nil, fmt.Errorf("review updates on %s: %w", runtime.GOOS, errors.ErrUnsupported)
}
