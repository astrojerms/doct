//go:build !darwin && !linux

package boundfs

import (
	"errors"
	"os"
)

// There is no presentation registry on these platforms. Ordinary single-file
// reviews still use the platform's directory lock where supported.
func CheckReviewLock(int) (bool, error) { return false, nil }

func (*Root) DiscardUnpublished([]File) error          { return errors.ErrUnsupported }
func (*Root) LockForCleanup() (func(), error)          { return nil, errors.ErrUnsupported }
func (*Root) OpenDir(string) (*os.File, string, error) { return nil, "", errors.ErrUnsupported }
func (File) TryLock() (*os.File, error)                { return nil, errors.ErrUnsupported }
