//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package server

import (
	"errors"
	"os"
)

func openPrivate(string) (*os.File, error) {
	return nil, errors.New("cannot verify private access file permissions on this platform")
}
