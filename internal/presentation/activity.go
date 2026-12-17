package presentation

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"time"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
)

// Activity belongs to one listener, not the registration. Watch is the sole
// writer; requests see an immutable sample, never the private heartbeat.
type Activity struct {
	root    *boundfs.Root
	current atomic.Pointer[hostSample]
}

type hostSample struct {
	host    session.HostActivity
	expires time.Time
}

type heartbeat struct {
	ReviewID   string `json:"review_id"`
	DocumentID string `json:"document_id"`
	Instance   string `json:"instance"`
	Phase      string `json:"phase"`
	Cursor     int    `json:"cursor"`
	Beat       int64  `json:"beat"`
}

var errActivityDir = errors.New("--host-activity requires a private directory owned by this user (mode 0700, no links)")

// OpenActivity pins the operator's directory before admitting the input.
func OpenActivity(dir string) (*Activity, error) {
	root, err := boundfs.Open(dir)
	if err != nil {
		return nil, errActivityDir
	}
	a := &Activity{root: root}
	if err := a.Check(); err != nil {
		root.Close()
		return nil, err
	}
	return a, nil
}

func (a *Activity) Close() error { return a.root.Close() }

// Check revalidates both the pinned path and its mutable permissions.
func (a *Activity) Check() error {
	dir, _, err := a.root.OpenDir(".")
	if err != nil {
		return errActivityDir
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !owned(info) || info.Mode() != os.ModeDir|0700 {
		return errActivityDir
	}
	return nil
}

func (a *Activity) read(l *Lease, instance string) heartbeat {
	name := l.ReviewID + ".json"
	file, err := a.root.Read(name, 4096)
	if boundfs.Replaced(err, name) {
		// A worker may have published a replacement during the read.
		file, err = a.root.Read(name, 4096)
	}
	if err != nil || !owned(file.Info) || file.Info.Mode() != 0600 || a.Check() != nil {
		return heartbeat{}
	}
	h := heartbeat{Cursor: -1} // Zero is meaningful; omission isn't.
	if strictjson.Decode(file.Data, &h, nil) != nil || h.ReviewID != l.ReviewID ||
		h.DocumentID != l.DocumentID || h.Instance != instance || h.Beat <= 0 {
		return heartbeat{}
	}
	return h
}

// Watch observes beats even without subscribers. Otherwise a first visit
// could make an abandoned file look fresh. Never use timestamps for renewal.
func (a *Activity) Watch(ctx context.Context, l *Lease, instance string, changed func()) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	defer a.current.Store(nil)
	var last int64
	var prev *hostSample
	for ctx.Err() == nil {
		h := a.read(l, instance)
		now := time.Now()
		host := session.HostActivity{Phase: h.Phase, Cursor: h.Cursor}
		var next *hostSample
		switch {
		case h.Beat > last:
			// Consume even an impossible position. A later submission must
			// not retroactively turn it into evidence of pickup.
			last = h.Beat
			if validPosition(l, host, prev) {
				next = &hostSample{host: host, expires: now.Add(8 * time.Second)}
			}
		case h.Beat == last && prev != nil && host == prev.host && now.Before(prev.expires):
			next = prev
		}
		if next != prev {
			a.current.Store(next)
			if prev == nil || next == nil || next.host != prev.host || !now.Before(prev.expires) {
				changed()
			}
			prev = next
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Check new positions at pickup, not on every renewal of a known submission.
// Project independently checks the actual delivery state of each snapshot.
func validPosition(l *Lease, h session.HostActivity, prev *hostSample) bool {
	if !h.ValidFor(review.MaxSharedRecords, false) {
		return false
	}
	if h.Cursor == 0 || prev != nil && h.Cursor == prev.host.Cursor {
		return true
	}
	_, file, err := l.Store.Read(nil)
	return err == nil && h.ValidFor(file.DeliveryState(l.ReviewID))
}

// Project adds only the current public evidence to a fresh snapshot. Check
// expiry here too: a read can arrive before the next poll or during a save.
func (a *Activity) Project(p *session.Presentation) {
	if a == nil {
		return
	}
	s := a.current.Load()
	if s == nil || !time.Now().Before(s.expires) || !s.host.ValidFor(p.Cursor, p.Finished) {
		p.Host = &session.HostActivity{Phase: "disconnected"}
		return
	}
	p.Host = &s.host
}
