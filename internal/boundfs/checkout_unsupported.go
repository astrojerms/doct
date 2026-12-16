//go:build !darwin && !linux

package boundfs

import "errors"

func (*Root) StageCheckout(string, map[string][]byte, string, []byte) (*DirStage, error) {
	return nil, errors.ErrUnsupported
}
