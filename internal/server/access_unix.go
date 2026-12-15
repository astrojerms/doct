//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package server

import (
	"errors"
	"os"
	"syscall"

	"github.com/astrojerms/doct/internal/project"
)

func openPrivate(path string, workspace *project.Project) (*os.File, os.FileInfo, error) {
	var f *os.File
	var err error
	if workspace != nil {
		f, err = workspace.OpenPrivate(path)
	} else {
		f, err = os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	}
	if err != nil {
		return nil, nil, errors.New("cannot open private access file")
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Mode().Perm()&0400 == 0 ||
		int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		f.Close()
		return nil, nil, errors.New("access file must be a private regular file owned by this user (chmod 600)")
	}
	return f, info, nil
}
