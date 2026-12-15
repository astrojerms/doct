package boundfs

import "errors"

var (
	// ErrRenameUncertain means rename failed without guaranteeing that the
	// destination is unchanged.
	ErrRenameUncertain = errors.New("cannot determine rename outcome")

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

type modification struct {
	name           string
	contentChanged bool
	grew           bool
}

func (modification) Error() string { return "workspace file modified" }

// Modified reports a size or modification-time change on the same regular
// file with unchanged permissions. No bytes from that attempt are usable.
func Modified(err error, name string) bool {
	m, ok := err.(modification)
	return ok && m.name == name && m.contentChanged
}

// Initializing identifies growth or a ctime-only change (such as chmod
// setting the existing mode) on the same regular file. Neither authorizes
// use of the old descriptor or its contents.
func Initializing(err error, name string) bool {
	m, ok := err.(modification)
	return ok && m.name == name && (m.grew || !m.contentChanged)
}

type disappearance string

func (disappearance) Error() string { return "workspace file disappeared" }

// Disappeared distinguishes a vanished regular entry from initial absence.
// It does not prove that the name is still absent or its parent still bound.
func Disappeared(err error, name string) bool {
	return err == disappearance(name)
}
