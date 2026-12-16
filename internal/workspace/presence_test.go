package workspace_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/session"
)

func TestPresenceRequiresInspectedWorkspaceBinding(t *testing.T) {
	var reads, posts atomic.Int32
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/d/A/api/document":
			reads.Add(1)
			io.WriteString(w, snapshot)
		case "/d/A/api/presence":
			var req session.PresenceRequest
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil || req.Op != "join" || req.DocumentID == nil || *req.DocumentID != "A" || req.Instance != "live" {
				t.Error("presence lost the selected workspace document")
			}
			switch posts.Add(1) {
			case 1:
				w.WriteHeader(http.StatusNotFound)
			case 2:
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				json.NewEncoder(w).Encode(session.PresenceResult{Instance: "live", DocumentID: "A", Lease: strings.Repeat("c", 64), Participants: []session.Participant{{Name: "Jo", Self: true}}})
			default:
				t.Error("unexpected presence retry")
			}
		default:
			t.Error("used a different document or global request")
		}
	})
	ctx := t.Context()
	a, b := bind(t, c, "A"), bind(t, c, "B")
	var v session.View
	if err := json.Unmarshal([]byte(snapshot), &v); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Presence(ctx, v, "join", "Jo", ""); !errors.Is(err, session.ErrStale) {
		t.Errorf("uninspected identity: %v", err)
	}
	v, err := a.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Presence(ctx, v, "join", "Jo", ""); !errors.Is(err, session.ErrStale) {
		t.Errorf("wrong document: %v", err)
	}
	other := v
	other.Instance = "replacement"
	if _, err := a.Presence(ctx, other, "join", "Jo", ""); !errors.Is(err, session.ErrStale) {
		t.Errorf("replaced listener: %v", err)
	}
	if _, err := a.Presence(ctx, v, "join", "Jo", ""); !errors.Is(err, catalog.ErrUnavailable) {
		t.Errorf("missing document: %v", err)
	}
	r, err := a.Presence(ctx, v, "join", "Jo", "")
	if err != nil || len(r.Participants) != 1 || r.Participants[0].Name != "Jo" || reads.Load() != 1 || posts.Load() != 2 {
		t.Errorf("presence retargeted, reread source or lost login after document loss: %v", err)
	}
}

func TestPresenceRejectsLateWorkspaceSuccess(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/d/A/api/document":
			io.WriteString(w, snapshot)
		case "/d/A/api/presence":
			close(started)
			<-release
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(session.PresenceResult{Instance: "live", DocumentID: "A", Lease: strings.Repeat("c", 64), Participants: []session.Participant{{Name: "Jo", Self: true}}})
		default:
			t.Error("unexpected request")
		}
	})
	d := bind(t, c, "A")
	v, err := d.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		r, err := d.Presence(t.Context(), v, "join", "Jo", "")
		if r.Lease != "" || r.Participants != nil {
			t.Error("late response disclosed presence after close")
		}
		done <- err
	}()
	select {
	case <-started:
		c.Close()
		close(release)
	case err := <-done:
		t.Fatalf("presence returned before posting: %v", err)
	}
	if err := <-done; !errors.Is(err, session.ErrAccess) {
		t.Errorf("late response: %v", err)
	}
}
