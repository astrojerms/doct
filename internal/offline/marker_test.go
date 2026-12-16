//go:build darwin || linux

package offline

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
)

func TestMarkerBindsEndpointAndOperation(t *testing.T) {
	work, hub := pairFixture(t), pairFixture(t)
	id := strings.Repeat("a", 64)
	pairMust(t, withPairs(work, hub, false, func(w, h *pair) error {
		created, err := createMarker(w, id)
		pairMust(t, err)
		if created.Info.Mode() != 0600 || bytes.Contains(created.Data, []byte(w.Path)) || !errors.Is(w.uninterrupted(), ErrPending) {
			t.Fatal("work marker is not a private, opaque sync interlock")
		}
		if _, err := createMarker(w, id); err == nil {
			t.Fatal("replaced a marker even for the same operation")
		}
		if _, err := readMarker(w, strings.Repeat("b", 64)); err == nil {
			t.Fatal("adopted another operation's marker")
		}
		other := review.JournalPath(h.Path, "", false)
		pairMust(t, os.WriteFile(other, created.Data, 0600))
		if _, err := readMarker(h, id); err == nil {
			t.Fatal("adopted a marker copied to the other endpoint")
		}
		pairMust(t, os.Remove(other))
		pairMust(t, created.Check())
		resumed, err := readMarker(w, id)
		pairMust(t, err)
		if resumed == nil || !os.SameFile(created.Info, resumed.Info) {
			t.Fatal("lost the original marker")
		}
		pairMust(t, resumed.Remove())
		return nil
	}))
}

func TestMarkerPreservesForeignEvidence(t *testing.T) {
	id := strings.Repeat("c", 64)
	for _, kind := range []string{"acceptance", "truncated", "extra bytes", "noncanonical", "public", "hard link", "substituted"} {
		t.Run(kind, func(t *testing.T) {
			path := pairFixture(t)
			pairMust(t, withHub(path, func(p *pair) error {
				name := review.JournalPath(path, "", false)
				created, err := createMarker(p, id)
				pairMust(t, err)
				data := bytes.Clone(created.Data)
				switch kind {
				case "acceptance":
					data = []byte(`{"suggestion_id":"interrupted"}`)
				case "truncated":
					data = data[:len(data)-1]
				case "extra bytes":
					data = append(data, '\n')
				case "noncanonical":
					data[len(data)-1] = 'A'
				case "public":
					pairMust(t, os.Chmod(name, 0644))
				case "hard link":
					pairMust(t, os.Link(name, name+".alias"))
				case "substituted":
					pairMust(t, os.WriteFile(name+".new", data, 0600))
					pairMust(t, os.Rename(name+".new", name))
				}
				if !bytes.Equal(created.Data, data) {
					pairMust(t, os.WriteFile(name, data, 0600))
					if err := p.uninterrupted(); err == nil || errors.Is(err, ErrPending) {
						t.Fatalf("misclassified foreign evidence: %v", err)
					}
				}
				if kind != "substituted" {
					if _, err := readMarker(p, id); err == nil {
						t.Fatal("adopted suspect recovery evidence")
					}
				}
				if _, err := createMarker(p, id); err == nil || created.Remove() == nil {
					t.Fatal("overwrote or removed a changed marker")
				}
				got, err := os.ReadFile(name)
				pairMust(t, err)
				if !bytes.Equal(got, data) {
					t.Fatal("foreign marker changed")
				}
				return os.Remove(name)
			}))
		})
	}
}
