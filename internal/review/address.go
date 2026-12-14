package review

import "regexp"

const (
	// RFC 5322 atext plus SMTPUTF8 non-ASCII characters, independent of
	// which punctuation separates handles or delimits formatting.
	addressAtom  = "[A-Za-z0-9!#$%&'*+/=?^_`{|}~[:^ascii:]-]+"
	addressLocal = `(?:` + addressAtom + `(?:\.` + addressAtom + `)*|"(?:[^"\\\r\n]|\\[^\r\n])*")`
	// Recognize address boundaries, not DNS validity.
	addressDomain = `(?:[\p{L}\p{N}_][\p{L}\p{N}\p{M}_.-]*|\[[^\[\]\r\n]+\])`
)

var (
	domainSuffix = regexp.MustCompile(`^@` + addressDomain)
	angleAddress = regexp.MustCompile(`^<` + addressLocal + `@` + addressDomain + `>`)
)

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
