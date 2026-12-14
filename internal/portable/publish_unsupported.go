//go:build !darwin && !linux

package portable

import (
	"errors"
	"fmt"
	"runtime"
)

func publish(string, string) error {
	return fmt.Errorf("exclusive directory rename on %s: %w", runtime.GOOS, errors.ErrUnsupported)
}
