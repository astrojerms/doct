//go:build !windows

package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"
)

// Feed the pipe one write per read so the OS cannot coalesce short reads.
type inputChunks struct {
	io.Reader
	writer *os.File
	chunks []string
}

func (r *inputChunks) Read(p []byte) (int, error) {
	if len(r.chunks) != 0 {
		if _, err := io.WriteString(r.writer, r.chunks[0]); err != nil {
			return 0, err
		}
		r.chunks = r.chunks[1:]
		if len(r.chunks) == 0 {
			r.writer.Close()
		}
	}
	return r.Reader.Read(p)
}

// Start with a loaded document, without a background watcher.
type inputModel struct{ *model }

func (inputModel) Init() tea.Cmd { return nil }

func TestTerminalDraftBytes(t *testing.T) {
	const markers = "\ue000\ue001\ufffd\ufffd\ue000"
	for _, tc := range []struct {
		name   string
		chunks []string
		body   string
	}{
		{"split runes", []string{"vcA\xef", "\xbf", "\xbdB\xe0", "\xa4", "\x95\xf0\x90", "\x80\x80"}, "A\ufffdBक\U00010000"},
		{"full reads", []string{"vc", strings.Repeat("a", 255) + "क" + strings.Repeat(markers, 40)},
			strings.Repeat("a", 255) + "क" + strings.Repeat(markers, 40)},
		{"paste crossing buffer", []string{"vc", strings.Repeat("b", 126) + "\x1b[200~\x03\ry\x1b[201~"},
			strings.Repeat("b", 126) + "\x03\ry"},
		{"paste", []string{"\x1b[200~q\x1b[201~vc\x1b[20", "0~A\xef\xbf", "\xbdB\r\x03\x7f" + markers + "\x1b[2", "01~!"}, "A\ufffdB\r\x03\x7f" + markers + "!"},
		{"keys", []string{"vcold", "\x1b", "vcA\x1b[", "AB\x1bOC\x7f\x1b\ufffdC \x1b\ue000D"}, "AC D"},
		{"full read ending in Esc", []string{"vc" + strings.Repeat("x", 124) + "\x1b", "vcNew"}, "New"},
		{"empty paste", []string{"vcA\x1b[200~\x1b[201~B"}, "AB"},
		{"malformed bytes", []string{"vc\xff\ufffd\x1b[200~\xff\ufffd\x1b[201~"}, "\ufffd\ufffd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			input := &terminalInput{File: r}
			stream := &inputChunks{input, w, append(tc.chunks, "\x03")}
			checkTerminalDraft(t, stream, input, tc.body)
		})
	}
}

func TestTerminalPasteMarkers(t *testing.T) {
	const open, close = "\x1b[200~", "\x1b[201~"
	for split := 1; split < len(open); split++ {
		t.Run(fmt.Sprintf("after byte %d", split), func(t *testing.T) {
			// Datagrams force separate reads while keeping the continuation
			// ready for poll. The pipe harness writes only after Read returns.
			fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
			if err != nil {
				t.Fatal(err)
			}
			r := os.NewFile(uintptr(fds[0]), "input")
			w := os.NewFile(uintptr(fds[1]), "keys")
			defer r.Close()
			defer w.Close()
			for _, chunk := range []string{
				open[:split], open[split:] + "vH" + close[:split], close[split:],
				"vcDraft", open[:split], open[split:] + "q" + close[:split], close[split:] + "\x03",
			} {
				if _, err := io.WriteString(w, chunk); err != nil {
					t.Fatal(err)
				}
			}
			input := &terminalInput{File: r}
			checkTerminalDraft(t, input, input, "Draftq")
		})
	}
}

func checkTerminalDraft(t *testing.T, stream io.Reader, input *terminalInput, body string) {
	t.Helper()
	m := localModel(t, "passage")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	p := tea.NewProgram(inputModel{m}, tea.WithContext(ctx), tea.WithoutRenderer(), tea.WithoutSignalHandler(),
		tea.WithInput(stream), tea.WithFilter(input.decode))
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if m.draft == nil || m.draft.Body != body {
		t.Fatalf("got draft %+v, want body %q", m.draft, body)
	}
	if _, err := os.Stat(m.target + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("pasted commands initialized a review")
	}
}
