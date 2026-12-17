//go:build !darwin && !linux

package setup

import "errors"

func checkParents(string, bool) error { return errors.ErrUnsupported }
