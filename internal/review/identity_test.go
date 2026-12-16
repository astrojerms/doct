//go:build darwin || linux

package review

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestPresenceIdentityRequiresReadableBinding(t *testing.T) {
	c := newBoundCase(t, false)
	file := regionReview(t)
	file.DocumentID = c.DocumentID()
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.reviewPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	allow := func() bool { return true }
	if err := c.CheckPresence(func() bool { return false }); !errors.Is(err, ErrDenied) {
		t.Fatal("checked a binding without authority")
	}
	if id, err := PresenceID(c.doc.Path); err != nil || id != file.DocumentID {
		t.Fatalf("lost identity after an artifact moved: %q, %v", id, err)
	}
	if err := c.CheckPresence(allow); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.doc.Path, c.doc.Path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(c.doc.Path+".original", c.doc.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := PresenceID(c.doc.Path); err == nil || c.CheckPresence(allow) == nil {
		t.Fatal("followed a replacement source link")
	}
}
