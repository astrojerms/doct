package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestPresencePaletteRequiresLiveHumanConsent(t *testing.T) {
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	local := localModel(t, "offline")
	agent := actorModel(t, "reader")
	agent.view.Actor.Agent = true
	for _, m := range []*model{local, agent} {
		deliver(t, m, runes("?"))
		if strings.Contains(m.View(), "Join presence") {
			t.Fatal(m.View())
		}
		deliver(t, m, esc)
		enterField(t, m, ":presence")
		if !strings.Contains(m.View(), "No commands") {
			t.Fatal(m.View())
		}
		deliver(t, m, runes("y"))
		if m.presence.open || m.presence.done != nil {
			t.Fatal("unsupported presence command accepted consent")
		}
	}
	m := actorModel(t, "reader")
	enterField(t, m, ":live participants")
	if !strings.Contains(m.View(), "No commands") {
		t.Fatal("non-participant offered a list")
	}
	deliver(t, m, runes("y"))
	if m.presence.open || m.presence.done != nil {
		t.Fatal("unsupported list command accepted consent")
	}
	deliver(t, m, esc)
	enterField(t, m, ":join presence")
	before := &inputRead{frame: m.display.Load()}
	if got := flushProposal(t, m); !strings.Contains(got, "Name: Alice") || !strings.Contains(got, "Visible to participants") ||
		strings.Contains(got, "Fake") || strings.Contains(got, "Unverified") {
		t.Fatal(got)
	}
	deliver(t, m, inputKey{runes("y"), before, before})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("y")})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("\r\nq")})
	deliver(t, m, esc)
	if m.presence.done != nil || m.ctx.Err() != nil || !strings.Contains(m.View(), "Cancelled") {
		t.Fatal("queued or pasted key consented before or instead of a deliberate join")
	}
}

func presenceUpdates(t *testing.T, m *model) func() tea.Msg {
	t.Helper()
	events := make(chan tea.Msg, 4)
	m.send = func(msg tea.Msg) { events <- msg }
	return func() tea.Msg {
		t.Helper()
		select {
		case msg := <-events:
			return msg
		case <-time.After(4 * time.Second):
			t.Fatal("missing presence update")
			return nil
		}
	}
}

func TestPresenceLiveListAndLeave(t *testing.T) {
	for _, workspace := range []bool{false, true} {
		t.Run(fmt.Sprintf("workspace=%t", workspace), func(t *testing.T) {
			t.Setenv("DOCT_TOKEN", "")
			t.Setenv("DOCT_ORIGIN", "")
			path, id := "/api/presence", ""
			if workspace {
				path, id = "/d/A/api/presence", "A"
			}
			lease := strings.Repeat("e", 64)
			requests := make(chan string, 4)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if workspace && r.URL.Path == "/d/A/api/document" && r.Method == http.MethodGet {
					fmt.Fprint(w, `{"path":"plan.md","document_id":"A","instance":"live","revision":"r","markdown":"same","threads":[]}`)
					return
				}
				var req session.PresenceRequest
				if r.URL.Path != path || r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil ||
					req.DocumentID == nil || *req.DocumentID != id || req.Instance != "live" {
					t.Error("unexpected request outside the selected live binding")
					w.WriteHeader(400)
					return
				}
				requests <- req.Op
				result := session.PresenceResult{Instance: "live", DocumentID: id}
				switch {
				case req.Op == "join" && req.Name == "sam" && req.Lease == "":
					result.Lease = lease
					result.Participants = []session.Participant{{Name: "sam"}, {Name: "You: Eve"}, {Name: "sam", Self: true},
						{Name: strings.Repeat("界", 26) + "You: Zee"}, {Name: "Last"}}
				case req.Op == "leave" && req.Name == "" && req.Lease == lease:
				default:
					t.Error("wrong operation or identity")
				}
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(result)
			}))
			defer s.Close()
			var m *model
			if workspace {
				m = testWorkspace(t, s.URL).open("#document?document=A", "")
				v, err := m.bound.Read(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				deliver(t, m, watchedView{view: v})
			} else {
				m = newModel(t.Context(), s.URL, "sam")
				m.streaming = true
				deliver(t, m, snapshotMsg{view: session.View{Path: "plan.md", Instance: "live", Revision: "r", Markdown: "same"}})
			}
			defer m.cancel()
			next := presenceUpdates(t, m)
			deliver(t, m, runes("v$"))
			enterField(t, m, ":presence")
			screen := flushProposal(t, m)
			if !strings.Contains(screen, "Name: sam") || !strings.Contains(screen, "Visible to participants") || !strings.Contains(screen, "Unverified name") {
				t.Fatal(screen)
			}
			// Holding Enter repeats in separate reads after the disclosure was painted.
			for _, key := range []tea.KeyType{tea.KeyEnter, tea.KeyEnter, tea.KeyEnter, tea.KeyCtrlJ} {
				read := &inputRead{frame: m.display.Load()}
				deliver(t, m, inputKey{tea.KeyMsg{Type: key}, read, read})
				if m.presence.done != nil || len(requests) != 0 || !strings.Contains(m.View(), "Join presence?") {
					t.Fatalf("repeated %s consented without y:\n%s", key, m.View())
				}
			}
			if !strings.Contains(screen, "y join") {
				t.Fatal(screen)
			}
			deliver(t, m, runes("y"))
			joined := next()
			deliver(t, m, joined)
			deliver(t, m, tea.WindowSizeMsg{Width: 22, Height: 6})
			if v := m.View(); !strings.Contains(v, "Joined · Unverified\nYou: sam\n  • sam\n  • You: Eve") || strings.Contains(v, lease) {
				t.Fatal(v)
			}
			deliver(t, m, runes("G"))
			if v := m.View(); !strings.Contains(v, "  │ ") || !strings.Contains(v, "  • Last") || strings.Contains(v, "\nYou:") {
				t.Fatal(v)
			}
			for row := range strings.SplitSeq(m.View(), "\n") {
				if uniseg.StringWidth(row) > 22 {
					t.Fatal(row)
				}
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			if m.mark == nil || !strings.Contains(m.View(), "Selection") && !workspace {
				t.Fatal("lost selection")
			}
			if workspace {
				_, quit := m.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
				requireQuit(t, quit)
				defer m.next.cancel()
				<-m.presence.done
				deliver(t, m.next, joined)
				if strings.Contains(m.next.View(), "Eve") || m.next.presence.done != nil {
					t.Fatal("workspace navigator inherited participation")
				}
			} else {
				enterField(t, m, ":leave presence")
				deliver(t, m, joined)
				deliver(t, m, next())
				if !strings.Contains(m.View(), "Left presence") || m.mark == nil || m.presence.list != nil {
					t.Fatal(m.View())
				}
			}
			if len(requests) != 2 || <-requests != "join" || <-requests != "leave" {
				t.Fatal("navigation added requests or left a live lease")
			}
		})
	}
}

