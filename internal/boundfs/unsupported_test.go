//go:build !darwin && !linux

package boundfs

import (
	"errors"
	"testing"
)

func TestNoPathBasedFallback(t *testing.T) {
	if r, err := Open(t.TempDir()); r != nil || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("workspace open without filesystem protections: %v", err)
	}
}
