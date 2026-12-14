//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package portable

import (
	"errors"
	"os"
)

func openInput(*os.Root, string) (*os.File, error) { return nil, errors.ErrUnsupported }
func lockShared(*os.File) error                    { return errors.ErrUnsupported }
