//go:build !windows

package tui

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"
)

func withTerminalInput(file *os.File) tea.ProgramOption {
	in := &terminalInput{File: file}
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
	pending []byte
	paste   []rune // non-nil between the markers
	skipCSI bool   // ignoring a long, unrecognized control sequence

	// The input goroutine can start its next read before the update loop has
	// filtered the last event from the previous one.
	mu     sync.Mutex
	events []tea.KeyMsg
	next   int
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
	tail := in.frame(src[:end], standalone)
	in.pending = append(in.pending[:0], src[end-len(tail):]...)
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
	in.events[in.next] = tea.KeyMsg{}
	in.next++
	if in.next == len(in.events) {
		in.events, in.next = in.events[:0], 0
	}
	return k
}

// Split at the framing layer first. Neither an Alt prefix nor an incomplete
// ANSI sequence can consume any part of a marker. Inside a paste only the end
// marker has meaning; even control keys are part of a single text event.
func (in *terminalInput) frame(src []byte, standalone bool) []byte {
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
			in.paste = appendText(in.paste, part)
			if !complete {
				return src[len(part):]
			}
			in.events = append(in.events, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: in.paste})
			in.paste = nil
		} else {
			tail := in.keys(part, complete || standalone)
			if !complete {
				return src[len(part)-len(tail):]
			}
			in.paste = []rune{}
		}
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
func (in *terminalInput) keys(b []byte, final bool) []byte {
	if in.skipCSI {
		w := csiWidth(b)
		in.skipCSI = w < 0 && !final
		if w < 0 {
			return nil
		}
		b = b[w:]
	}
	for len(b) > 0 {
		var k tea.KeyMsg
		switch {
		case b[0] == '\x1b':
			key, size := escapeKey(b, final)
			if size == 0 {
				if final {
					return nil
				}
				if len(b) >= 16 { // Even an Alt-prefixed CSI 57414;193:1u fits.
					in.skipCSI = true
					return nil
				}
				return b
			}
			k.Type, b = key, b[size:]
		case b[0] < ' ' || b[0] == '\x7f':
			k.Type, b = tea.KeyType(b[0]), b[1:]
		default:
			n := 1
			for n < len(b) && b[n] >= ' ' && b[n] != '\x7f' {
				n++
			}
			k.Runes, b = appendText(nil, b[:n]), b[n:]
			if len(k.Runes) == 0 {
				continue
			}
			k.Type = tea.KeyRunes
		}
		if k.Type != tea.KeyNull {
			in.events = append(in.events, k)
		}
	}
	return nil
}

// Return zero width for an unfinished key, KeyNull for an unbound one.
// Consume modified and unknown sequences whole, never as command letters.
func escapeKey(b []byte, final bool) (tea.KeyType, int) {
	if len(b) == 1 {
		if final {
			return tea.KeyEsc, 1
		}
		return tea.KeyNull, 0
	}
	var n int
	switch b[1] {
	case '\x1b':
		if len(b) == 2 && !final {
			return tea.KeyNull, 0
		}
		if len(b) > 2 && (b[2] == '[' || b[2] == 'O') {
			_, w := escapeKey(b[1:], final)
			if w != 0 {
				w++
			}
			return tea.KeyNull, w // Alt + ANSI key
		}
		return tea.KeyEsc, 1
	case '\x03':
		return tea.KeyCtrlC, 2
	case 'O':
		n = 3 // SS3
	case '[':
		n = csiWidth(b[2:])
		if n < 0 {
			return tea.KeyNull, 0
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
		return tea.KeyNull, 1 + size // Alt + character
	}
	for i := 2; i < min(n, len(b)); i++ {
		if b[i] < ' ' {
			return tea.KeyNull, i
		}
	}
	if n > len(b) {
		return tea.KeyNull, 0
	}
	if n <= 2 { // Interrupted before the final byte.
		return tea.KeyNull, n
	}
	return terminalKey(b[2:n-1], b[n-1]), n
}

// A crashed editor can leave kitty keyboard reporting enabled. Decode the
// controls we bind without changing the emulator's keyboard mode stack.
// Never turn a reported code point or associated text into command letters.
func terminalKey(params []byte, final byte) tea.KeyType {
	code, fields, modified := bytes.Cut(params, []byte(";"))
	if modified {
		mod, event, explicit := bytes.Cut(fields, []byte(":"))
		if explicit && string(event) != "1" { // Press only, not repeat or release.
			return tea.KeyNull
		}
		m, err := strconv.ParseUint(string(mod), 10, 16)
		if err != nil || m == 0 {
			return tea.KeyNull
		}
		// Modifiers are one plus a bit mask. Ignore Caps Lock and Num Lock.
		switch (m - 1) &^ (64 | 128) {
		case 0:
		case 4: // Ctrl
			if final == 'u' {
				switch string(code) {
				case "99":
					return tea.KeyCtrlC
				case "104":
					return tea.KeyCtrlH
				case "106":
					return tea.KeyCtrlJ
				}
			}
			return tea.KeyNull
		default:
			return tea.KeyNull
		}
	}
	switch final {
	case 'u':
		switch string(code) {
		case "27":
			return tea.KeyEsc
		case "9":
			return tea.KeyTab
		case "13", "57414": // Enter or keypad Enter
			return tea.KeyEnter
		case "127":
			return tea.KeyBackspace
		case "32":
			return tea.KeySpace
		}
	case '~':
		switch string(code) {
		case "1", "7":
			return tea.KeyHome
		case "4", "8":
			return tea.KeyEnd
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