func TestPresenceLeaveWhileReviewBlocked(t *testing.T) {
	for _, stage := range []string{"saved", "reload during leave", "saving", "workspace link"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var m *model
				if stage == "workspace link" {
					m = workspaceReply(t, "https://localhost", &session.Actor{Name: "Alice", Role: "commenter"})
					deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				} else {
					m = actorModel(t, "commenter")
				}
				defer m.cancel()
				next := presenceUpdates(t, m)
				var requests []string
				m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
					requests = append(requests, op)
					if op == "leave" && (ctx.Err() != nil || lease != "original") {
						t.Error("leave did not retire the active lease")
					}
					return session.PresenceResult{Lease: "original", Participants: []session.Participant{{Name: "Alice", Self: true}}}, nil
				})
				deliver(t, m, next())
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				enter := tea.KeyMsg{Type: tea.KeyEnter}
				if stage == "workspace link" {
					if _, check := m.Update(runes("L")); check == nil || m.share == nil {
						t.Fatal("missing link check")
					}
				} else {
					deliver(t, m, runes("rOnce"))
					if _, send := m.Update(enter); send == nil || m.task != "reply" {
						t.Fatal("missing reply")
					}
					if stage != "saving" {
						if _, refresh := m.Update(appliedMsg{post: m.draftPost}); refresh == nil {
							t.Fatal("missing refresh after successful reply")
						}
					}
				}
				if stage != "saving" {
					m.Update(snapshotMsg{err: session.ErrSnapshotInterrupted})
				}
				time.Sleep(session.PresenceInterval)
				late := next() // The independent renewal succeeded before the user left.
				deliver(t, m, tea.KeyMsg{Type: tea.KeyF8, Paste: true})
				if m.presence.stop == nil {
					t.Fatal("paste left presence")
				}
				switch stage {
				case "saving", "workspace link":
					if !strings.Contains(m.View(), "F8 leave") {
						t.Errorf("blocked review hid opt-out:\n%s", m.View())
					}
					deliver(t, m, tea.KeyMsg{Type: tea.KeyF8})
				default:
					deliver(t, m, runes(":"))
					if v := m.View(); !strings.Contains(v, "Leave presence") || strings.Contains(v, "Reply") || strings.Contains(v, "Join presence") {
						t.Fatalf("expected leave-only palette during refresh:\n%s", v)
					}
					deliver(t, m, runes("leave presence"))
					if stage == "reload during leave" {
						deliver(t, m, snapshotMsg{view: m.view})
					}
					deliver(t, m, enter)
				}
				if m.presence.stop != nil || m.presence.list != nil || !strings.Contains(m.View(), "Leaving…") {
					t.Fatalf("did not stop locally:\n%s", m.View())
				}
				deliver(t, m, late)
				deliver(t, m, next())
				if stage == "saving" {
					if m.draft == nil || m.draft.Body != "Once" || m.task != "reply" {
						t.Fatal("leave disturbed the pending reply")
					}
					m.Update(appliedMsg{post: m.draftPost})
				}
				if stage == "workspace link" {
					if m.share == nil {
						t.Fatal("leave cancelled the workspace link check")
					}
				} else {
					if stage != "reload during leave" {
						enterField(t, m, ":join presence")
						deliver(t, m, runes("rx"))
						if m.savedOp != "reply" || m.draft != nil || m.task != "" || m.presence.open {
							t.Fatal("leave unlocked review actions before reload")
						}
						deliver(t, m, snapshotMsg{view: m.view})
					}
					if v := m.View(); !strings.Contains(v, "Saved reply") || m.savedOp != "" || m.syncing {
						t.Fatalf("lost the reply receipt after reload:\n%s", v)
					}
				}
				deliver(t, m, late)
				time.Sleep(session.PresenceTTL)
				if m.presence.done != nil || m.presence.list != nil || strings.Join(requests, ",") != "join,refresh,leave" {
					t.Fatalf("leave did not survive a late result: %v", requests)
				}
			})
		})
	}
}

