//go:build darwin || linux

package tui

import (
	"errors"
	"strconv"
	"syscall"
	"testing"

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestLivePassRestoreRead(t *testing.T) {
	passHome(t)
	m := connectedModel(t, connectedView("one", "Original"))
	deliver(t, m, runes("OKS"))
	code := m.compare.saving.code
	deliver(t, m, runes("y"))
	deliver(t, m, connectionMsg{false})
	for _, grouped := range []bool{true, false} {
		read := &inputRead{}
		if grouped {
			deliver(t, m, inputKey{runes("RX"), read, read})
		} else {
			deliver(t, m, inputKey{runes("R"), read, read})
			deliver(t, m, inputKey{tea.KeyMsg{Type: tea.KeyEnter}, read, read})
			deliver(t, m, inputKey{runes("X"), read, read})
		}
		requireScreen(t, m, "Reconnect before restoring", "Baseline: available")
		if _, _, err := preferences.UnlockPass("doc", "", "Jo", code); err != nil {
			t.Fatal("refused restore deleted the encrypted pass")
		}
	}
	deliver(t, m, runes("F"))
	requireScreen(t, m, "Full current document")
}

func TestLivePassGroupedCodeOpensRestore(t *testing.T) {
	passHome(t)
	m := connectedModel(t, connectedView("one", "Original"))
	deliver(t, m, runes("OKS"))
	code := m.compare.saving.code
	deliver(t, m, runes("y"))
	other := connectedModel(t, connectedView("two", "Later"))
	deliver(t, other, runes("OR"+code))
	deliver(t, other, tea.KeyMsg{Type: tea.KeyEnter})
	requireScreen(t, other, "Restore comparison pass?", "Saved on another listener")
	deliver(t, other, runes("y"))
	requireScreen(t, other, "Pass: restored", "Change 1/1")
}

func TestLivePassDiscardAfterUncertainSave(t *testing.T) {
	home := passHome(t)
	v := connectedView("one", "Original")
	writer := connectedModel(t, v)
	deliver(t, writer, runes("OKS"))
	code := writer.compare.saving.code
	deliver(t, writer, runes("y"))
	requireScreen(t, writer, "Pass saved encrypted")

	// Deliver the committed handle with a late directory sync error to a
	// session without a previous save. X must remove the encrypted record.
	m := connectedModel(t, v)
	deliver(t, m, runes("OKu"))
	m.passSaveResult(writer.live.passStorage, errors.Join(preferences.ErrRecoveryUncertain, syscall.EIO))
	requireScreen(t, m, "durability uncertain", "keep the code")
	deliver(t, m, runes("u"))
	requireScreen(t, m, "durability uncertain", "keep the code")
	deliver(t, m, runes("X"))
	requireScreen(t, m, "Pass discarded", "Baseline: missing")
	if passFiles(t, home, "passes") != 0 {
		t.Fatal("discard left an encrypted pass behind")
	}
	deliver(t, m, runes("R"))
	deliver(t, m, runes(code))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	requireScreen(t, m, "Cannot restore")
}

func TestLivePassRefusesUnrestorableReplacement(t *testing.T) {
	for _, reason := range []string{"too many fingerprints", "duplicate ID", "invalid revision"} {
		t.Run(reason, func(t *testing.T) {
			passHome(t)
			m := connectedModel(t, connectedView("one", "Original"))
			deliver(t, m, runes("OKS"))
			code := m.compare.saving.code
			deliver(t, m, runes("y"))
			requireScreen(t, m, "Pass saved encrypted")

			v := connectedView("one", "Later")
			var th session.Thread
			th.ID, th.Status = "thread", "resolved"
			switch reason {
			case "too many fingerprints":
				// The thread itself adds one more record. The encrypted
				// payload still fits the storage limit.
				th.Messages = make([]review.Message, review.MaxSharedRecords)
				for i := range th.Messages {
					th.Messages[i].ID = strconv.Itoa(i)
				}
			case "duplicate ID":
				th.Messages = []review.Message{{ID: th.ID}}
			case "invalid revision":
				v.Revision = "invalid"
			}
			v.Threads = []session.Thread{th}
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, runes("uKS"))
			requireScreen(t, m, "Not saved", "Baseline: available")
			if m.live.pass.markdown != "Later" {
				t.Fatal("save refusal lost the in-memory pass")
			}

			other := connectedModel(t, connectedView("two", "Later"))
			deliver(t, other, runes("OR"))
			deliver(t, other, runes(code))
			deliver(t, other, tea.KeyMsg{Type: tea.KeyEnter})
			requireScreen(t, other, "Restore comparison pass?")
			deliver(t, other, runes("y"))
			if other.live.pass == nil || other.live.pass.markdown != "Original" {
				t.Fatal("save refusal replaced the earlier pass")
			}
			deliver(t, m, runes("X"))
			requireScreen(t, m, "Pass discarded")
		})
	}
}
