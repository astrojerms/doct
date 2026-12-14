package review

import "testing"

func TestInboxAddressDomains(t *testing.T) {
	for _, body := range []string{
		`Contact <"Support @alice"@例え.テスト>`,
		`Contact <"Support @alice"@xn--r8jz45g.xn--zckzah>`,
		`"Support @alice"@bücher.example`,
		`"Support @alice"@उदाहरण.भारत`,
		`"Support @alice"@_internal`,
		`"Support @alice"@[IPv6:2001:db8::1]`,
		`Contact <help@例え.テスト>`,
		// A local part in angle brackets cannot close an earlier formatting run.
		`**@alice, contact <**@例え.テスト>`,
		`**@alice, contact <**@example.भारत>`,
	} {
		for _, suffix := range []string{"", " or (@alice)"} {
			threads := []Thread{{Status: "open", Messages: []Message{{Body: body + suffix}}}}
			want := 0
			if suffix != "" {
				want = 1
			}
			if got := len(Inbox(threads, "alice")); got != want {
				t.Errorf("message %q in alice inbox: got %d threads, want %d", body+suffix, got, want)
			}
		}
	}
}

func TestInboxAddressBoundaries(t *testing.T) {
	for _, body := range []string{
		`"Ask @alice" @例え.テスト`,
		`"Ask @alice"@!`,
		`"Ask @alice"@—`,
		`"Ask @alice"@[unfinished`,
		`"Support"@例え.テスト/@alice`,
	} {
		if !mentionsHandle(body, "alice") {
			t.Errorf("lost mention in %q", body)
		}
	}
	if ValidHandle("例え.テスト") || mentionsHandle("@alice例え", "alice") {
		t.Error("internationalized addresses must not broaden handle matching")
	}
}
