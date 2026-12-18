package tui

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// Only the update loop touches this state. One worker owns the lease for
// its entire lifetime, including a join racing a leave or program exit.
type presenceState struct {
	stop         context.CancelFunc
	done         chan struct{}
	disconnected time.Time
	status       string
	list         []session.Participant

	open, confirm bool
	top           int
	lines         []string
}

type presenceMsg struct {
	done     chan struct{}
	started  time.Time
	status   string
	list     []session.Participant
	finished bool
	err      error
}

func (m *model) canParticipate() bool {
	return m.remote && m.view.Instance != "" && (m.view.Actor == nil || !m.view.Actor.Agent) &&
		(m.work == nil || m.bound != nil)
}

func (m *model) joinPresence() {
	// Never capture the model or keep a document snapshot alive for a timer.
	target, doc, name := m.target, m.bound, m.reviewer()
	v := session.View{Instance: m.view.Instance, DocumentID: m.view.DocumentID, Actor: m.view.Actor, Path: m.view.Path}
	m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
		if doc != nil {
			return doc.Presence(ctx, v, op, name, lease)
		}
		return session.Presence(ctx, target, v, op, name, lease)
	})
}

type presenceCall func(ctx context.Context, op, lease string) (session.PresenceResult, error)

func (p *presenceState) start(parent context.Context, send func(tea.Msg), call presenceCall) {
	ctx, stop := context.WithCancel(parent)
	done := make(chan struct{})
	*p = presenceState{stop: stop, done: done, open: true, status: "Joining…"}
	go func() {
		defer close(done)
		defer stop()
		publish := func(msg presenceMsg) {
			msg.done = done
			send(msg)
		}
		last := maintainPresence(ctx, call, publish, session.PresenceNow)
		last.finished = true
		publish(last)
	}()
}

// A request never overlaps its successor. Measure freshness conservatively
// from request start, not receipt; only renew an existing, unexpired lease.
func maintainPresence(ctx context.Context, call presenceCall, publish func(presenceMsg), clock func() session.PresenceTime) presenceMsg {
	const timeout = 3 * time.Second
	if ctx.Err() != nil {
		return presenceMsg{status: "Left presence"}
	}
	// If the user leaves mid-join, finish obtaining the lease so it can be
	// retired immediately. A lost join response must never cause a retry.
	started := clock().Now
	join, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	result, err := call(join, "join", "")
	cancel()
	if err != nil {
		status := "Join failed · try again"
		switch {
		case errors.Is(err, session.ErrPresenceFull):
			status = "Join failed · list full"
		case errors.Is(err, session.ErrPresenceInterrupted), errors.Is(err, context.DeadlineExceeded):
			status = "Join unconfirmed · wait a minute before retrying"
		}
		return presenceMsg{status: status, err: err}
	}
	lease := result.Lease
	expires := started.Add(session.PresenceTTL)
	for ctx.Err() == nil {
		if clock().Remaining(expires) <= 0 {
			return presenceMsg{status: "Presence ended"}
		}
		if err == nil {
			publish(presenceMsg{started: started, status: "Joined", list: result.Participants})
		} else {
			publish(presenceMsg{started: started, status: "Disconnected"})
		}
		select {
		case <-ctx.Done():
			continue
		case <-time.After(min(session.PresenceInterval, clock().Remaining(expires))):
		}
		now := clock()
		left := now.Remaining(expires)
		if left <= 0 {
			return presenceMsg{status: "Presence ended"}
		}
		if ctx.Err() != nil {
			break
		}
		started = now.Now
		refresh, cancel := context.WithTimeout(ctx, min(timeout, left))
		result, err = call(refresh, "refresh", lease)
		cancel()
		if ctx.Err() != nil {
			break
		}
		if err == nil {
			// A response buffered across suspend cannot revive an expired
			// lease, even if the renewal itself was sent just before sleep.
			if clock().Remaining(expires) <= 0 {
				return presenceMsg{status: "Presence ended"}
			}
			expires = started.Add(session.PresenceTTL)
		} else if !errors.Is(err, session.ErrPresenceInterrupted) && !errors.Is(err, context.DeadlineExceeded) {
			return presenceMsg{status: "Presence ended", err: err}
		}
	}
	leave, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if _, err := call(leave, "leave", lease); err != nil {
		return presenceMsg{status: "Leave unconfirmed · renewal stopped", err: err}
	}
	return presenceMsg{status: "Left presence"}
}

func (p *presenceState) disconnect() {
	if p.stop != nil {
		p.status, p.disconnected = "Disconnected", time.Now()
		p.list, p.lines = nil, nil
	}
}

// Retire consent on any change of reviewer, document or instance. Leave an
// open panel in place so queued keys cannot act on the replacement review.
func (p *presenceState) end() {
	if p.stop != nil {
		p.stop()
	}
	if p.open || p.done != nil {
		*p = presenceState{open: p.open, done: p.done, status: "Presence ended"}
	}
}

func (m *model) receivePresence(msg presenceMsg) tea.Cmd {
	p := &m.presence
	if p.done != msg.done {
		return nil
	}
	if m.bound != nil && (errors.Is(msg.err, session.ErrAccess) || errors.Is(msg.err, catalog.ErrUnavailable)) {
		return m.unavailable(msg.err)
	}
	if errors.Is(msg.err, session.ErrAccess) {
		return m.lockReview(session.ErrAccess)
	}
	if msg.finished {
		if p.stop == nil && p.status == "Presence ended" {
			msg.status = p.status
		}
		*p = presenceState{open: p.open, status: msg.status}
		if m.suspendReview(msg.err) {
			m.obsolete = m.loading
			return m.refresh()
		}
		if !p.open && m.notice == "" && m.draft == nil {
			m.notice = p.status
		}
		return nil
	}
	if p.stop == nil {
		return nil // Leave won over a queued result from this worker.
	}
	if session.PresenceNow().Remaining(msg.started.Add(session.PresenceTTL)) <= 0 {
		p.end()
		return nil
	}
	if !m.streaming || m.refreshErr != nil || msg.started.Before(p.disconnected) {
		p.disconnect()
		return nil
	}
	p.status = msg.status
	if !slices.Equal(p.list, msg.list) {
		p.list = msg.list
		if p.open {
			m.drawPresence()
		}
	}
	return nil
}
