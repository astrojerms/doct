//go:build !windows

package tui

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"
)

func (in *terminalInput) option() tea.ProgramOption {
	return func(p *tea.Program) {
		tea.WithInput(in)(p)
		tea.WithFilter(in.decode)(p)
	}
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// Keep the real descriptor visible to Bubble Tea's raw mode and cancellable
// reader. Its ANSI decoder can consume a paste opener as part of another key
// and drops literal U+FFFD. Instead, frame events here and return one NUL per
// event: Bubble Tea delivers those individually, in order, to the filter. No
// user bytes pass through that transport, and Read never waits on the model.
type terminalInput struct {
	*os.File
	model     *model
	pending   []byte
	origins   []*inputRead // nil entry for a prefix from a previous program
	paste     []rune       // non-nil between the markers
	pasteRead *inputRead   // nil during a paste being drained
	skipCSI   bool         // ignoring a long, unrecognized control sequence
	loneEsc   bool         // timed out just before a possible handoff

	// The input goroutine can start its next read before the update loop has
	// filtered the last event from the previous one.
	mu     sync.Mutex
	events []inputKey
	next   int
}

// After the old program stops, keep only the framing needed to consume an
// interrupted control or paste. Never forward queued keys, display snapshots
// or pasted text. An opener can straddle the handoff, even at the Esc timeout.
func (in *terminalInput) handoff(m *model) *terminalInput {
	in.mu.Lock()
	defer in.mu.Unlock()
	next := &terminalInput{File: in.File, model: m, skipCSI: in.skipCSI}
	if in.paste != nil {
		next.paste = []rune{}
		if bytes.HasPrefix([]byte(pasteEnd), in.pending) {
			next.pending = bytes.Clone(in.pending)
		}
	} else if in.loneEsc {
		next.pending, next.loneEsc = []byte{'\x1b'}, true
	} else if len(in.pending) > 0 && in.pending[0] == '\x1b' {
		next.pending = bytes.Clone(in.pending)
	}
	next.origins = make([]*inputRead, len(next.pending))
	return next
}

func (in *terminalInput) Read(dst []byte) (int, error) {
	start := copy(dst, in.pending)
	if start == len(dst) {
		return 0, io.ErrShortBuffer
	}
	// Exactly one terminal read per call. Any more input must go through
	// the cancellable reader again, including during editor handoff.
	n, err := in.File.Read(dst[start:])
	if err != nil {
		return 0, err
	}
	read := &inputRead{frame: in.model.display.Load()}
	src := dst[:start+n]
	standalone := false
	if len(src) > 0 && src[len(src)-1] == '\x1b' {
		more, err := in.escapeContinues()
		if err != nil {
			return 0, err
		}
		standalone = !more
	}

	end := len(src)
	if end > 0 && src[end-1] >= utf8.RuneSelf {
		i := end - 1
		for i > 0 && !utf8.RuneStart(src[i]) {
			i--
		}
		if !utf8.FullRune(src[i:]) {
			end = i
		}
	}

	in.mu.Lock()
	defer in.mu.Unlock()
	if in.next > 0 {
		n := copy(in.events, in.events[in.next:])
		clear(in.events[n:])
		in.events, in.next = in.events[:n], 0
	}
	before := len(in.events)
	tail := in.frame(src[:end], standalone, read)
	in.loneEsc = standalone && in.paste == nil
	from := end - len(tail)
	in.pending = append(in.pending[:0], src[from:]...)
	// Retain origins only for undecoded bytes. A long paste needs just its
	// opening read, not a growing history of reads for the pasted text.
	kept := copy(in.origins, in.origins[min(from, start):])
	clear(in.origins[kept:])
	in.origins = in.origins[:kept]
	for len(in.origins) < len(in.pending) {
		in.origins = append(in.origins, read)
	}
	count := len(in.events) - before
	clear(dst[:count])
	return count, nil
}

func (in *terminalInput) decode(_ tea.Model, msg tea.Msg) tea.Msg {
	if k, ok := msg.(tea.KeyMsg); !ok || k.Type != tea.KeyNull {
		return msg
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	k := in.events[in.next]
	in.events[in.next] = inputKey{}
	in.next++
	if in.next == len(in.events) {
		in.events, in.next = in.events[:0], 0
	}
	if k.Type == focusKey {
		return tea.FocusMsg{}
	}
	return k
}

// Focus reports are control sequences, not user keys. Keep their position
// relative to pending reads, including complete bracketed pastes.
const focusKey tea.KeyType = -500

func (in *terminalInput) origin(offset int, read *inputRead) *inputRead {
	if offset < len(in.origins) {
		return in.origins[offset]
	}
	return read
}

// Split at the framing layer first. Neither an Alt prefix nor an incomplete
// ANSI sequence can consume any part of a marker. Inside a paste only the end
// marker has meaning; even control keys are part of a single text event.
func (in *terminalInput) frame(src []byte, standalone bool, read *inputRead) []byte {
	offset := 0
	for len(src) > 0 {
		marker := pasteStart
		if in.paste != nil {
			marker = pasteEnd
		}
		part, rest, complete := bytes.Cut(src, []byte(marker))
		if !complete && (in.paste != nil || !standalone) {
			// Retain a possible marker prefix across reads. Within a paste
			// even a delayed Esc cannot be a standalone key.
			if i := bytes.LastIndexByte(part, '\x1b'); i >= 0 && bytes.HasPrefix([]byte(marker), part[i:]) {
				part = part[:i]
			}
		}
		if in.paste != nil {
			if in.pasteRead != nil {
				in.paste = appendText(in.paste, part)
				if complete {
					k := tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: in.paste}
					in.events = append(in.events, inputKey{k, in.pasteRead, read})
				}
			}
			if !complete {
				return src[len(part):]
			}
			in.paste, in.pasteRead = nil, nil
		} else {
			tail := in.keys(part, complete || standalone, offset, read)
			if !complete {
				return src[len(part)-len(tail):]
			}
			in.paste = []rune{}
			in.pasteRead = in.origin(offset+len(part), read)
		}
		offset += len(src) - len(rest)
		src = rest
	}
	return nil
}

func appendText(dst []rune, b []byte) []rune {
	for len(b) > 0 {
		r, width := utf8.DecodeRune(b)
		if r != utf8.RuneError || width != 1 {
			dst = append(dst, r)
		}
		b = b[width:]
	}
	return dst
}

// Decode only the key spans between pastes. Keep a split escape sequence
// for the next read, but never carry one across a frame.
func (in *terminalInput) keys(b []byte, final bool, offset int, read *inputRead) []byte {
	end := offset + len(b)
	if in.skipCSI {
		w := csiWidth(b)
		in.skipCSI = w < 0 && !final
		if w < 0 {
			return nil
		}
		b = b[w:]
	}
	for len(b) > 0 {
		first := in.origin(end-len(b), read)
		var k tea.KeyMsg
		switch {
		case b[0] == '\x1b':
			// A timed-out Esc only carried over in case it began a paste.
			// If frame didn't match one, don't steal the next key as Alt.
			if first == nil && in.loneEsc {
				b = b[1:]
				continue
			}
			key, size := escapeKey(b, final)
			if size == 3 && string(b[:size]) == "\x1b[I" && in.model != nil && in.model.work != nil {
				key.Type = focusKey
			}
			if size == 0 {
				if final {
					return nil
				}
				// Leave room in Bubble Tea's 256-byte read for a continuation
				// while allowing alternate key codes and associated text.
				if len(b) >= 128 {
					in.skipCSI = true
					return nil
				}
				return b
			}
			k, b = key, b[size:]
		case b[0] < ' ' || b[0] == '\x7f':
			k.Type, b = tea.KeyType(b[0]), b[1:]
		default:
			// Do not group a carried UTF-8 prefix with new commands.
			n := 1
			if first != read {
				_, n = utf8.DecodeRune(b)
			} else {
				for n < len(b) && b[n] >= ' ' && b[n] != '\x7f' {
					n++
				}
			}
			k.Runes, b = appendText(nil, b[:n]), b[n:]
			if len(k.Runes) == 0 {
				continue
			}
			k.Type = tea.KeyRunes
		}
		if first != nil && k.Type != tea.KeyNull {
			last := in.origin(end-len(b)-1, read)
			in.events = append(in.events, inputKey{k, first, last})
		}
	}
	return nil
}

// Return zero width for an unfinished key, KeyNull for an unbound one.
// Consume unknown sequences whole, never as command letters.
func escapeKey(b []byte, final bool) (tea.KeyMsg, int) {
	if len(b) == 1 {
		if final {
			return tea.KeyMsg{Type: tea.KeyEsc}, 1
		}
		return tea.KeyMsg{}, 0
	}
	var n int
	switch b[1] {
	case '\x1b':
		if len(b) == 2 && !final {
			return tea.KeyMsg{}, 0
		}
		if len(b) > 2 && (b[2] == '[' || b[2] == 'O') {
			_, w := escapeKey(b[1:], final)
			if w != 0 {
				w++
			}
			return tea.KeyMsg{}, w // Alt + ANSI key
		}
		return tea.KeyMsg{Type: tea.KeyEsc}, 1
	case '\x03':
		return tea.KeyMsg{Type: tea.KeyCtrlC}, 2
	case 'O':
		n = 3 // SS3
	case '[':
		n = csiWidth(b[2:])
		if n < 0 {
			return tea.KeyMsg{}, 0
		}
		n += 2
		switch b[2] {
		case '[', 'O': // Linux function keys and modified arrows
			if len(b) == n || bytes.IndexByte([]byte("ABCDEabcd"), b[n]) >= 0 {
				n++
			}
		case 'M': // X10 mouse report
			n += 3
		}
	default:
		_, size := utf8.DecodeRune(b[1:])
		return tea.KeyMsg{}, 1 + size // Alt + character
	}
	for i := 2; i < min(n, len(b)); i++ {
		if b[i] < ' ' {
			return tea.KeyMsg{}, i
		}
	}
	if n > len(b) {
		return tea.KeyMsg{}, 0
	}
	if n <= 2 { // Interrupted before the final byte.
		return tea.KeyMsg{}, n
	}
	return terminalKey(b[2:n-1], b[n-1]), n
}

const (
	shiftKey = 1
	ctrlKey  = 4
	capsLock = 64
	numLock  = 128
)

// Reports can already be in flight when we reset the emulator. xterm
// modifyOtherKeys sends CSI 27;modifier;character ~ with the shift applied.
// Kitty sends CSI key[:shifted[:layout]];modifier[:event];text u, with an
// unshifted key and optional fields. Both encode modifiers as 1 + a mask.
func terminalKey(params []byte, final byte) tea.KeyMsg {
	code, fields, modified := bytes.Cut(params, []byte(";"))
	mod, text, extra := bytes.Cut(fields, []byte(";"))
	if final == '~' && string(code) == "27" {
		m, err := strconv.ParseUint(string(mod), 10, 8)
		if err != nil || m == 0 || m > 16 {
			return tea.KeyMsg{}
		}
		return reportedKey(keyRune(text), m-1, nil)
	}

	if extra && (final != 'u' || len(text) == 0) {
		return tea.KeyMsg{}
	}
	var flags uint64
	if modified && (!extra || len(mod) != 0) {
		value, event, explicit := bytes.Cut(mod, []byte(":"))
		if explicit && string(event) != "1" { // Press only, not repeat or release.
			return tea.KeyMsg{}
		}
		m, err := strconv.ParseUint(string(value), 10, 16)
		if err != nil || m == 0 {
			return tea.KeyMsg{}
		}
		flags = m - 1
	}
	if final == 'u' {
		r := kittyRune(code, flags)
		// Only kitty reserves the private-use range for functional keys.
		// In modifyOtherKeys even the keypad Enter value is literal text.
		if flags&^(capsLock|numLock) == 0 && text == nil {
			switch r {
			case 57369:
				return tea.KeyMsg{Type: tea.KeyF6}
			case 57371:
				return tea.KeyMsg{Type: tea.KeyF8}
			}
		}
		if r == 57414 {
			r = '\r'
		} else if r >= 57344 && r <= 63743 && text == nil {
			return tea.KeyMsg{}
		}
		return reportedKey(r, flags, text)
	}
	if flags&^(capsLock|numLock) != 0 {
		return tea.KeyMsg{}
	}
	return tea.KeyMsg{Type: navigationKey(code, final)}
}

func keyRune(field []byte) rune {
	n, err := strconv.ParseUint(string(field), 10, 21)
	if err != nil || !utf8.ValidRune(rune(n)) {
		return -1
	}
	return rune(n)
}

func kittyRune(code []byte, flags uint64) rune {
	base, alternates, hasAlt := bytes.Cut(code, []byte(":"))
	r := keyRune(base)
	if hasAlt {
		shifted, layout, hasLayout := bytes.Cut(alternates, []byte(":"))
		if r <= 0 || unicode.IsControl(r) || hasLayout && keyRune(layout) <= 0 {
			return -1
		}
		if len(shifted) != 0 {
			s := keyRune(shifted)
			if flags&shiftKey == 0 || s <= 0 || unicode.IsControl(s) {
				return -1
			}
			return s
		}
		if !hasLayout {
			return -1
		}
	}
	if (flags&shiftKey != 0) != (flags&capsLock != 0) {
		return unicode.ToUpper(r)
	}
	return r
}

func reportedKey(r rune, flags uint64, text []byte) tea.KeyMsg {
	if r < 0 {
		return tea.KeyMsg{}
	}
	switch flags &^ (capsLock | numLock) {
	case ctrlKey:
		if text == nil {
			switch unicode.ToLower(r) {
			case 'c':
				return tea.KeyMsg{Type: tea.KeyCtrlC}
			case 'h':
				return tea.KeyMsg{Type: tea.KeyCtrlH}
			case 'j':
				return tea.KeyMsg{Type: tea.KeyCtrlJ}
			case 'k':
				return tea.KeyMsg{Type: tea.KeyCtrlK}
			case 'r':
				return tea.KeyMsg{Type: tea.KeyCtrlR}
			case 'l':
				return tea.KeyMsg{Type: tea.KeyCtrlL}
			case 'n':
				return tea.KeyMsg{Type: tea.KeyCtrlN}
			case 'p':
				return tea.KeyMsg{Type: tea.KeyCtrlP}
			case 't':
				return tea.KeyMsg{Type: tea.KeyCtrlT}
			case 'u':
				return tea.KeyMsg{Type: tea.KeyCtrlU}
			case 'w':
				return tea.KeyMsg{Type: tea.KeyCtrlW}
			}
		}
		return tea.KeyMsg{}
	case 0, shiftKey:
	default:
		return tea.KeyMsg{}
	}

	if text != nil {
		if r != 0 && unicode.IsControl(r) {
			return tea.KeyMsg{}
		}
		var runes []rune
		for field := range bytes.SplitSeq(text, []byte(":")) {
			c := keyRune(field)
			if c < 0 || unicode.IsControl(c) {
				return tea.KeyMsg{}
			}
			runes = append(runes, c)
		}
		// IME text can include several characters or no identifiable key.
		// Insert it in drafts, but never execute it as a command sequence.
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: runes, Paste: len(runes) != 1 || runes[0] != r}
	}
	if flags&shiftKey == 0 {
		switch r {
		case '\t', '\r', '\x1b', '\x7f':
			return tea.KeyMsg{Type: tea.KeyType(r)}
		}
	}
	if unicode.IsControl(r) {
		return tea.KeyMsg{}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func navigationKey(code []byte, final byte) tea.KeyType {
	switch final {
	case '~':
		switch string(code) {
		case "1", "7":
			return tea.KeyHome
		case "4", "8":
			return tea.KeyEnd
		case "5":
			return tea.KeyPgUp
		case "6":
			return tea.KeyPgDown
		case "17":
			return tea.KeyF6
		case "19":
			return tea.KeyF8
		}
	default:
		if len(code) != 0 && string(code) != "1" {
			return tea.KeyNull
		}
		switch final {
		case 'A':
			return tea.KeyUp
		case 'B':
			return tea.KeyDown
		case 'C':
			return tea.KeyRight
		case 'D':
			return tea.KeyLeft
		case 'H':
			return tea.KeyHome
		case 'F':
			return tea.KeyEnd
		}
	}
	return tea.KeyNull
}

// The CSI parameters end with a final byte, or are interrupted by another
// key. A negative width means we still need the rest of the sequence.
func csiWidth(b []byte) int {
	for i, c := range b {
		if c < 0x20 || c > 0x7e {
			return i
		}
		if c >= 0x40 {
			return i + 1
		}
	}
	return -1
}

// A short terminal read can end anywhere, even just after the Esc of a
// paste marker. Check readiness only: leave the next read to Bubble Tea's
// cancellable reader, including during editor handoff and shutdown.
func (in *terminalInput) escapeContinues() (bool, error) {
	fds := []unix.PollFd{{Fd: int32(in.Fd()), Events: unix.POLLIN}}
	deadline := time.Now().Add(75 * time.Millisecond)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return false, nil
		}
		_, err := unix.Poll(fds, int((left+time.Millisecond-1)/time.Millisecond))
		if err != unix.EINTR {
			return fds[0].Revents&unix.POLLIN != 0, err
		}
	}
}
