//go:build linux || darwin

package editor

import "testing"

func TestModifiedKeysKeepDraftAndMode(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		chunks     []string
	}{
		{"comparison backspace", "\x04", []string{"\x1b\x7f"}},
		{"comparison save", "\x04", []string{"\x1b", "\x13"}},
		{"comparison arrow", "\x04", []string{"\x1b\x1b", "OD"}},
		{"prompt yes", "\x11", []string{"\x1by"}},
		{"prompt save", "\x12", []string{"\x1b\x13"}},
		{"edit save", "", []string{"\x1b\x13"}},
		{"edit character", "", []string{"\x1b\xe7", "\x95", "\x8c"}},
		{"edit delete", "", []string{"\x1b\x1b[3", "~"}},
		{"edit modified arrow", "", []string{"\x1b[O", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, opts := startEditor(t, "disk")
			var d decoder
			d.feed(m, []byte("draft"+tc.mode))
			page, prompt := m.page, m.prompt
			for _, chunk := range tc.chunks {
				if d.feed(m, []byte(chunk)) {
					t.Fatal("modified key quit editor")
				}
			}
			if got := string(m.draft.bytes()); got != "draftdisk" || m.page != page || m.prompt != prompt {
				t.Errorf("draft %q, comparison %t, prompt %q", got, m.page != nil, m.prompt)
			}
			checkDisk(t, opts, "disk", 0)
		})
	}
}

func TestEscapeAndAdjacentEditorInput(t *testing.T) {
	m, opts := startEditor(t, "disk")
	var d decoder
	d.feed(m, []byte("draft\x04\x1b"))
	if !d.loneEsc() {
		t.Fatal("missing standalone Escape")
	}
	d.escape(m)
	// A timed-out Escape must not turn the next real command into Alt.
	d.feed(m, []byte("\x13"))
	checkDisk(t, opts, "draftdisk", 2)

	// An Escape directly before a split paste must leave its opener intact.
	d.feed(m, []byte("!\x04\x1b\x1b"))
	d.feed(m, []byte(pasteStart[1:]+"\x13"+pasteEnd+"\x1b界X\x7fZ"))
	if got := string(m.draft.bytes()); got != "draft!\x13Zdisk" {
		t.Fatalf("draft %q", got)
	}
	checkDisk(t, opts, "draftdisk", 2)
}
