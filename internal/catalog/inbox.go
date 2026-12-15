package catalog

import (
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func (p *page) inbox(path string, v *session.View, name string) {
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.Hidden() || t.Status != "open" {
			continue
		}
		if reasons := inboxReasons(t, v.Revision, name); len(reasons) != 0 {
			p.discussion(path, v, t.ID, "", finder.Span{}.Snippet(t.Anchor.Quote), reasons)
			if p.HasMore {
				return
			}
		}
	}
}

// Keep the ordinary inbox's assignment and mention rules, but distinguish
// both reasons even on an assigned thread. Only workspace queries include
// outstanding requests. Responses always follow requests in a valid review.
func inboxReasons(t *session.Thread, revision, name string) []string {
	var reasons []string
	if t.Assignee == name {
		reasons = append(reasons, "assignment")
	}
	var pending map[string]bool
	mentioned := false
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.Deleted {
			continue
		}
		mentioned = mentioned || m.Mentions(name)
		if q := m.Request; q != nil && q.To == name && review.MatchesTarget(revision, t.Location, t.Anchor.Quote, q.Revision, q.Start, q.Quote) {
			if pending == nil {
				pending = make(map[string]bool)
			}
			pending[m.ID] = true
		}
		if m.Response != nil {
			delete(pending, m.Response.RequestID)
		}
	}
	if mentioned {
		reasons = append(reasons, "mention")
	}
	if len(pending) != 0 {
		reasons = append(reasons, "request")
	}
	return reasons
}