func TestPresenceRenewalDoesNotTouchDraftOrReadState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := actorModel(t, "commenter")
		defer m.cancel()
		next := presenceUpdates(t, m)
		var calls atomic.Int32
		m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
			n := calls.Add(1)
			if n == 1 && (op != "join" || lease != "") || n > 1 && (op != "refresh" || lease != "original") {
				t.Errorf("unexpected %s", op)
			}
			if n == 1 || n == 3 {
				name := "Lee"
				if n == 3 {
					name = "Kai"
				}
				return session.PresenceResult{Lease: "original", Participants: []session.Participant{{Name: "Alice", Self: true}, {Name: name}}}, nil
			}
			return session.PresenceResult{}, session.ErrPresenceInterrupted
		})
		deliver(t, m, next())
		v := m.view
		v.Markdown, v.Revision = "Revised", "revised"
		deliver(t, m, snapshotMsg{view: v})
		if got := m.View(); !strings.Contains(got, "You: Alice") || !strings.Contains(got, "Lee") || strings.Contains(got, "Unverified") {
			t.Fatal(got)
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		deliver(t, m, runes("rprivate"))
		deliver(t, m, tea.KeyMsg{Type: tea.KeyLeft})
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal("input caused a renewal")
		}
		for _, want := range []string{"Disconnected", "Joined"} {
			time.Sleep(session.PresenceInterval)
			deliver(t, m, next())
			if !strings.Contains(m.View(), want) || m.loading || m.syncing || m.draft.Body != "private" || m.draft.tail != 1 ||
				m.draft.ID != "t" || m.draft.stale || !m.unread(m.current()) {
				t.Fatalf("renewal changed the review:\n%s", m.View())
			}
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		enterField(t, m, ":live participants")
		if v := m.View(); !strings.Contains(v, "Kai") || strings.Contains(v, "Lee") {
			t.Fatal(v)
		}
		deadline := time.Now().Add(session.PresenceTTL)
		for time.Now().Before(deadline) {
			time.Sleep(session.PresenceInterval)
			deliver(t, m, next())
			if strings.Contains(m.View(), "Kai") || time.Now().Before(deadline) && !strings.Contains(m.View(), "Disconnected") {
				t.Fatal(m.View())
			}
		}
		if !strings.Contains(m.View(), "Presence ended") || m.presence.done != nil {
			t.Fatal("outage silently renewed or resumed expired participation")
		}
	})
}

func TestPresenceStopsRenewingOnEitherClock(t *testing.T) {
	for _, moving := range []string{"wall", "monotonic"} {
		t.Run(moving, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := session.PresenceNow()
				clock := func() session.PresenceTime { return now }
				call := func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
					if op != "join" {
						t.Fatalf("sent %s after a minute of silence", op)
					}
					return session.PresenceResult{Lease: "original"}, nil
				}
				publish := func(msg presenceMsg) {
					if moving == "wall" {
						now.Wall = now.Wall.Add(session.PresenceTTL)
					} else {
						now.Now = now.Now.Add(session.PresenceTTL)
					}
				}
				if last := maintainPresence(t.Context(), call, publish, clock); last.status != "Presence ended" {
					t.Fatalf("expired participation: %s", last.status)
				}
			})
		})
	}
}

