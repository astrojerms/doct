package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

func TestWatchLocalSnapshotDuringRewrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plan.md")
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write("stable")
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		var seen []string
		err := watchLocal(ctx, path, func(s localSnapshot, err error) {
			if err != nil {
				t.Fatal(err)
			}
			// The editor truncates after the poll, then restores the source
			// immediately after the view is built. No more writes follow.
			write("")
			v := s.view(ThreadFilter{}, review.Access{}, nil)
			seen = append(seen, v.Markdown)
			write("stable")
		}, 0)
		if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(seen, []string{"stable"}) {
			t.Fatalf("observed snapshots: %q, %v", seen, err)
		}
	})
}
