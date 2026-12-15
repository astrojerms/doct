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
		{"paste crossing buffer", []string{"vc", strings.Repeat("b", 254) + "\x1b[200~\x03\ry\x1b[201~"},
			strings.Repeat("b", 254) + "\x03\ry"},
		{"paste", []string{"\x1b[200~q\x1b[201~vc\x1b[20", "0~A\xef\xbf", "\xbdB\r\x03\x7f" + markers + "\x1b[2", "01~!"}, "A\ufffdB\r\x03\x7f" + markers + "!"},
		{"keys", []string{"vcold", "\x1b", "vcA\x1b[", "AB\x1bOC\x7f\x1b\ufffdC \x1b\ue000D"}, "AC D"},
		{"full read ending in Esc", []string{"vc" + strings.Repeat("x", 253) + "\x1b", "vcNew"}, "New"},
		{"long paste", []string{"vcA\x1b[200~", strings.Repeat("中\x1b[200~\r\ue000\ufffd", 200), "\x1b[201~B"},
			"A" + strings.Repeat("中\x1b[200~\r\ue000\ufffd", 200) + "B"},
		{"long control", []string{"vcA\x1b[", strings.Repeat("1", 800), "H\x1b[200~B\x1b[201~C"}, "ABC"},
		{"incomplete keys before paste", []string{"vcA\x1b[M\x1b[200~q\r\x1b[201~\x1b[1;\x1b[200~\x00\x03\x1b[201~B"}, "Aq\r\x00\x03B"},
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
			checkReadyDraft(t, "Draftq",
				open[:split], open[split:]+"vH"+close[:split], close[split:],
				"vcDraft", open[:split], open[split:]+"q"+close[:split], close[split:])
		})
	}
}

func TestTerminalPasteAfterEscape(t *testing.T) {
	const open, close = "\x1b[200~", "\x1b[201~"
	const paste = open + "abc\rdef" + close
	const highlight = open + "vH" + close
	for _, tc := range []struct {
		name   string
		chunks []string
	}{
		{"one read", []string{"vcDraft\x1b" + paste + highlight + "vcNew"}},
		{"ready reads", []string{"vcDraft", "\x1b", paste, highlight, "vcNew"}},
		{"normal mode", []string{"\x1b", highlight, "\x1b" + highlight + "vcNew"}},
		{"adjacent pastes", []string{"vcDraft" + paste + "\x1b" + highlight + paste + "vcNew"}},
		{"both Escs at end", []string{"vcDraft\x1b\x1b", paste[1:] + "\x1b\x1b", highlight[1:] + "vcNew"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkReadyDraft(t, "New", tc.chunks...)
		})
	}
	for split := 1; split < len(open); split++ {
		t.Run(fmt.Sprintf("after byte %d", split), func(t *testing.T) {
			checkReadyDraft(t, "New",
				"vcDraft", "\x1b", open[:split], open[split:]+"abc\rdef"+close[:split], close[split:],
				"\x1b"+open[:split], open[split:]+"vH"+close[:split], close[split:]+"vcNew")
		})
	}
}

func TestTerminalControls(t *testing.T) {
	m := checkReadyDraft(t, "A", "\x1b[", "C\x1bOC\x1b[D", "vcA", "\x1b")
	if m.draft.Quote != "a" {
		t.Fatalf("arrows selected %q, want second letter", m.draft.Quote)
	}
	checkReadyDraft(t, "Draft", "vcDraft\x1b[20")
}

func TestTerminalExtendedControls(t *testing.T) {
	// The editor may leave disambiguation enabled, with lock bits and
	// explicit event types. Keep even the longer presses across reads.
	checkReadyDraft(t, "New", "vcDraft\x1b[27u", "vcNew")
	checkReadyDraft(t, "New", "vcDraft\x1b[27;193:1", "uvcNew")
	m := checkReadyDraft(t, "A B", "\x1b[1;129:1C\x1b[1;129:3CvcAक्त",
		"\x1b[127;1:1", "u\x1b[127;1:3u\x1b[32uX\x1b[104;5uB\x1b[9u")
	if !m.threads || m.draft.Quote != "a" {
		t.Fatalf("Tab focus %v, selected %q; want discussion and second letter", m.threads, m.draft.Quote)
	}

	// Releases, repeats, other shortcuts and protocol replies must not
	// discard, send or edit the draft. Inside a paste even presses are text.
	const controls = "\x1b[27u\x1b[99;5u\x1b[13u"
	checkReadyDraft(t, "Draft"+controls,
		"\x1b[118;3u\x1b[104;2u\x1b[0;;118:72uvcDraft",
		"\x1b[27;1:3u\x1b[99;5:3u\x1b[13;1:3u\x1b[13;1:2u\x1b[13;2u",
		"\x1b[27;3u\x1b[99;6u\x1b[?1u\x1b[13;1;120u\x1b[13;1:1:3u",
		"\x1b[200~"+controls+"\x1b[201~")
}

