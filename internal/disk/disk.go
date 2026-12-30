// Package disk keeps uploads from filling the Pi's SD card. Anyone at the wall
// may upload, and a full card would stop the database from saving anything.
package disk

import (
	"net/http"
	"os"
	"syscall"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

// MinFree is the space uploads must leave for the database and the system.
const MinFree = 1 << 30 // 1 GiB

// Ready creates dir if needed and checks its disk has at least minFree bytes
// left. On failure it has already written the response; the handler should
// just return.
func Ready(w http.ResponseWriter, feature, dir string, minFree uint64) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		httpx.InternalError(w, feature, err)
		return false
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		httpx.InternalError(w, feature, err)
		return false
	}
	// Bsize is a different integer type on macOS and Linux.
	if st.Bavail*uint64(st.Bsize) < minFree {
		httpx.Error(w, http.StatusInsufficientStorage, "Hearth's disk is almost full, so this can't be saved. Delete some photos or drawings first.")
		return false
	}
	return true
}
