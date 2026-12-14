package review

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
)

func TestControlIdentityScope(t *testing.T) {
	owner := Access{Role: "commenter", Name: "Ben", Key: []byte("test authority")}
	for _, change := range []string{"document", "thread", "boundary", "message", "account"} {
		t.Run(change, func(t *testing.T) {
			f := managementFixture(t)
			th := &f.Threads[0]
			m := &th.Messages[1]
			f.DocumentID = strings.Repeat("d", 4096)
			th.ID = "part\x00" + strings.Repeat("t", 4096)
			f.Stamp(th, owner)
			before := f.Controls(th, owner)
			if !before[2].Manage {
				t.Fatal("owner cannot manage original message")
			}
			a := owner
			switch change {
			case "document":
				f.DocumentID += "x"
			case "thread":
				th.ID += "x"
			case "boundary":
				// These pairs collide if joined with a NUL delimiter.
				f.DocumentID += "\x00part"
				th.ID = strings.TrimPrefix(th.ID, "part\x00")
			case "message":
				m.ID += "x"
				f.History[0].Target = m.ID
			case "account":
				m.Author, a.Name = "Pat", "Pat"
			}
			if err := f.Validate(); err != nil {
				t.Fatal(err)
			}
			after := f.Controls(th, a)
			if after[2].Manage {
				t.Fatal("transplanted proof granted management")
			}
			if _, err := f.Manage("delete", m.ID, after[2].Guard, "", "", a); !errors.Is(err, ErrDenied) {
				t.Fatalf("transplanted proof on direct write: %v", err)
			}
			if _, err := f.Manage("delete", m.ID, before[2].Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
				t.Fatalf("reused message guard: %v", err)
			}
			if _, err := f.Manage("delete-thread", th.ID, before[0].Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
				t.Fatalf("reused thread guard: %v", err)
			}
		})
	}
}

// Double both the one large ID and the number of short targets. Their total
// input size doubles; hashing the ID per target would quadruple the work.
func BenchmarkDiscussionIdentity(b *testing.B) {
	for _, kind := range []string{"thread", "owner", "document", "archive"} {
		for _, n := range []int{64, 128} {
			b.Run(fmt.Sprintf("%s/%d", kind, n), func(b *testing.B) {
				f := NewFile()
				threads, messages := 1, n
				longID := strings.Repeat("x", 256*n)
				if kind == "document" || kind == "archive" {
					threads, messages = n, 1
					f.DocumentID = longID
				}
				a := Access{}
				if kind == "owner" {
					a = Access{Role: "commenter", Name: "Ben", Key: []byte("test authority")}
				}
				for range threads {
					th, err := f.Add(anchor.Anchor{Revision: digest([]byte("x")), Quote: "x"}, "Ben", "")
					if err != nil {
						b.Fatal(err)
					}
					if threads == 1 {
						th.ID = longID
					}
					for range messages {
						if err := th.Reply("Ben", "body"); err != nil {
							b.Fatal(err)
						}
						if kind == "owner" {
							f.Stamp(th, a)
						}
					}
					if kind == "archive" {
						c := f.Controls(th, a)[1]
						if _, err := f.Manage("delete", c.ID, c.Guard, "", "", a); err != nil {
							b.Fatal(err)
						}
					}
				}
				if err := f.Validate(); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if kind == "archive" {
						f.SharingCopy()
						continue
					}
					p := f.Project(a)
					for i := range f.Threads {
						if c := p.Controls(&f.Threads[i]); !c[messages].Manage {
							b.Fatal("expected management control")
						}
					}
				}
			})
		}
	}
}
