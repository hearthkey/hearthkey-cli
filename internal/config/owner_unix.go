//go:build unix

package config

import (
	"os"
	"syscall"
)

// fileUID returns the owner of a file, when the system records one.
func fileUID(fi os.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}
