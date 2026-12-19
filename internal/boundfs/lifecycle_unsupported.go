//go:build !darwin && !linux

package boundfs

import "errors"

type DirStage struct{}

func (File) Fingerprint() string { panic(errors.ErrUnsupported) }

func (*Root) MatchPrivateEntries(string, ...string) (bool, error) {
	return false, errors.ErrUnsupported
}

func (*Root) CheckEntries(string, ...string) error        { return errors.ErrUnsupported }
func (*Root) StageDir(string, ...File) (*DirStage, error) { return nil, errors.ErrUnsupported }
func (*DirStage) Check() error                            { return errors.ErrUnsupported }
func (*DirStage) Publish(func() error) error              { return errors.ErrUnsupported }
func (*DirStage) Discard()                                { panic(errors.ErrUnsupported) }

func (*Root) UpdateDir(string, map[string][]byte, ...File) error { return errors.ErrUnsupported }
func (*Root) ReplaceEmptyDir(string, map[string][]byte) error    { return errors.ErrUnsupported }
