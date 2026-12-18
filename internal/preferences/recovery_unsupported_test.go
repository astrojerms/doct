//go:build !darwin && !linux

package preferences

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewRecoveryUnsupported(t *testing.T) {
	config := filepath.Dir(configPath(t))
	if r, code, err := ProtectReview("review", "document", "Jo"); !errors.Is(err, errors.ErrUnsupported) || r != nil || code != "" {
		t.Fatal("offered enrollment without private storage support")
	}
	if r, data, err := UnlockReview("review", "document", "Jo", strings.Repeat("A", 43)); !errors.Is(err, errors.ErrUnsupported) || r != nil || data != nil {
		t.Fatal("offered recovery without private storage support")
	}
	if r, code, err := ProtectPass("document", "", "Jo"); !errors.Is(err, errors.ErrUnsupported) || r != nil || code != "" {
		t.Fatal("offered a saved comparison pass without private storage support")
	}
	if r, data, err := UnlockPass("document", "", "Jo", strings.Repeat("A", 43)); !errors.Is(err, errors.ErrUnsupported) || r != nil || data != nil {
		t.Fatal("offered pass restore without private storage support")
	}
	if _, err := os.Stat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created storage on an unsupported platform")
	}
}
