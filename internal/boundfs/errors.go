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
