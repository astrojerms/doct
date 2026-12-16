package revision

import "golang.org/x/sys/unix"

func publishLedger(parent int, stage, target string) error {
	return unix.Renameat2(parent, stage, parent, target, unix.RENAME_NOREPLACE)
}
