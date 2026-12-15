package boundfs

import (
	"path"
	"strings"
)

// The registry and ordinary directory writers must agree on these names,
// even when the writer runs with a different user configuration directory.
func ValidSessionID(id string) bool {
	return len(id) == 26 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func ManagedSessionDir(name string) bool {
	return ValidSessionID(path.Base(name)) && strings.HasSuffix(path.Dir(name), "/doct/sessions")
}

func CleanupName(id string) string { return ".cleanup-" + id }
