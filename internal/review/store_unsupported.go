//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package review

import (
	"errors"
	"os"
)

const reviewOpenFlags = 0

// Unreachable: acceptance requires a directory lock.
func fileIdentity(os.FileInfo) string {
	panic(errors.ErrUnsupported)
}

func validFilePair(os.FileInfo, string, string) bool {
	panic(errors.ErrUnsupported)
}
