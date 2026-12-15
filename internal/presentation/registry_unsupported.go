//go:build !darwin && !linux

package presentation

import (
	"errors"
	"os"

	"github.com/astrojerms/doct/internal/boundfs"
)

func owned(os.FileInfo) bool               { return false }
func lockIdentity(boundfs.File) string     { return "" }
func makeSession(*os.File, string) error   { return errors.ErrUnsupported }
func removeSession(*os.File, string) error { return errors.ErrUnsupported }
