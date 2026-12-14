package session_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

func TestWatchConnectionReportsGapBeforeRetry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: connected\n\n")
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var states []string
	err := session.WatchConnection(ctx, server.URL, func() {
		states = append(states, "snapshot")
		if len(states) >= 3 {
			cancel()
		}
	}, func() { states = append(states, "disconnected") })
	if !errors.Is(err, context.Canceled) || !slices.Equal(states, []string{"snapshot", "disconnected", "snapshot"}) {
		t.Fatalf("watch reports %v, %v", states, err)
	}
}
