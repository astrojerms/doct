//go:build !darwin && !linux

package boundfs

import (
	"errors"
	"os"
)

func (*Root) OpenDir(string) (*os.File, string, error) { return nil, "", errors.ErrUnsupported }
func (File) TryLock() (*os.File, error)                { return nil, errors.ErrUnsupported }
