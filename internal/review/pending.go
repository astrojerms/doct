package review

import (
	"crypto/sha256"
	"errors"
	"os"
	"strings"

	"github.com/astrojerms/doct/internal/boundfs"
)

// ErrSyncPending identifies the interlock, not authority to resume it. Only
// sync recovery can verify the operation against both endpoints and journal.
var ErrSyncPending = errors.New("pending sync; stop writers and run doct sync recover WORK HUB with the original files")

// Not JSON: an acceptance reader must never be able to adopt this marker.
const syncPrefix = "doct-sync-v1 "
const syncMarkerSize = len(syncPrefix+"sha256:") + 2*sha256.Size

// SyncMarker binds one end of an exchange without putting paths, content or
// recovery instructions in either review directory's shared journal slot.
func SyncMarker(operation, parentID, path string) []byte {
	return []byte(syncPrefix + digest([]byte(operation+"\x00"+parentID+"\x00"+path)))
}

func isSyncMarker(data []byte) bool {
	if len(data) != syncMarkerSize {
		return false
	}
	d, ok := strings.CutPrefix(string(data), syncPrefix)
	return ok && validDigest(d)
}

// CheckPending requires absence of the journal. Inspect only enough bytes
// to identify sync; all other journals remain reserved for acceptance.
func CheckPending(root *boundfs.Root, source string) error {
	name := source + intentSuffix
	if err := root.Absent(name); !errors.Is(err, os.ErrExist) {
		return err
	}
	if f, err := root.Read(name, int64(syncMarkerSize)); err == nil && isSyncMarker(f.Data) {
		return ErrSyncPending
	}
	return interrupted(source)
}

// Single-file writers also support paths outside the rooted workspace API.
func checkLocalPending(source string) error {
	name := source + intentSuffix
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() == int64(syncMarkerSize) {
		if f, err := readRegularLimit(name, int64(syncMarkerSize)); err == nil && isSyncMarker(f.data) {
			return ErrSyncPending
		}
	}
	return interrupted(source)
}
