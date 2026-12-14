//go:build !windows

package tui

import (
	"bytes"
	"io"
	"os"
	"slices"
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

// Bubble Tea v1 drops U+FFFD (even in a paste) and treats a partial UTF-8
// encoding as invalid input. Frame complete runes and quote U+FFFD across
// its ANSI decoder. Quote the prefix itself too: no rune is reserved in a
// draft. Leave key recognition, including bracketed paste, to Bubble Tea.
const (
	quoteRune = '\ue000'
	errorRune = '\ue001'
)

// Embedding the terminal keeps its descriptor visible to raw mode and the
// cancellable reader. Only Read touches pending; only the filter touches alt.
type terminalInput struct {
	*os.File
	pending []byte
	alt     bool
}

func (in *terminalInput) Read(dst []byte) (int, error) {
	// One terminal read per call so a partial sequence never blocks cancellation.
	// Read into the back half: quoting can at most double the size, and a
	// short result tells Bubble Tea it may dispatch the last complete key.
	size := (len(dst) - 1) / 2
	if size <= len(in.pending) {
		return 0, io.ErrShortBuffer
	}
	src := dst[len(dst)-size:]
	start := copy(src, in.pending)
	n, err := in.File.Read(src[start:])
	full := start+n == len(src)
	src = src[:start+n]
	end := inputBoundary(src, full)
	if len(src)-end == 1 && src[end] == '\x1b' {
		more, err := in.escapeContinues()
		if err != nil {
			return 0, err
		}
		if !more {
			end++ // A standalone Esc, even if it filled the read buffer.
		}
	}
	in.pending = append(in.pending[:0], src[end:]...)
	src = src[:end]
	out := dst[:0]
	for i := 0; i < len(src); {
		r, width := utf8.DecodeRune(src[i:])
		if r != quoteRune && (r != utf8.RuneError || width == 1) {
			i += width
			continue
		}
		out = append(out, src[:i]...)
		out = utf8.AppendRune(out, quoteRune)
		if r == utf8.RuneError {
			r = errorRune
		}
		out = utf8.AppendRune(out, r)
		src = src[i+width:]
		i = 0
	}
	return len(out) + copy(dst[len(out):], src), err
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

func inputBoundary(b []byte, full bool) int {
	end := len(b)
	if end > 0 {
		i := end - 1
		for i > 0 && !utf8.RuneStart(b[i]) {
			i--
		}
		if !utf8.FullRune(b[i:]) {
			end = i
		}
	}
	// Don't create a new split in an Alt key, CSI (including paste start)
	// or SS3 sequence. Read disambiguates a trailing Esc.
	i := bytes.LastIndexByte(b[:end], '\x1b')
	if i < 0 || i == 0 && full {
		// Never hold a whole buffer of CSI-like text (e.g. inside a paste).
		return end
	}
	tail := b[i+1 : end]
	switch {
	case len(tail) == 0, bytes.Equal(tail, []byte("O")), bytes.Equal(tail, []byte("[[")):
		return i
	case tail[0] == '[':
		for _, c := range tail[1:] {
			if c < 0x20 || c > 0x3f {
				return end
			}
		}
		return i
	}
	return end
}

func (in *terminalInput) decode(_ tea.Model, msg tea.Msg) tea.Msg {
	k, ok := msg.(tea.KeyMsg)
	if !ok || k.Type != tea.KeyRunes {
		return msg
	}
	// Bubble Tea splits Alt + rune after the first rune. Ignore the other
	// half of that quoted Alt key too, never the following ordinary text.
	if in.alt {
		k.Runes = k.Runes[1:]
		in.alt = false
	}
	i := slices.Index(k.Runes, quoteRune)
	if i < 0 {
		return k
	}
	if k.Alt {
		in.alt = true
		return nil
	}
	out := k.Runes[:i]
	for i < len(k.Runes) {
		r := k.Runes[i]
		if r == quoteRune && i+1 < len(k.Runes) {
			switch k.Runes[i+1] {
			case errorRune:
				r = utf8.RuneError
				i++
			case quoteRune:
				i++
			}
		}
		out = append(out, r)
		i++
	}
	k.Runes = out
	return k
}
