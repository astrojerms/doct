package editor

import (
	"bytes"
	"errors"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/review"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// Decode only the editor's small key set. Frame paste before decoding text or
// commands: a terminal read can split anywhere, even in UTF-8 or a marker.
type decoder struct {
	pending           []byte
	escaped           bool
	pasting, overflow bool
	paste             []byte
}

func (d *decoder) loneEsc() bool {
	return !d.pasting && !d.escaped && (string(d.pending) == "\x1b" || string(d.pending) == "\x1b\x1b")
}

// Honor a standalone Escape without losing the start of a delayed paste.
func (d *decoder) escape(m *model) {
	// Two Escapes may have been waiting for an Alt-prefixed ANSI key.
	// Only the last can still begin a delayed paste.
	d.pending = d.pending[len(d.pending)-1:]
	d.escaped = true
	m.handle(key{kind: tea.KeyEsc})
}

func (d *decoder) feed(m *model, data []byte) bool {
	prompt := m.prompt
	src := data
	if len(d.pending) != 0 {
		src = append(d.pending, data...)
		d.pending = nil
	}
	for len(src) != 0 {
		if d.pasting {
			part, tail, complete := bytes.Cut(src, []byte(pasteEnd))
			if !complete {
				if i := bytes.LastIndexByte(part, '\x1b'); i >= 0 && bytes.HasPrefix([]byte(pasteEnd), part[i:]) {
					d.pending = bytes.Clone(part[i:])
					part = part[:i]
				}
			}
			if len(d.paste)+len(part) > review.MaxSharedBytes {
				d.overflow = true
				d.paste = nil
			}
			if !d.overflow {
				d.paste = append(d.paste, part...)
			}
			if !complete {
				return false
			}
			if d.overflow {
				m.failure("Paste", errors.New("text exceeds 16 MiB"))
			} else {
				m.handle(key{kind: tea.KeyRunes, text: string(d.paste), paste: true})
			}
			d.pasting, d.overflow, d.paste = false, false, nil
			src = tail
			continue
		}
		var k key
		switch {
		case src[0] == '\x1b':
			if bytes.HasPrefix(src, []byte(pasteStart)) {
				d.escaped, d.pasting = false, true
				src = src[len(pasteStart):]
				continue
			}
			if d.escaped && !bytes.HasPrefix([]byte(pasteStart), src) {
				d.escaped = false
				src = src[1:]
				continue
			}
			kind, n := escapeSequence(src)
			if n == 0 {
				d.pending = bytes.Clone(src)
				return false
			}
			src = src[n:]
			if kind == tea.KeyNull {
				continue
			}
			k.kind = kind
		case src[0] < ' ' || src[0] == 127:
			k.kind, src = tea.KeyType(src[0]), src[1:]
		default:
			n := 0
			for n < len(src) && src[n] >= ' ' && src[n] != 127 {
				if !utf8.FullRune(src[n:]) {
					d.pending = bytes.Clone(src[n:])
					src = src[:n]
					break
				}
				_, size := utf8.DecodeRune(src[n:])
				n += size
			}
			k.kind, k.text, src = tea.KeyRunes, string(src[:n]), src[n:]
		}
		// A discard needs a response from a later read, after the prompt
		// was actually painted. Never consume queued letters as consent.
		if m.prompt != "" && prompt != m.prompt && k.kind == tea.KeyRunes {
			continue
		}
		if m.handle(k) {
			return true
		}
		if m.prompt == "" {
			prompt = ""
		}
	}
	return false
}

func escapeSequence(b []byte) (tea.KeyType, int) {
	if len(b) == 1 {
		return tea.KeyNull, 0
	}
	switch b[1] {
	case '\x1b':
		if len(b) == 2 {
			return tea.KeyNull, 0
		}
		// An Alt prefix can modify a CSI or SS3 key, but never a paste.
		if (b[2] != '[' && b[2] != 'O') || bytes.HasPrefix(b[1:], []byte(pasteStart)) {
			return tea.KeyEsc, 1
		}
		_, n := escapeSequence(b[1:])
		if n == 0 {
			return tea.KeyNull, 0
		}
		return tea.KeyNull, n + 1
	case '[', 'O':
		// CSI or SS3 below.
	default:
		// Alt plus one character, including a control byte or DEL.
		if !utf8.FullRune(b[1:]) {
			return tea.KeyNull, 0
		}
		_, size := utf8.DecodeRune(b[1:])
		return tea.KeyNull, 1 + size
	}
	for i := 2; i < len(b); i++ {
		if b[i] < ' ' || b[i] > '~' {
			return tea.KeyNull, i // interrupted; leave a new Escape for framing
		}
		if b[i] >= '@' {
			// Linux function keys and modified arrows have an extra byte.
			if i == 2 && b[1] == '[' && (b[i] == '[' || b[i] == 'O') {
				if len(b) == 3 {
					return tea.KeyNull, 0
				}
				if bytes.IndexByte([]byte("ABCDEabcd"), b[3]) >= 0 {
					return tea.KeyNull, 4
				}
			}
			return navigation[string(b[1:i+1])], i + 1
		}
	}
	if len(b) > 64 {
		return tea.KeyNull, len(b)
	}
	return tea.KeyNull, 0
}

var navigation = map[string]tea.KeyType{
	"[A": tea.KeyUp, "OA": tea.KeyUp,
	"[B": tea.KeyDown, "OB": tea.KeyDown,
	"[C": tea.KeyRight, "OC": tea.KeyRight,
	"[D": tea.KeyLeft, "OD": tea.KeyLeft,
	"[H": tea.KeyHome, "OH": tea.KeyHome, "[1~": tea.KeyHome, "[7~": tea.KeyHome,
	"[F": tea.KeyEnd, "OF": tea.KeyEnd, "[4~": tea.KeyEnd, "[8~": tea.KeyEnd,
	"[1;5H": tea.KeyCtrlHome, "[1;5F": tea.KeyCtrlEnd,
	"[3~": tea.KeyDelete, "[5~": tea.KeyPgUp, "[6~": tea.KeyPgDown,
}