func TestPresenceDelayedRefreshCannotExtendExpiredLease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p presenceState
		var messages []presenceMsg
		var renewals int
		p.start(t.Context(), func(msg tea.Msg) {
			messages = append(messages, msg.(presenceMsg))
		}, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
			if op == "refresh" {
				renewals++
				if renewals > 1 {
					return session.PresenceResult{}, session.ErrStale
				}
				// The response succeeded, but the worker didn't resume to
				// process it until the original silence deadline.
				time.Sleep(session.PresenceTTL - session.PresenceInterval)
			}
			return session.PresenceResult{Lease: "original"}, nil
		})
		<-p.done
		if renewals != 1 || len(messages) != 2 || messages[0].status != "Joined" ||
			!messages[1].finished || messages[1].status != "Presence ended" {
			t.Fatalf("late success revived expired participation: %d renewals, %+v", renewals, messages)
		}
	})
}

func TestPresenceExpiredQueuedList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := actorModel(t, "reader")
		defer m.cancel()
		next := presenceUpdates(t, m)
		m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
			if op != "join" {
				return session.PresenceResult{}, session.ErrStale
			}
			return session.PresenceResult{Lease: "old", Participants: []session.Participant{{Name: "Jo"}}}, nil
		})
		queued := next()
		time.Sleep(session.PresenceTTL)
		deliver(t, m, queued)
		if strings.Contains(m.View(), "• Jo") || m.presence.status == "Joined" {
			t.Fatal("queued list shown after expiry")
		}
	})
}

func TestPresenceCannotConfirmAReplacement(t *testing.T) {
	m := newModel(t.Context(), "http://127.0.0.1:7331", strings.Repeat("界", 36))
	m.streaming = true
	v := session.View{Revision: "r", Instance: "listener", Markdown: "plan"}
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.WindowSizeMsg{Width: 23, Height: 6})
	enterField(t, m, ":join presence")
	if screen := flushProposal(t, m); strings.Contains(screen, "y join") {
		t.Fatal("offered consent without showing the name and audience")
	}
	deliver(t, m, runes("y"))
	if m.presence.done != nil {
		t.Fatal("joined without seeing the full disclosure")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeySpace})
	if screen := flushProposal(t, m); !strings.Contains(screen, "y join") {
		t.Fatal(screen)
	}
	v.DocumentID = "initialized"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("y"))
	if m.presence.done != nil || !strings.Contains(m.View(), "Presence ended") {
		t.Fatal("a confirmation transferred to the new review")
	}
}

func TestPresenceLossDuringPaletteNavigation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := actorModel(t, "reader")
		defer m.cancel()
		next := presenceUpdates(t, m)
		m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
			if op == "join" {
				return session.PresenceResult{Lease: "old", Participants: []session.Participant{{Name: "Alice", Self: true}}}, nil
			}
			return session.PresenceResult{}, session.ErrStale
		})
		deliver(t, m, next())
		deliver(t, m, runes(":leave"))
		time.Sleep(session.PresenceInterval)
		deliver(t, m, next())
		if !strings.Contains(m.View(), "Leave presence") {
			t.Fatal("an expired lease moved the palette choice")
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if m.presence.open || m.presence.done != nil || !strings.Contains(m.View(), "Presence ended") {
			t.Fatal("a stale leave command asked to join instead")
		}
		enterField(t, m, ":join presence")
		if !strings.Contains(flushProposal(t, m), "Join presence?") {
			t.Fatal("could not explicitly rejoin")
		}
	})
}

func TestPresenceEndsAcrossIdentityChangesAndLateJoin(t *testing.T) {
	for _, change := range []string{"reviewer", "initialization", "restart", "quit"} {
		t.Run(change, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var m *model
				if change == "reviewer" {
					m = presentationModel(t)
				} else {
					m = newModel(t.Context(), "http://127.0.0.1:7331", "Jo")
					m.streaming = true
					deliver(t, m, snapshotMsg{view: session.View{Instance: "first", Revision: "same", Markdown: "same"}})
				}
				defer m.cancel()
				next := presenceUpdates(t, m)
				release := make(chan struct{})
				var left bool
				m.presence.start(m.ctx, m.send, func(ctx context.Context, op, lease string) (session.PresenceResult, error) {
					if op == "join" {
						<-release
						return session.PresenceResult{Lease: "old"}, ctx.Err()
					}
					left = op == "leave" && lease == "old" && ctx.Err() == nil
					return session.PresenceResult{}, nil
				})
				synctest.Wait()
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				switch change {
				case "reviewer":
					enterField(t, m, "AKai")
				case "quit":
					_, quit := m.Update(runes("q"))
					requireQuit(t, quit)
				default:
					v := m.view
					if change == "initialization" {
						v.DocumentID = "first"
					} else {
						v.Instance = "new listener"
					}
					deliver(t, m, snapshotMsg{view: v})
				}
				close(release)
				synctest.Wait()
				deliver(t, m, next())
				if !left || m.presence.stop != nil || m.presence.list != nil {
					t.Fatalf("late response revived presence after %s", change)
				}
			})
		})
	}
}
