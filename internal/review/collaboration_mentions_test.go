package review

import (
	"fmt"
	"slices"
	"strings"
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
		{`Ask about the 6" pipe at "Support (East)"@sam.dev`, nil},
		{`Ask about the 6" pipe at "Support (East)"@sam.dev and (@sam.dev)`, []string{"sam.dev"}},
		{`For the 5" screen, email "Support (East)"@sam.dev`, nil},
		{`For the 5" screen, ask "@sam"`, []string{"sam"}},
		{`For the 5" screen, email <"Support \"@alice\" (East)"@sam.dev> or ask "@bob"`, []string{"bob"}},
		{`"Ask @sam!" then "@alice" or "@bob"`, []string{"sam", "alice", "bob"}},
		{`Say "yes," then "ask @alice," then "@bob"`, []string{"alice", "bob"}},
		{`Email:me@sam.dev,"@alice"@example.com or **"Team"@bob**`, nil},
		{`|Contact|"Support @alice"@sam.dev|`, nil},
		{`|Contact|"Support @alice"@sam.dev| (@alice)`, []string{"alice"}},
		{`Contact—"Support @alice"@sam.dev`, nil},
		{`連絡先：「"Support \"@alice\" (East)"@sam.dev」 or "@bob"`, []string{"bob"}},
		{`__"Support @alice"@sam.dev__ or (@bob)`, []string{"bob"}},
		{`Contact→" Support @alice"@sam.dev, then "@alice"`, []string{"alice"}},
		{`|Contact|"@alice"| and **"ask @sam!"**—"@bob"`, []string{"alice", "sam", "bob"}},
		{`"ask @alice!", then "@bob"`, []string{"alice", "bob"}},
		{`She wrote \"ask @alice\"—"@bob"`, []string{"alice", "bob"}},
		{`Contact \\"Support @alice"@sam.dev`, nil},
		{`"unfinished` + "\n" + `|"@alice"@sam.dev|`, nil},
		{`She wrote \"see @alice\" and "@sam"`, []string{"alice", "sam"}},
		{`"@alice\\"@sam.dev, "@bob"`, []string{"bob"}},
		{`Contact <+@sam.dev> or <*@sam.dev>`, nil},
		{`+@sam.dev *@alice !#$%&@bob`, nil},
		{`Name <first.last+label@sam.dev> or user+tag@bob, then (@alice)`, []string{"alice"}},
		{`*@alice* and **@sam.dev** or '@bob'`, []string{"alice", "sam.dev", "bob"}},
		{`Contact <*@sam.dev>, then (@sam.dev) and @alice/@bob`, []string{"sam.dev", "alice", "bob"}},
		{"user+@alice user/@bob user!#$%&'*+/=?^`{|}~@sam.dev", nil},
		{"@alice/user+@bob", []string{"alice"}},
		{"@alice@bob", nil},
		{`"Support (East)"@sam.dev/@bob`, []string{"bob"}},
		{"@@alice @bobé ø@sam.dev @sam.dev-2 @Alice @alice_ @alice.dev.ops", nil},
	} {
		threads := []Thread{{Status: "open", Messages: []Message{{Body: tc.body}}}}
		for _, name := range []string{"alice", "alice.dev", "bob", "sam", "sam.dev", "example.com"} {
			want := 0
			if slices.Contains(tc.want, name) {
				want = 1
			}
			if got := len(Inbox(threads, name)); got != want {
				t.Errorf("message %q in %s inbox: got %d threads, want %d", tc.body, name, got, want)
			}
		}
	}
}

func TestInboxEscapedQuotes(t *testing.T) {
	run := strings.Repeat(`\"`, 1<<15)
	for _, tc := range []struct {
		suffix string
		want   bool
	}{
		{"", false},
		{` "@sam"`, true},
		{` "Support \"@sam\""@sam.dev`, false},
	} {
		if got := mentionsHandle(run+tc.suffix, "sam"); got != tc.want {
			t.Errorf("escaped quotes followed by %q: got %t, want %t", tc.suffix, got, tc.want)
		}
	}
}

func BenchmarkInboxEscapedQuotes(b *testing.B) {
	for _, size := range []int{256, 512, 1024} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			body := strings.Repeat(`\"`, size) + " @sam"
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				if !mentionsHandle(body, "sam") {
					b.Fatal("lost mention after escaped quotes")
				}
			}
		})
	}
}
