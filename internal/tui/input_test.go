//go:build !windows

package tui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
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

// The byte-decoding fixtures stop when Ctrl+C opens the warning, without
// supplying the answer that a real user would read from the rendered prompt.
func (m inputModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.model.Update(msg)
	if m.quitDraft != nil {
		return m, tea.Quit
	}
	return m, cmd
}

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

	// Ctrl+J, Ctrl+P, Ctrl+N and Ctrl+L from kitty and xterm modifyOtherKeys.
	for _, keys := range []struct{ newline, up, down, view string }{
		{"\x1b[106;5u", "\x1b[112;5u", "\x1b[110;5u", "\x1b[108;5u"},
		{"\x1b[27;5;106~", "\x1b[27;5;112~", "\x1b[27;5;110~", "\x1b[27;5;108~"},
	} {
		m := checkReadyDraft(t, "A1\nB2", "vcA"+keys.newline+"B"+keys.up+"1"+keys.down+"2"+keys.view)
		if m.modeName() != "Focus" {
			t.Fatalf("view key %q left the draft in %s", keys.view, m.modeName())
		}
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
	for _, enter := range []string{"\x1b[13u", "\x1b[57414;193:1u", "\x1b[27;1;13~"} {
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

func TestTerminalCompareOverReply(t *testing.T) {
	for _, f6 := range []string{"\x1b[17~", "\x1b[57369u"} {
		m := discussion(t, "Question")
		sendTerminalReads(t, m, "rUnsent", f6)
		if m.compare == nil || !m.compare.shown {
			t.Fatalf("F6 (%q) did not open comparison", f6)
		}
		sendTerminalReads(t, m, f6, " text")
		if m.draft == nil || m.draft.Body != "Unsent text" {
			t.Fatal("F6 did not resume the reply")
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

func inputWorkspace(t *testing.T) *model {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires a supported workspace filesystem")
	}
	privateHome(t)
	peer := discussion(t, "Question")
	enterField(t, peer, "=Jo")
	root, err := filepath.EvalSymlinks(filepath.Dir(peer.target))
	if err != nil {
		t.Fatal(err)
	}
	if err := project.Init(root, []string{filepath.Base(peer.target)}); err != nil {
		t.Fatal(err)
	}
	client, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w := &workspaceState{client: client, target: root, author: "Ada"}
	t.Cleanup(w.close)
	m := w.open("", "")
	t.Cleanup(m.cancel)
	m.navigate(m.query()())
	if m.nav.selected() == nil {
		t.Fatal("missing document")
	}
	return m
}

func openInputDocument(t *testing.T, nav *model, enter tea.Msg) *model {
	t.Helper()
	_, quit := nav.Update(enter)
	requireQuit(t, quit)
	m := nav.next
	t.Cleanup(m.cancel)
	v, err := m.bound.Read(m.ctx)
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, m, watchedView{view: v})
	return m
}

func TestTerminalInputDuringBookmark(t *testing.T) {
	for _, tc := range []struct {
		name, keys       string
		beforeCompletion int
		coalesced        bool
	}{
		{"request", "bQJo\r- item\r", 1, false},
		{"follow", "bF\x1b[45u", 1, false},
		{"reported follow", "b\x1b[70u\x1b[45u", 2, false},
		{"message edit", "mbE\x1b[27u-", 1, false},
		{"pending refresh", "bF\x1b[45u", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := openInputDocument(t, inputWorkspace(t), tea.KeyMsg{Type: tea.KeyEnter})
			var check tea.Cmd
			if tc.coalesced {
				check = m.refresh()
			}
			var in terminalInput
			in.frame([]byte(tc.keys), true, &inputRead{})
			_, cmd := m.Update(in.events[0])
			if !tc.coalesced {
				check = cmd
			}
			if check == nil || m.share == nil {
				t.Fatal("missing bookmark check")
			}
			for _, event := range in.events[1:tc.beforeCompletion] {
				deliver(t, m, event)
			}
			deliver(t, m, check())
			for _, event := range in.events[tc.beforeCompletion:] {
				deliver(t, m, event)
			}
			if len(m.work.personal.Bookmarks) != 1 || m.current().Assignee != "Jo" || m.draft != nil || m.find.dialog != nil {
				t.Fatalf("blocked text acted: %s", m.View())
			}
			if m.panel != nil {
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			}
			sendTerminalReads(t, m, "-")
			if m.current().Assignee != "" {
				t.Fatal("independent unassignment ignored")
			}
		})
	}
}

func TestTerminalInputHandoff(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		draft               bool
	}{
		{"paste", pasteStart, "x" + pasteEnd, false},
		{"split opener", "\x1b[20", "0~x" + pasteEnd, false},
		{"delayed opener", "\x1b", "[200~x" + pasteEnd, false},
		{"standalone escape", "\x1b", "", false},
		{"split closer", pasteStart + "private\x1b[20", "1~", true},
		{"queued keys", "x" + pasteStart + "private", "tail" + pasteEnd, true},
		{"split reported command", "\x1b[12", "0u", false},
		{"split mouse report", "\x1b[M", "xxx", false},
		{"split rune", "\xc3", "\xa9", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nav := inputWorkspace(t)
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			in := &terminalInput{File: r, model: nav}
			read := func(chunk string) int {
				t.Helper()
				if _, err := io.WriteString(w, chunk); err != nil {
					t.Fatal(err)
				}
				var buf [256]byte
				n, err := in.Read(buf[:])
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
			dispatch := func(chunk string) {
				t.Helper()
				for range read(chunk) {
					deliver(t, in.model, in.decode(in.model, tea.KeyMsg{Type: tea.KeyNull}))
				}
			}
			if read("\r"+tc.before) == 0 {
				t.Fatal("missing Enter")
			}
			m := openInputDocument(t, nav, in.decode(nav, tea.KeyMsg{Type: tea.KeyNull}))
			in = in.handoff(m)
			if tc.draft {
				deliver(t, m, runes("r"))
				dispatch(tc.after + "new")
			} else {
				dispatch(tc.after + "rnew")
			}
			if m.current().Status != "open" || m.draft == nil || m.draft.Body != "new" {
				t.Fatalf("old input acted in document: %s", m.View())
			}

			// Return directly from a draft or cancel it and press W.
			// The rest of a paste must not quit the tree.
			if tc.draft {
				dispatch("\x17" + pasteStart + "private")
			} else {
				dispatch("\x1b[27uW" + pasteStart + "private")
			}
			tree := m.next
			t.Cleanup(tree.cancel)
			in = in.handoff(tree)
			dispatch("q\x03" + pasteEnd + "?")
			if tree.ctx.Err() != nil || !tree.help {
				t.Fatal("pasted controls acted in navigator or ate independent help command")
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

func TestTerminalQuestionPasteAndKeys(t *testing.T) {
	source := designQuestion("choice", "approve", "recommend: yes\n") + designQuestion("reason", "clarify", "")
	m := presentView(t, planView(session.View{DocumentID: "doc"}, source))
	const commands = "qVSefy\r\n\x03\x1b[2J\x1b[B \x0b"
	sendTerminalReads(t, m, "Pa"+pasteStart+commands+pasteEnd, "\r")
	if !m.editingAnswer() || len(m.batch.answer.Picks) != 0 || len(m.batch.comments) != 0 || m.batch.prompt != "" {
		t.Fatal("paste selected or queued a choice")
	}
	sendTerminalReads(t, m, "\x1b[B \r", "naText", pasteStart+commands+pasteEnd, "\r")
	if len(m.batch.comments) != 1 || m.batch.comments[0].Answer.Value.Data != false ||
		!m.editingAnswer() || m.batch.answer.Text != "Text"+commands || !strings.Contains(m.View(), "Invalid text") {
		t.Fatal("real key decoding lost typed data or accepted a multiline value")
	}
	sendTerminalReads(t, m, "\x15OK\t", "eVsfq\x0a", pasteStart+commands+pasteEnd)
	if m.batch.answer.Body != "eVsfq\n"+commands || m.batch.prompt != "" || m.ctx.Err() != nil || m.task != "" {
		t.Fatal("text or paste triggered commands")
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
	if m.quitDraft == nil || m.draft == nil || m.draft.Body != body {
		t.Fatalf("got draft %+v at quit warning, want body %q", m.draft, body)
	}
	if m.task != "" || m.savedOp != "" {
		t.Fatalf("pasted commands triggered a write: %q / %q", m.task, m.savedOp)
	}
	if _, err := os.Stat(m.target + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("pasted commands initialized a review")
	}
	return m
}
