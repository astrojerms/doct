//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package review

import (
	"bytes"
	"errors"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
)

func TestReattachRequiresUnbrokenPlacementHistory(t *testing.T) {
	base := managementFixture(t)
	mergeAction(t, &base, "edit", base.Threads[0].Messages[0].ID, "corrected")
	forged := mergeSnapshot(t, base)
	th := &forged.Threads[0]
	th.Anchor = modelSelection(t, "unrecorded change")
	mergeBothWays(t, base, forged, forged, true)

	// A chain starting at the rewritten anchor looks locally valid, even
	// after a deletion hides the thread. It still cannot extend this base.
	if err := forged.Reattach(th, base.Threads[0].Anchor); err != nil {
		t.Fatal(err)
	}
	mergeBothWays(t, base, forged, forged, true)
	mergeAction(t, &forged, "delete-thread", th.ID, "")
	mergeBothWays(t, base, forged, forged, true)
}

func TestReattachRejectsStaleDeletionAfterRoundTrip(t *testing.T) {
	for _, initial := range []string{"v1", "ownership only", "message history only"} {
		t.Run(initial, func(t *testing.T) {
			doc := storeDocument(t)
			selectQuote := func(quote string) anchor.Anchor {
				a, err := anchor.Select(doc.Markdown, doc.Revision(), quote, nil)
				if err != nil {
					t.Fatal(err)
				}
				return a
			}
			a, b := selectQuote("ca"), selectQuote("fé")
			var old Control
			if err := Update(doc, func(f *File) error {
				th, err := f.Add(a, "Ada", "original")
				if err != nil {
					return err
				}
				switch initial {
				case "ownership only":
					f.Stamp(th, Access{Role: "commenter", Name: "Ada", Key: []byte("authority")})
				case "message history only":
					localChange(t, f, "edit", f.Controls(th, Access{})[1], "corrected")
				}
				old = f.Controls(th, Access{})[0]
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, choice := range []anchor.Anchor{b, a} {
				if err := Update(doc, func(f *File) error { return f.Reattach(&f.Threads[0], choice) }); err != nil {
					t.Fatal(err)
				}
			}
			name := doc.Path + sidecarSuffix
			before := storeBytes(t, name)
			err := Update(doc, func(f *File) error {
				_, err := f.Manage("delete-thread", old.ID, old.Guard, "", "", Access{})
				return err
			})
			if !errors.Is(err, ErrStale) {
				t.Fatalf("deletion confirmed before reattaching away and back: %v", err)
			}
			if !bytes.Equal(storeBytes(t, name), before) || !bytes.Equal(storeBytes(t, doc.Path), doc.Markdown) {
				t.Fatal("stale deletion changed review or source")
			}
		})
	}
}
