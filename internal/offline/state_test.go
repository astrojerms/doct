//go:build darwin || linux

package offline

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCheckoutRejectsDamagedEvidence(t *testing.T) {
	for _, damage := range []string{"missing seal", "public seal", "private but read-only state", "searchable directory", "public state", "hard link", "link to state", "linked directory", "special file", "truncated", "changed base", "oversize", "different checkout", "renamed working pair"} {
		t.Run(damage, func(t *testing.T) {
			work, hub := planFixture(t, "base text\n")
			planWrite(t, work, "mine\n")
			planWrite(t, hub, "theirs\n")
			p := wantPreview(t, work, hub, "conflicts", "none")
			dir := filepath.Dir(work)
			state := filepath.Join(dir, statePath)
			private := filepath.Dir(state)
			seal := filepath.Join(dir, checkoutIDPath)
			switch damage {
			case "missing seal":
				checkoutMust(t, os.Remove(seal))
			case "public seal":
				checkoutMust(t, os.Chmod(seal, 0644))
			case "private but read-only state":
				checkoutMust(t, os.Chmod(state, 0400))
			case "searchable directory":
				checkoutMust(t, os.Chmod(private, 0711))
			case "public state":
				checkoutMust(t, os.Chmod(state, 0640))
			case "hard link":
				checkoutMust(t, os.Link(state, state+".link"))
			case "link to state":
				checkoutMust(t, os.Rename(state, state+".away"))
				checkoutMust(t, os.Symlink(state+".away", state))
			case "linked directory":
				checkoutMust(t, os.Rename(private, private+".away"))
				checkoutMust(t, os.Symlink(private+".away", private))
			case "special file":
				checkoutMust(t, os.Remove(state))
				checkoutMust(t, unix.Mkfifo(state, 0600))
			case "truncated":
				checkoutMust(t, os.Truncate(state, 8))
			case "changed base":
				data := checkoutRead(t, state)
				planWrite(t, state, string(bytes.Replace(data, []byte("base text"), []byte("fake text"), 1)))
			case "oversize":
				checkoutMust(t, os.Truncate(state, maxState+1))
			case "different checkout":
				other := dir + "-other"
				_, err := Checkout(hub, other)
				checkoutMust(t, err)
				planWrite(t, state, string(checkoutRead(t, filepath.Join(other, statePath))))
			case "renamed working pair":
				renamed := filepath.Join(dir, "another.md")
				checkoutMust(t, os.Rename(work, renamed))
				checkoutMust(t, os.Rename(work+".doct.json", renamed+".doct.json"))
				work = renamed
			}
			if got, err := Preview(work, hub); err == nil || got.Plan != "" || len(got.Conflicts) > 0 {
				t.Fatalf("disclosed a plan for damaged checkout: %+v, %v", got, err)
			}
			if _, err := Apply(work, hub, p.Plan, map[string]string{p.Conflicts[0].ID: "work"}); err == nil {
				t.Fatal("published with damaged checkout evidence")
			}
			if string(checkoutRead(t, hub)) != "theirs\n" || string(checkoutRead(t, work)) != "mine\n" {
				t.Fatal("changed Markdown despite unsafe checkout")
			}
		})
	}
}

func TestCheckoutSealReplacementInvalidatesPlan(t *testing.T) {
	work, hub := planFixture(t, "origin\n")
	planWrite(t, work, "mine\n")
	planWrite(t, hub, "theirs\n")
	p := wantPreview(t, work, hub, "conflicts", "none")
	_, err := Defer(work, hub, p.Plan)
	checkoutMust(t, err)
	state := checkoutRead(t, filepath.Join(filepath.Dir(work), statePath))
	if !bytes.Contains(state, []byte(p.Plan)) || bytes.Contains(state, []byte("mine")) || bytes.Contains(state, []byte("theirs")) {
		t.Fatal("defer failed to retain just the plan ID and original base")
	}
	seal := filepath.Join(filepath.Dir(work), checkoutIDPath)
	planWrite(t, seal+".copy", string(checkoutRead(t, seal)))
	checkoutMust(t, os.Rename(seal+".copy", seal))
	if q := wantPreview(t, work, hub, "conflicts", "stale"); q.Plan == p.Plan {
		t.Fatal("same bytes of replacement seal kept old plan valid")
	}
}
