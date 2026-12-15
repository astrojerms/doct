package server

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// A single local watch runs while anyone is listening. Notifications mean
// "refetch", so a slow subscriber only needs one pending invalidation.
type feed struct {
	mu      sync.Mutex
	clients map[chan struct{}]struct{}
	cancel  context.CancelFunc
}

func (f *feed) subscribe(path string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan struct{}, 1)
	if len(f.clients) == 0 {
		// Watch sends the first notification after establishing its baseline.
		ctx, cancel := context.WithCancel(context.Background())
		f.cancel = cancel
		f.clients = make(map[chan struct{}]struct{})
		go f.watch(ctx, path)
	} else {
		ch <- struct{}{}
	}
	f.clients[ch] = struct{}{}
	return ch
}

func (f *feed) unsubscribe(ch chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.clients, ch)
	if len(f.clients) == 0 {
		f.cancel()
	}
}

func (f *feed) watch(ctx context.Context, path string) {
	session.Watch(ctx, path, func() { f.notify(ctx, false) })
	// Invalidate even if the first read failed. End the streams so clients
	// reconnect and get a fresh baseline when the files become readable.
	f.notify(ctx, true)
}

func (f *feed) notify(ctx context.Context, final bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() != nil {
		return // A canceled watcher no longer owns the subscriber list.
	}
	for ch := range f.clients {
		select {
		case ch <- struct{}{}:
		default:
		}
		if final {
			close(ch)
		}
	}
	if final {
		clear(f.clients)
		f.cancel()
	}
}

func (s *site) events(w http.ResponseWriter, r *http.Request, p *principal) {
	var expiry <-chan time.Time
	if p.revoked != nil {
		timer := time.NewTimer(time.Until(p.expires))
		defer timer.Stop()
		expiry = timer.C
	}
	var recheck <-chan time.Time
	if s.access != nil {
		// Access can be revoked without a change to either watched file.
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		recheck = ticker.C
	}
	ch := s.feed.subscribe(s.path)
	defer s.feed.unsubscribe(ch)
	scope := p.reviewAccess().DocumentID
	started := false
	defer func() {
		// Before the first flush, a revoked subscription is still an
		// ordinary denied HTTP request, not a successful empty stream.
		if !started && r.Context().Err() == nil {
			p.denyDocument(w)
		}
	}()
	ctrl := http.NewResponseController(w)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-p.revoked:
			return
		case <-expiry:
			return
		case <-recheck:
			if !p.active() {
				return
			}
			continue
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-heartbeat.C:
			// A snapshot can see an edit that is reverted between polls.
			// Invalidate on heartbeats too so clients reconcile without another edit.
		}
		// Check the actual review before the first event (including on
		// reconnect) and every invalidation. Never publish even the fact of
		// a change to a different review. This also covers a failed watch.
		permitted := true
		if scope != "" {
			file, err := review.Load(s.path)
			permitted = err == nil && file.DocumentID == scope
		}
		if !permitted || !p.active() {
			return
		}
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			started = true
		}
		ctrl.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err := io.WriteString(w, "data: changed\n\n"); err != nil || ctrl.Flush() != nil {
			return
		}
	}
}
