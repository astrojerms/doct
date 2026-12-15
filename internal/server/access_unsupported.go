//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package server

import (
	"errors"
	"os"

	"github.com/astrojerms/doct/internal/project"
)

func openPrivate(string, *project.Project) (*os.File, os.FileInfo, error) {
	return nil, nil, errors.New("cannot verify private access file permissions on this platform")
}
