package boundfs

import "errors"

var (
	errChanged = errors.New("workspace file or directory changed")
	errUnsafe  = errors.New("unsafe workspace file or directory")
)

type replacement string

func (replacement) Error() string { return "workspace file replaced" }

// Replaced reports a different regular file at the checked name, not an
// in-place change, missing entry or lost directory binding. The replacement
// itself is untrusted: a reader must reopen and validate it from scratch.
func Replaced(err error, name string) bool {
	return err == replacement(name)
}

type modification string

func (modification) Error() string { return "workspace file modified" }

// Modified reports a size or modification-time change on the same regular
// file with unchanged permissions. No bytes from that attempt are usable.
func Modified(err error, name string) bool {
	return err == modification(name)
}

type disappearance string

func (disappearance) Error() string { return "workspace file disappeared" }

// Disappeared distinguishes a vanished regular entry from initial absence.
// It does not prove that the name is still absent or its parent still bound.
func Disappeared(err error, name string) bool {
	return err == disappearance(name)
}
