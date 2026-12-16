//go:build !darwin && !linux

package boundfs

import (
	"errors"
	"os"
)

func CheckOwner(os.FileInfo) error                           { return errors.ErrUnsupported }
func CheckWritableDir(*os.File) error                        { return errors.ErrUnsupported }
func LockPair(*Root, *Root) (func(), error)                  { return nil, errors.ErrUnsupported }
func (File) ObjectID() string                                { panic(errors.ErrUnsupported) }
func (File) AccessGroup() uint32                             { panic(errors.ErrUnsupported) }
func (File) StageReplacement([]byte) (*Stage, error)         { return nil, errors.ErrUnsupported }
func (File) BirthTime() (int64, error)                       { return 0, errors.ErrUnsupported }
func (*Stage) Keep(func(string) error) (File, error)         { return File{}, errors.ErrUnsupported }
func (*Root) RemoveEmptyDir(string) error                    { return errors.ErrUnsupported }
func (File) ReplaceChecked(File, func() error) (File, error) { return File{}, errors.ErrUnsupported }