func TestTerminalReportedText(t *testing.T) {
	checkReadyDraft(t, "Hi! Å中\ue046",
		"vc\x1b[27;2;", "72~i\x1b[27;2;33~\x1b[27;2;32~\x1b[27;2;197~\x1b[27;1;20013~\x1b[27;1;57414~")
	checkReadyDraft(t, "Hi! Éक्",
		"\x1b[118u\x1b[99u\x1b[104;2u\x1b[105u\x1b[49:33;2u\x1b[32u",
		"\x1b[233:201:101;130:1", ";201u\x1b[0;;2325:2381u")
	checkReadyDraft(t, "New", "vcDraft\x1b[27;1;27~vcNew!\x1b[27;5;104~")
}

func TestTerminalReportedHighlight(t *testing.T) {
	for _, keys := range []string{"v\x1b[27;2;72~", "\x1b[118u\x1b[104:72;2;72u"} {
		m := localModel(t, "passage")
		var input terminalInput
		input.frame([]byte(keys), true, &inputRead{})
		for _, key := range input.events {
			deliver(t, m, key)
		}
		if th := m.current(); th == nil || th.Anchor.Quote != "p" || len(th.Messages) != 0 {
			t.Fatalf("highlight with %q: %+v", keys, th)
		}
	}
}

func TestTerminalReportedNonCommands(t *testing.T) {
	const reports = "\x1b[27;2;72~\x1b[27;5;99~\x1b[13u"
	checkReadyDraft(t, "Draft"+reports,
		"\x1b[0;;118:72u\x1b[118;3u\x1b[27;3;118~\x1b[27;2;72~vcDraft",
		"\x1b[27;5;120~\x1b[27;2;13~\x1b[27;1;13;99~\x1b[27;0;13~",
		"\x1b[27;2;55296~\x1b[27;2;1114112~\x1b[118;1:3;118u\x1b[0;;113:13u",
		"\x1b[200~"+reports+"\x1b[201~")
}

func TestTerminalExtendedQuit(t *testing.T) {
	for _, quit := range []string{"\x1b[99;5u", "\x1b[99;133:1u", "\x1b[27;5;99~"} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		defer w.Close()
		// Leave the pipe open without a legacy Ctrl-C fallback.
		if _, err := io.WriteString(w, "vcDraft"+quit); err != nil {
			t.Fatal(err)
		}
		input := &terminalInput{File: r}
		checkTerminalDraft(t, input, input, "Draft")
	}
}

func TestTerminalExtendedSubmit(t *testing.T) {
	for _, enter := range []string{"\x1b[13u", "\x1b[57414;193:1u", "\x1b[106;5u", "\x1b[27;1;13~", "\x1b[27;5;106~"} {
		m := localModel(t, "passage")
		var input terminalInput
		input.frame([]byte("vcDraft\x1b[13;1:3u text"+enter), true, &inputRead{})
		for _, key := range input.events {
			deliver(t, m, key)
		}
		thread := m.current()
		if thread == nil || len(thread.Messages) != 1 || thread.Messages[0].Body != "Draft text" {
			t.Fatalf("submit with %q: %+v", enter, thread)
		}
	}
}

func TestTerminalRefusedInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []string
	}{
		{"request", []string{"QJo\r- item\r"}},
		{"control after shortcut", []string{"r\t-"}},
		{"reported shortcut", []string{"\x1b[81u\x1b[45u"}},
		{"split shortcut", []string{"\x1b[8", "1u\r-"}},
		{"split trailing command", []string{"QJo\r\x1b[4", "5u"}},
		{"paste and arrows", []string{"+" + pasteStart + "-\r\x03" + pasteEnd + "\x1b[A-"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := discussion(t, "Question")
			enterField(t, m, "=Jo")
			deliver(t, m, runes("x"))
			sendTerminalReads(t, m, append(tc.chunks, "?")...)
			if th := m.current(); th.Assignee != "Jo" || th.Status != "resolved" || m.draft != nil || m.ctx.Err() != nil {
				t.Fatalf("refused input acted: assignee=%q status=%q draft=%+v quit=%v", th.Assignee, th.Status, m.draft, m.ctx.Err())
			}
			if !m.help {
				t.Fatal("next read was consumed by refused input")
			}
			sendTerminalReads(t, m, "?-")
			if m.current().Assignee != "" {
				t.Fatal("independent unassignment ignored")
			}
		})
	}
}

