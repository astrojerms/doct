package tui

import (
	"bytes"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/charmbracelet/x/term"
)

// Bubble Tea replaces buffered views and skips unchanged rows. Put a private
// zero-width CSI on the banner, changing it with the inspection, viewport and
// decision. Safe removes ESC from user text. Strip the CSI before writing, so
// no marker or terminal-specific command reaches the user.
const frameStart = "\x1b[="
const frameFormat = frameStart + "%d;%d;%d;%d;%d;%dz"

type proposalFrame struct {
	inspection uint64
	shown      int // Contiguous prefix, not the furthest row visited.
	confirm    bool
}

func (f *proposalFrame) prefix(inspection uint64) int {
	if f == nil || f.inspection != inspection {
		return 0
	}
	return f.shown
}

func (m *model) markProposal(banner string, end int) string {
	confirm := 0
	if m.panel.pending.Op != "" && m.confirmationFits() &&
		(m.console == nil || m.consolePrompt()) {
		confirm = 1
	}
	return fmt.Sprintf(frameFormat, m.inspection, m.width, m.height, m.panel.top, end, confirm) + banner
}

// Preserve term.File for raw mode and resize handling. The renderer owns
// writes, the input reader snapshots the completed receipt at each read, and
// the model never waits for either goroutine.
type terminalDisplay struct {
	term.File
	size func() (int, int, error)
	atomic.Pointer[proposalFrame]
	failed atomic.Bool
}

func (d *terminalDisplay) fits(width, height int) bool {
	w, h, err := d.size()
	return err == nil && w == width && h == height
}

func (d *terminalDisplay) write(buf []byte) (int, error) {
	n, err := d.File.Write(buf)
	if err == nil && n != len(buf) {
		err = io.ErrShortWrite
	}
	if err != nil {
		// The renderer caches even failed writes. Later incremental paints
		// can no longer establish what was visible.
		d.failed.Store(true)
		d.Store(nil)
	}
	return n, err
}

func (d *terminalDisplay) Write(buf []byte) (int, error) {
	i := bytes.Index(buf, []byte(frameStart))
	if i < 0 {
		return d.write(buf)
	}
	j := bytes.IndexByte(buf[i:], 'z')
	var inspection uint64
	var width, height, top, end, confirm int
	if j < 0 {
		return d.write(buf)
	}
	after := i + j + 1
	if _, err := fmt.Sscanf(string(buf[i:after]), frameFormat, &inspection, &width, &height, &top, &end, &confirm); err != nil {
		return d.write(buf)
	}

	// Bubble Tea emits each flush in a single Write. Keep its cursor controls
	// before the banner without copying the entire frame to remove the CSI.
	if i > 0 {
		if n, err := d.write(buf[:i]); err != nil {
			return n, err
		}
	}
	n, err := d.write(buf[after:])
	if err == nil && !d.failed.Load() && d.fits(width, height) {
		shown := d.Load().prefix(inspection)
		if top <= shown {
			shown = max(shown, end)
		}
		d.Store(&proposalFrame{inspection: inspection, shown: shown, confirm: confirm == 1})
	}
	return after + n, err
}
