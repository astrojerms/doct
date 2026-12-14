package portable

import "golang.org/x/sys/unix"

func publish(staged, output string) error {
	return unix.RenamexNp(staged, output, unix.RENAME_EXCL)
}
