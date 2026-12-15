//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package dirlock

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

func Lock(string) (*os.File, error) {
	return nil, fmt.Errorf("directory locking on %s: %w", runtime.GOOS, errors.ErrUnsupported)
}
