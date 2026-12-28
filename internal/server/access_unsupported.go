//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package server

import (
	"errors"
	"os"
)

func openPrivate(string, privateOpener) (*os.File, os.FileInfo, error) {
	return nil, nil, errors.New("cannot verify private access file permissions on this platform")
}
