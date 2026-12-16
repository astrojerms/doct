//go:build linux || darwin

package editor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

// Keep input and display synchronous. Every discard prompt reaches the
// terminal before we read an answer; write errors stop the editor.
func runTerminal(m *model) (err error) {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, unix.SIGHUP, unix.SIGTERM)
	defer signal.Stop(interrupt)
	resize := make(chan os.Signal, 1)
	signal.Notify(resize, unix.SIGWINCH)
	defer signal.Stop(resize)
	fd := os.Stdin.Fd()
	state, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("enter editor: %w", err)
	}
	defer func() {
		_, leave := io.WriteString(os.Stdout, "\x1b[0m\x1b[?2004l\x1b[?25h\x1b[?1049l")
		err = errors.Join(err, leave, term.Restore(fd, state))
	}()
	if _, err = io.WriteString(os.Stdout, "\x1b[?1049h\x1b[?25l\x1b[?2004h"); err != nil {
		return err
	}
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	var d decoder
	var buf [4096]byte
	paint := true
	for {
		select {
		case sig := <-interrupt:
			return fmt.Errorf("editor interrupted: %s", sig)
		case <-resize:
			paint = true
		default:
		}
		if paint {
			m.width, m.height, err = term.GetSize(os.Stdout.Fd())
			if err != nil {
				return err
			}
			// Start every row explicitly; output may share the raw input
			// device, with newline translation disabled.
			prefix := "\x1b[H\x1b[K"
			if m.tooSmall() {
				prefix = "\x1b[H\x1b[J"
			}
			frame := prefix + strings.ReplaceAll(m.view(), "\n", "\r\n\x1b[K")
			if _, err = io.WriteString(os.Stdout, frame); err != nil {
				return err
			}
			paint = false
		}
		// Bound signal latency without a reader goroutine that can outlive
		// the program or steal input after the terminal is restored.
		n, err := unix.Poll(fds, 75)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			if d.loneEsc() {
				d.escape(m)
				paint = true
			}
			continue
		}
		n, err = os.Stdin.Read(buf[:])
		if err != nil {
			return err
		}
		if d.feed(m, buf[:n]) {
			return nil
		}
		paint = !d.pasting
	}
}
