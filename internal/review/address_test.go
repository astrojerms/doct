package review

import (
	"strings"
	"testing"
)

func TestInboxInternationalMailboxes(t *testing.T) {
	for _, local := range []string{
		"sales\U0001f4e7", "\U0001f4e7", "東京.営業€", "é_+∑", "a\u200d", "∆*",
	} {
		address := local + "@sam.dev"
		for _, body := range []string{"Contact " + address, "Contact <" + address + ">"} {
			if mentionsHandle(body, "sam.dev") || !mentionsHandle(body+" (@sam.dev)", "sam.dev") {
				t.Errorf("failed to distinguish %q from a separate mention", body)
			}
		}
	}
	for _, body := range []string{
		"Contact *@sam.dev or sales\U0001f4e7*@example.com",
		"Contact sales\U0001f4e7@[tag:@sam.dev]",
		"@alice/sales\U0001f4e7@sam.dev",
	} {
		if mentionsHandle(body, "sam.dev") {
			t.Errorf("address routed to sam.dev: %q", body)
		}
	}
}

func TestInboxBracketedDomains(t *testing.T) {
	for _, local := range []string{"*", "**", "~", "`", "'", "**~`'", "+", "!", "€", "9", "_"} {
		address := local + "@[tag:@sam.dev]"
		for _, body := range []string{
			"Contact " + address,
			"Contact <" + address + ">",
			"Contact first@example.com/" + address,
			"Contact *@sam.dev or " + address,
		} {
			if mentionsHandle(body, "sam.dev") {
				t.Errorf("address routed to sam.dev: %q", body)
			}
			if !mentionsHandle(body+" (@sam.dev)", "sam.dev") {
				t.Errorf("lost mention after %q", body)
			}
		}
	}
	for _, body := range []string{"Contact *@[tag:@sam.dev", "Ask *@sam.dev*", "@alice/@sam.dev"} {
		if !mentionsHandle(body, "sam.dev") {
			t.Errorf("lost mention in %q", body)
		}
	}
}

func TestInboxInternationalProse(t *testing.T) {
	for _, body := range []string{
		"Ask\u00a0@sam.dev", "Ask\u3000@sam.dev", "Ask—@sam.dev", "連絡先：「@sam.dev」",
		"@alice→@sam.dev", "@alice、@sam.dev", "Ask—**@sam.dev**", "€ @sam.dev",
		strings.Repeat("sales∑@sam.dev ", 1<<12) + "(@sam.dev)",
	} {
		if !mentionsHandle(body, "sam.dev") {
			t.Errorf("lost mention in %.100q", body)
		}
	}
}

func TestInboxAngleMailboxes(t *testing.T) {
	for _, body := range []string{
		"Contact <\U0001f4e7@sam.dev>",
		`Contact *@sam.dev or <sales_ops*@example.com>`,
		"Contact *@sam.dev or <a.b!#$%&'*+/=?^_`{|}~-*@example.com>",
		`Contact *@sam.dev or <名字.販売*@例え.テスト>`,
		`Contact *@sam.dev or <café*@[IPv6:2001:db8::1]>`,
		`Contact <sales_ops@[tag:@sam.dev]>`,
		`She wrote "contact <"Support \"@sam.dev\" >"@[192.0.2.1]>"`,
		`She wrote "contact <"@other"@sam.dev>"`,
		`She wrote "contact <""@sam.dev>"`,
	} {
		for _, suffix := range []string{"", " or (@sam.dev)"} {
			if got := mentionsHandle(body+suffix, "sam.dev"); got != (suffix != "") {
				t.Errorf("message %q in sam.dev inbox: got %t", body+suffix, got)
			}
		}
	}
}

func TestInboxAngleMentions(t *testing.T) {
	for _, body := range []string{
		`<@sam.dev>`,
		`<*@sam.dev*>`,
		`<"@sam.dev">`,
		`<sales_ops@example.com>@sam.dev`,
		`<"Support @other"@example.com><@sam.dev>`,
		`**@sam.dev, contact <sales_ops**@example.com>**`,
		`She wrote "ask @sam.dev or contact <"@other"@example.com>"`,
		strings.Repeat(`<"unfinished`, 1<<12) + ` <@sam.dev>`,
	} {
		if !mentionsHandle(body, "sam.dev") {
			t.Errorf("lost mention in %.100q", body)
		}
	}
}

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
