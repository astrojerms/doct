//go:build linux || darwin

package insight_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

func TestBoundCursorAndDiscussionCatchUp(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const label = "plan/notes.md"
	path := filepath.Join(root, label)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := session.LocalApply(path, session.Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	if err := project.Init(root, []string{label}); err != nil {
		t.Fatal(err)
	}
	client, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	doc, err := client.Bind(created.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	before, err := insight.ChangesBound(ctx, doc, "")
	if err != nil {
		t.Fatal(err)
	}
	// The content hash and all section and discussion records are identical.
	for _, id := range []string{"another", ""} {
		other := view("unchanged")
		other.DocumentID = id
		since := changes(t, other, "").Cursor
		if _, err := insight.ChangesBound(ctx, doc, since); err == nil {
			t.Fatalf("accepted a cursor for %q", id)
		}
		err := insight.WatchBound(ctx, doc, since, func(d insight.Delta) error {
			t.Fatalf("wrong baseline emitted a delta: %+v", d)
			return nil
		})
		if err == nil || ctx.Err() != nil {
			t.Fatalf("watch did not reject cursor for %q: %v", id, err)
		}
	}
	posted, err := doc.Apply(ctx, session.View{}, session.Action{Op: "comment", Quote: "unchanged", Body: "check", Author: "sam"})
	if err != nil {
		t.Fatal(err)
	}
	want, err := insight.ChangesBound(ctx, doc, before.Cursor)
	if err != nil || want.Path != label || want.DocumentID != created.DocumentID || want.Revision != before.Revision || len(want.Sections) != 0 || len(want.Threads) != 1 || want.Threads[0].ID != posted.Thread.ID {
		t.Fatalf("wrong discussion delta: %+v, %v", want, err)
	}
	stop := errors.New("done")
	err = insight.WatchBound(ctx, doc, before.Cursor, func(d insight.Delta) error {
		if !reflect.DeepEqual(d, want) {
			t.Fatalf("watch and changes disagree: %+v, %+v", d, want)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatalf("watch did not catch up: %v", err)
	}
	after, err := insight.ChangesBound(ctx, doc, want.Cursor)
	if err != nil || after.Cursor != want.Cursor || len(after.Threads) != 0 || len(after.Sections) != 0 {
		t.Fatalf("replayed a delivered change: %+v, %v", after, err)
	}
}
