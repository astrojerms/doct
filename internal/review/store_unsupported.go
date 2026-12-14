//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package review

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

const reviewOpenFlags = 0

func lockDirectory(string) (*os.File, error) {
	return nil, fmt.Errorf("review updates on %s: %w", runtime.GOOS, errors.ErrUnsupported)
}
