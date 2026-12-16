package server

import (
	"context"
	"errors"
	"fmt"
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
	clients map[chan struct{}]*principal
	cancel  context.CancelFunc
	done    chan struct{}
}

func (f *feed) subscribe(b binding) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan struct{}, 1)
	if len(f.clients) == 0 {
		// Watch sends the first notification after establishing its baseline.
		ctx, cancel := context.WithCancel(context.Background())
		f.cancel = cancel
		f.clients = make(map[chan struct{}]*principal)
		f.done = make(chan struct{})
		go f.watch(ctx, b.site, b.store, f.done)
	} else {
		ch <- struct{}{}
	}
	f.clients[ch] = b.user
	return ch
}

func (f *feed) unsubscribe(ch chan struct{}) {
	f.mu.Lock()
	delete(f.clients, ch)
	if len(f.clients) != 0 {
		f.mu.Unlock()
		return
	}
	f.cancel()
	done := f.done
	f.mu.Unlock()
	// A workspace can close its root as soon as the last handler exits.
	<-done
}

// A shared workspace poll is on behalf of at least one current subscriber
// bound to this ID. Each recipient must independently reauthorize before
// receiving even an invalidation.
func (f *feed) active(ctx context.Context) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() == nil {
		for _, p := range f.clients {
			if p.active() {
				return true
			}
		}
	}
	return false
}

func (f *feed) watch(ctx context.Context, s *site, store *review.Store, done chan struct{}) {
	defer close(done)
	changed := func() { f.notify(ctx, false) }
	if store == nil {
		session.WatchLocalReview(ctx, s.path, s.observeReview, changed)
		// Legacy single-file clients reconcile even a failed watch.
		changed()
	} else {
		access := review.Access{
			Role: "reader", DocumentID: store.DocumentID(),
			Active: func() bool { return f.active(ctx) },
			// Use the start of the failed poll, not the lifetime of the
			// subscription or the time its final notification is delivered.
			Observe: func(started time.Time, _ string, err error) {
				if err != nil && !errors.Is(err, session.ErrAccess) && !errors.Is(err, review.ErrBusy) {
					s.presence.lose(started, store.DocumentID())
				}
			},
		}
		session.WatchBound(ctx, store, access, changed)
	}
	f.notify(ctx, true)
}

func (f *feed) notify(ctx context.Context, final bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx.Err() != nil {
		return // A canceled watcher no longer owns the subscriber list.
	}
	for ch := range f.clients {
		if final {
			close(ch)
			continue
		}
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	if final {
		clear(f.clients)
		f.cancel()
	}
}

func (b binding) events(w http.ResponseWriter, r *http.Request) {
	s, p := b.site, b.user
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
	f := &s.feed
	event := "data: changed\n\n"
	if b.store != nil {
		// A busy watch waits for a validated baseline. Report contention
		// at connection time rather than making the first client wait for it.
		if err := b.check(); err != nil {
			b.denyDocument(w, err)
			return
		}
	}
	if s.project != nil {
		// Only configured stores reach this point, bounding the feed map by
		// the number of included documents, not requests or credentials.
		id := b.store.DocumentID()
		value, ok := s.feeds.Load(id)
		if !ok {
			value, _ = s.feeds.LoadOrStore(id, &feed{})
		}
		f = value.(*feed)
		event = fmt.Sprintf("data: {\"document_id\":%q,\"instance\":%q}\n\n", id, p.instance)
	}
	ch := f.subscribe(b)
	defer f.unsubscribe(ch)
	started := false
	var deliveryErr error
	defer func() {
		// Before the first flush, a revoked subscription is still an
		// ordinary denied HTTP request, not a successful empty stream.
		if !started && r.Context().Err() == nil {
			b.denyDocument(w, deliveryErr)
		}
	}()
	ctrl := http.NewResponseController(w)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	var retry <-chan time.Time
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
		case <-retry:
			retry = nil
		case <-heartbeat.C:
			// A snapshot can see an edit that is reverted between polls.
			// Invalidate on heartbeats too so clients reconcile without another edit.
		}
		// Check the actual review before the first event (including on
		// reconnect) and every invalidation. Never publish even the fact of
		// a change to a different review. This also covers a failed watch.
		deliveryErr = b.checkDelivery()
		if deliveryErr != nil {
			if started && errors.Is(deliveryErr, review.ErrBusy) {
				// Retain the pending invalidation even if the shared watch
				// sees no further edits. Revocation still interrupts the wait.
				if retry == nil {
					retry = time.After(250 * time.Millisecond)
				}
				continue
			}
			return
		}
		retry = nil
		if !started {
			w.Header().Set("Content-Type", "text/event-stream")
			started = true
		}
		ctrl.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := io.WriteString(w, event); err != nil || ctrl.Flush() != nil {
			return
		}
	}
}
