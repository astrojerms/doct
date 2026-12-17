package session

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestPresentationReadHostActivity(t *testing.T) {
	req := reviewRequest()
	// Finish at cursor 2 still permits active work on submission 1.
	view := fmt.Sprintf(`{"path":"x.md","revision":%q,"markdown":"é\r\né","threads":[],"document_id":%q,"instance":%q,"presentation":{"review_id":%q,"title":"Title","author":"Author","cursor":2,"finished":true,"host":`, req.Revision, req.DocumentID, req.Instance, req.ReviewID)
	decode := func(host string) (*HostActivity, error) {
		var v View
		if err := json.Unmarshal([]byte(view+host+`}}`), &openDocument{out: &v}); err != nil {
			return nil, err
		}
		return v.Presentation.Host, nil
	}
	for raw, want := range map[string]HostActivity{
		`{"phase":"disconnected"}`:          {Phase: "disconnected"},
		`{"phase":"waiting","cursor":0}`:    {Phase: "waiting"},
		`{"phase":"reviewing","cursor":1}`:  {Phase: "reviewing", Cursor: 1},
		`{"phase":"responding","cursor":1}`: {Phase: "responding", Cursor: 1},
	} {
		if h, err := decode(raw); err != nil || h == nil || *h != want {
			t.Errorf("%s: %+v, %v", raw, h, err)
		}
	}
	for _, raw := range []string{
		`null`, `{}`, `{"phase":"disconnected","cursor":0}`, `{"phase":"waiting"}`,
		`{"phase":"reviewing","cursor":0}`, `{"phase":"responding","cursor":2}`,
		`{"phase":"finished","cursor":1}`, `{"phase":"waiting","cursor":-1}`,
		`{"phase":"waiting","cursor":3}`, `{"phase":"waiting","cursor":0,"beat":1}`,
		`{"phase":"waiting","cursor":1},"host":null`,
	} {
		if h, err := decode(raw); err == nil {
			t.Errorf("accepted invalid host %s as %+v", raw, h)
		}
	}
}
