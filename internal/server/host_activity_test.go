//go:build darwin || linux

package server

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	registry "github.com/astrojerms/doct/internal/presentation"
)

func TestHostActivitySnapshotsAndInvalidations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := presentationSite(t, nil)
		lease := presentationLease(t, s)
		s.presentation.meta.ReviewID = lease.ReviewID
		snapshots := func(want string) {
			t.Helper()
			var article string
			for _, kind := range []string{"rendered", "source", "reuse"} {
				r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
				switch kind {
				case "source":
					r.Header.Set("Doct-View", "source")
				case "reuse":
					r.Header.Set("Doct-Article", article)
				}
				w := request(t, s, r, 200)
				if kind == "rendered" {
					article = w.Header().Get("Doct-Article")
				}
				var v struct {
					HTML         string `json:"html"`
					Presentation struct {
						Host json.RawMessage `json:"host"`
					} `json:"presentation"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || string(v.Presentation.Host) != want || (kind == "rendered") != (v.HTML != "") {
					t.Fatalf("%s: want %s; got %s, %v", kind, want, w.Body, err)
				}
			}
		}
		snapshots("") // Manual launch.
		dir := filepath.Join(filepath.Dir(s.path), "worker")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		a, err := registry.OpenActivity(dir)
		if err != nil {
			t.Fatal(err)
		}
		s.presentation.activity = a
		before := sidecar(t, s)
		done := make(chan struct{})
		go func() {
			defer close(done)
			ctx := t.Context()
			a.Watch(ctx, lease, s.instance, func() { s.feed.notify(ctx, false) })
		}()
		t.Cleanup(func() { <-done; a.Close() })
		events := observePresentation(t, s)
		beat := func(n int, phase string, cursor int) {
			t.Helper()
			data := fmt.Sprintf(`{"review_id":%q,"document_id":%q,"instance":%q,"phase":%q,"cursor":%d,"beat":%d}`, lease.ReviewID, lease.DocumentID, s.instance, phase, cursor, n)
			tmp := filepath.Join(dir, "next")
			if err := os.WriteFile(tmp, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tmp, filepath.Join(dir, lease.ReviewID+".json")); err != nil {
				t.Fatal(err)
			}
		}
		quiet := func(d time.Duration) {
			t.Helper()
			// A timer and a watch tick can wake together. Finish both
			// polls and any resulting flush before the next publication.
			time.Sleep(d)
			synctest.Wait()
			select {
			case frame := <-events:
				t.Fatalf("unexpected refresh: %q", frame)
			default:
			}
		}
		changed := func() {
			t.Helper()
			expectPresentationChange(t, events)
			quiet(0)
		}
		const disconnected = `{"phase":"disconnected"}`
		const waiting = `{"phase":"waiting","cursor":0}`
		quiet(0)
		snapshots(disconnected)
		beat(1, "waiting", 0)
		changed()
		snapshots(waiting)
		quiet(2 * time.Second)
		beat(2, "waiting", 0)
		quiet(4 * time.Second)
		beat(2, "waiting", 0) // Replacing the file cannot renew the same beat.
		quiet(4*time.Second - time.Nanosecond)
		snapshots(waiting)
		changed()
		snapshots(disconnected)
		beat(1, "waiting", 0)
		quiet(500 * time.Millisecond)
		beat(3, "reviewing", 1) // No such submission yet.
		quiet(500 * time.Millisecond)
		snapshots(disconnected)
		if sidecar(t, s) != before || len(s.presence.rooms) != 0 {
			t.Fatal("activity changed discussion, deliveries or presence")
		}
		submitBatch(t, s, batchFor(getView(t, s)), 200)
		changed()
		snapshots(disconnected) // No retroactive pickup.
		beat(4, "waiting", 0)
		changed()
		snapshots(waiting)
		beat(5, "reviewing", 1)
		changed()
		snapshots(`{"phase":"reviewing","cursor":1}`)
		beat(6, "responding", 1)
		changed()
		finish := batchFor(getView(t, s))
		finish.Finish, finish.Comments, finish.Note = true, nil, ""
		submitBatch(t, s, finish, 200)
		changed()
		snapshots(`{"phase":"responding","cursor":1}`)
		beat(7, "reviewing", 2) // Finish isn't another submission.
		changed()
		snapshots(disconnected)
		if p := getView(t, s).Presentation; !p.Finished || p.Cursor != 2 {
			t.Fatal("activity overrode durable finish")
		}
	})
}
