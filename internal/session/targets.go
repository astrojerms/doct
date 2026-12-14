package session

import (
	"errors"
	"net/url"

	"github.com/astrojerms/doct/internal/review"
)

// Control looks up a target in the displayed snapshot, including trash.
// Never refresh this guard on behalf of a pending action.
func (v View) Control(id string) (review.Control, bool) {
	for i := range v.Threads {
		for _, c := range v.Threads[i].Controls {
			if c.ID == id {
				return c, true
			}
		}
	}
	for _, c := range v.Trash {
		if c.ID == id {
			return c, true
		}
	}
	return review.Control{}, false
}

// MessageLink addresses a visible message by identity, not by its current
// text or placement. Local paths never become part of the portable fragment.
func (v View) MessageLink(target, id string) (string, error) {
	for i := range v.Threads {
		t := &v.Threads[i]
		for j := range t.Messages {
			m := &t.Messages[j]
			if m.ID != id || m.Deleted {
				continue
			}
			if v.DocumentID == "" || t.ID == "" || id == "" {
				return "", errors.New("incomplete message identity")
			}
			base := ""
			if Remote(target) {
				u, err := sessionURL(target)
				if err != nil {
					return "", err
				}
				u.Path = "/"
				base = u.String()
			}
			params := url.Values{"document": {v.DocumentID}, "thread": {t.ID}, "id": {id}}
			return base + "#message?" + params.Encode(), nil
		}
	}
	return "", errors.New("message not found or withdrawn")
}
