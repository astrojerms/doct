package review

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// RFC 5322 atext plus SMTPUTF8 non-ASCII characters, independent of
	// which punctuation separates handles or delimits formatting.
	addressAtom  = "[A-Za-z0-9!#$%&'*+/=?^_`{|}~[:^ascii:]-]+"
	dotAtom      = addressAtom + `(?:\.` + addressAtom + `)*`
	addressLocal = `(?:` + dotAtom + `|"(?:[^"\\\r\n]|\\[^\r\n])*")`
	// Recognize address boundaries, not DNS validity.
	addressDomain = `(?:[\p{L}\p{N}_][\p{L}\p{N}\p{M}_.-]*|\[[^\[\]\r\n]+\])`
)

var (
	bareLocal    = regexp.MustCompile(dotAtom + `$`)
	domainSuffix = regexp.MustCompile(`^@` + addressDomain)
	angleAddress = regexp.MustCompile(`^<` + addressLocal + `@` + addressDomain + `>`)
)

// Look ahead only to the next @. The caller advances past it before asking
// again, so even a long run of unmatched formatting marks costs one scan.
func nextLocal(body string, from int) (start, at int) {
	offset := strings.IndexByte(body[from:], '@')
	if offset < 0 {
		return len(body), len(body)
	}
	at = from + offset
	prefix := body[from:at]
	// Outside angle brackets, Unicode spaces and punctuation delimit prose
	// (e.g. Ask—@sam). Symbols, including currency signs, can end a mailbox.
	boundary := strings.LastIndexFunc(prefix, func(r rune) bool {
		return unicode.IsSpace(r) || r >= utf8.RuneSelf && unicode.IsPunct(r)
	})
	if boundary >= 0 {
		_, size := utf8.DecodeRuneInString(prefix[boundary:])
		prefix = prefix[boundary+size:]
	}
	if prefix == "" {
		return at, at
	}
	return at - len(bareLocal.FindString(prefix)), at
}

func bareMailbox(local, domain string, followsToken bool) bool {
	// A complete @[literal] cannot start a handle, even when the local
	// part consists entirely of separators or formatting marks.
	if strings.HasPrefix(domain, "@[") {
		return true
	}
	// Between handles, punctuation separates them. A word amid those
	// separators instead belongs to the mailbox, as in @alice/user+@bob.
	if followsToken {
		return strings.ContainsFunc(local, func(r rune) bool { return !mentionBoundary(r) })
	}
	// Paired formatting is decided when its closing mark arrives.
	return strings.Trim(local, formatMarks) != ""
}

// Both scans must skip the same complete mailboxes and escapes. In particular,
// a quote inside a mailbox cannot close a surrounding quotation.
func skipLiteral(body string, i int) int {
	switch body[i] {
	case '<':
		if address := angleAddress.FindString(body[i:]); address != "" {
			return i + len(address) - 1
		}
	case '\\':
		if i+1 < len(body) && (body[i+1] == '"' || body[i+1] == '\\') {
			return i + 1
		}
	}
	return i
}

// The caller reserves the closing quote, so each span is scanned at most
// twice: here for an address suffix, then for mentions if it was prose.
func findClosingQuote(body string, start int) int {
	for i := start; i < len(body); i++ {
		switch body[i] {
		case '\r', '\n':
			return -1
		case '"':
			return i
		case '<', '\\':
			i = skipLiteral(body, i)
		}
	}
	return -1
}
