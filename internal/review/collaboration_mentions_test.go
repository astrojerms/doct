package review

import (
	"slices"
	"testing"
)

func TestInboxMentionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		body string
		want []string
	}{
		{"Please review, @alice/@bob", []string{"alice", "bob"}},
		{"@alice.dev+@bob&@sam.dev!", []string{"alice.dev", "bob", "sam.dev"}},
		{"(@sam.dev), [@bob] and **@alice**", []string{"sam.dev", "bob", "alice"}},
		{`"Support (US)"@example.com`, nil},
		{`"Support (East)"@sam.dev`, nil},
		{`"Support \"@alice\" (East)"@sam.dev; (@bob)`, []string{"bob"}},
		{`""@sam.dev and "@alice"`, []string{"alice"}},
		{`"Support (East)"@sam.dev and (@sam.dev)`, []string{"sam.dev"}},
		{"user+@alice user/@bob user!#$%&'*+/=?^`{|}~@sam.dev", nil},
		{"@alice/user+@bob", []string{"alice"}},
		{"@alice@bob", nil},
		{`"Support (East)"@sam.dev/@bob`, []string{"bob"}},
		{"@@alice @bobé ø@sam.dev @sam.dev-2 @Alice @alice_ @alice.dev.ops", nil},
	} {
		threads := []Thread{{Status: "open", Messages: []Message{{Body: tc.body}}}}
		for _, name := range []string{"alice", "alice.dev", "bob", "sam", "sam.dev", "example.com"} {
			if got := len(Inbox(threads, name)) != 0; got != slices.Contains(tc.want, name) {
				t.Errorf("message %q in %s inbox: got %t, want %t", tc.body, name, got, !got)
			}
		}
	}
}
