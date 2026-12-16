//go:build darwin || linux

package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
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
	var local, bound PresenceIdentity
	allow := func() bool { return true }
	if err := bound.CheckPresence(c.Store, func() bool { return false }); !errors.Is(err, ErrDenied) {
		t.Fatal("checked a binding without authority")
	}
	if id, err := local.PresenceID(c.doc.Path); err != nil || id != file.DocumentID {
		t.Fatalf("lost identity after an artifact moved: %q, %v", id, err)
	}
	if err := bound.CheckPresence(c.Store, allow); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.doc.Path, c.doc.Path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(c.doc.Path+".original", c.doc.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := local.PresenceID(c.doc.Path); err == nil || bound.CheckPresence(c.Store, allow) == nil {
		t.Fatal("followed a replacement source link")
	}
}

func TestPresenceRechecksChangedIdentity(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprintf("rename=%t", replace), func(t *testing.T) {
			c := newBoundCase(t, false)
			var local, bound PresenceIdentity
			allow := func() bool { return true }
			// Even a late, escaped ID must be bound to the current file,
			// not just its length and mtime.
			data := func(id string) []byte {
				return []byte(fmt.Sprintf(`{"threads":[], "version":1,%s"document\u005fid":%q}`, strings.Repeat(" ", 8192), id))
			}
			if err := os.WriteFile(c.reviewPath, data(c.DocumentID()), 0600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(c.reviewPath)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if id, err := local.PresenceID(c.doc.Path); err != nil || id != c.DocumentID() {
					t.Fatalf("original identity: %q, %v", id, err)
				}
				if err := bound.CheckPresence(c.Store, allow); err != nil {
					t.Fatal(err)
				}
			}
			other := strings.Repeat("!", len(c.DocumentID()))
			name := c.reviewPath
			if replace {
				name += ".new"
			}
			if err := os.WriteFile(name, data(other), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			if replace {
				if err := os.Rename(name, c.reviewPath); err != nil {
					t.Fatal(err)
				}
			}
			if id, err := local.PresenceID(c.doc.Path); err != nil || id != other {
				t.Fatalf("replacement identity: %q, %v", id, err)
			}
			if err := bound.CheckPresence(c.Store, allow); !errors.Is(err, errWrongReview) {
				t.Fatalf("bound replacement: %v", err)
			}
		})
	}
}

func TestPresenceReopensSidecar(t *testing.T) {
	c := newBoundCase(t, false)
	var local, bound PresenceIdentity
	allow := func() bool { return true }
	if _, err := local.PresenceID(c.doc.Path); err != nil {
		t.Fatal(err)
	}
	if err := bound.CheckPresence(c.Store, allow); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(c.reviewPath, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(c.reviewPath); err == nil {
		f.Close()
		t.Skip("process can read mode 000 files")
	}
	if _, err := local.PresenceID(c.doc.Path); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unreadable local sidecar: %v", err)
	}
	if err := bound.CheckPresence(c.Store, allow); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unreadable bound sidecar: %v", err)
	}
}

func TestPresenceRechecksBoundAccessAndLocation(t *testing.T) {
	c := newBoundCase(t, true)
	var bound PresenceIdentity
	allow := func() bool { return true }
	if err := bound.CheckPresence(c.Store, allow); err != nil {
		t.Fatal(err)
	}
	if err := bound.CheckPresence(c.Store, func() bool { return false }); !errors.Is(err, ErrDenied) {
		t.Fatal("cached identity authorized another request")
	}
	if err := os.WriteFile(c.doc.Path+sidecarSuffix, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := bound.CheckPresence(c.Store, allow); !errors.Is(err, os.ErrExist) {
		t.Fatalf("ignored competing storage location: %v", err)
	}
}
