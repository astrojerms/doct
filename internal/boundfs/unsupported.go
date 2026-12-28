//go:build !darwin && !linux

package boundfs

import (
	"context"
	"errors"
	"os"
)

// Never fall back to path-based I/O on platforms without the complete set of
// non-following descriptor operations, locks and exclusive atomic publication.
type Root struct{}
type File struct {
	Data []byte
	Info os.FileInfo
}
type Stage struct{ Info os.FileInfo }

func Open(string, ...string) (*Root, error)        { return nil, errors.ErrUnsupported }
func (*Root) ProtectFrom(*Root)                    {}
func (*Root) Close() error                         { return errors.ErrUnsupported }
func (*Root) OpenPrivate(string) (*os.File, error) { return nil, errors.ErrUnsupported }
func (*Root) Dir(string, bool) error               { return errors.ErrUnsupported }
func (*Root) Lock(...string) (func(), error)       { return nil, errors.ErrUnsupported }
func (*Root) LockContext(context.Context, ...string) (func(), error) {
	return nil, errors.ErrUnsupported
}
func (*Root) ReadUnchanged(string, int64, File, []byte, int64) (bool, error) {
	return false, errors.ErrUnsupported
}
func (*Root) ReadOrStat(string, int64) (File, os.FileInfo, error) {
	return File{}, nil, errors.ErrUnsupported
}
func (*Root) Read(string, int64) (File, error)   { return File{}, errors.ErrUnsupported }
func (*Root) CheckFile(string, int64) error      { return errors.ErrUnsupported }
func (*Root) RegularOrAbsent(string, int64) bool { return false }
func (*Root) Absent(string) error                { return errors.ErrUnsupported }
func (File) CheckIdentity() error                { return errors.ErrUnsupported }
func (File) CheckWritable() error                { return errors.ErrUnsupported }
func (File) Check() error                        { return errors.ErrUnsupported }
func (File) Sync() error                         { return errors.ErrUnsupported }
func (File) Remove() error                       { return errors.ErrUnsupported }
func (*Stage) Discard()                          { panic(errors.ErrUnsupported) }
func (*Stage) Publish(*File) (File, error)       { return File{}, errors.ErrUnsupported }
func (*Root) Stage(string, []byte, os.FileMode) (*Stage, error) {
	return nil, errors.ErrUnsupported
}
func (*Stage) PublishChecked(*File, func() error) (File, error) {
	return File{}, errors.ErrUnsupported
}