func TestTerminalInputDuringSave(t *testing.T) {
	for _, tc := range []struct {
		name, before, keys string
	}{
		{"draft", "rAnswer", "\rQJo\r- item"},
		{"decision", "p", "y\x1b[43u\x1b[45u"},
		{"grouped shortcut", "", "x+\x1b[45u"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := discussion(t, "Question")
			enterField(t, m, "=Jo")
			if tc.before == "p" {
				enterField(t, m, "+New passage")
				deliver(t, m, runes("p"))
				deliver(t, m, runes("r"))
			} else if tc.before != "" {
				deliver(t, m, runes(tc.before))
			}
			var in terminalInput
			in.frame([]byte(tc.keys), true, &inputRead{frame: m.display.Load()})
			_, save := m.Update(in.events[0])
			if save == nil {
				t.Fatal("expected submission")
			}
			for _, event := range in.events[1 : len(in.events)-1] {
				deliver(t, m, event)
			}
			deliver(t, m, save())
			deliver(t, m, in.events[len(in.events)-1])
			if m.current().Assignee != "Jo" {
				t.Fatal("refused text from the same read cleared the assignment")
			}
			sendTerminalReads(t, m, "-")
			if m.current().Assignee != "" {
				t.Fatal("independent unassignment ignored")
			}
		})
	}
}

func TestTerminalRefusalBoundaries(t *testing.T) {
	checkReadyDraft(t, "new", "QJo\r\x1b[4", "5uvcnew")
	checkReadyDraft(t, "new", "QJo\r\xc3", "\xa9vcnew")
	checkReadyDraft(t, "new", "QJo\r\x1b[20", "0~", strings.Repeat("vH\r\x03", 60),
		strings.Repeat("vH\r\x03", 60), "\x1b[20", "1~vcnew")
	m := localModel(t, "passage")
	sendTerminalReads(t, m, "QJo\r\x1b[99;5u")
	if m.ctx.Err() == nil {
		t.Fatal("refused input swallowed Ctrl+C")
	}
}

// Queue multiple reads before dispatch to exercise decoder read-ahead too.
func sendTerminalReads(t *testing.T, m *model, chunks ...string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	in := &terminalInput{File: r, model: m}
	var buf [256]byte
	count := 0
	for _, chunk := range chunks {
		if _, err := io.WriteString(w, chunk); err != nil {
			t.Fatal(err)
		}
		n, err := in.Read(buf[:])
		if err != nil {
			t.Fatal(err)
		}
		count += n
	}
	for range count {
		deliver(t, m, in.decode(m, tea.KeyMsg{Type: tea.KeyNull}))
	}
}

func TestTerminalPasteBursts(t *testing.T) {
	const open, close = "\x1b[200~", "\x1b[201~"
	const text = "\x1b\x1b[A\x03\x7f\x00\r\n\ufffd"
	checkReadyDraft(t, "AB"+text+"CD",
		"vcA"+open+"B"+close+open, open[:1], text[1:]+close+open+close+"C"+open+"D"+close)
	checkReadyDraft(t, "A"+strings.Repeat("bc", 36)+"D", "vcA",
		strings.Repeat(open+"b"+close+"c", 12), strings.Repeat(open+"b"+close+"c", 12),
		strings.Repeat(open+"b"+close+"c", 12)+"D")
}

// Datagrams force separate reads while keeping the continuation ready for
// poll. The pipe harness writes only after Read returns.
func checkReadyDraft(t *testing.T, body string, chunks ...string) *model {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := os.NewFile(uintptr(fds[0]), "input")
	w := os.NewFile(uintptr(fds[1]), "keys")
	defer r.Close()
	defer w.Close()
	for _, chunk := range append(chunks, "\x03") {
		if _, err := io.WriteString(w, chunk); err != nil {
			t.Fatal(err)
		}
	}
	input := &terminalInput{File: r}
	return checkTerminalDraft(t, input, input, body)
}

func checkTerminalDraft(t *testing.T, stream io.Reader, input *terminalInput, body string) *model {
	t.Helper()
	m := localModel(t, "passage")
	input.model = m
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
	if m.task != "" || m.savedOp != "" {
		t.Fatalf("pasted commands triggered a write: %q / %q", m.task, m.savedOp)
	}
	if _, err := os.Stat(m.target + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("pasted commands initialized a review")
	}
	return m
}
