//go:build !windows

package enginehost

import (
	"fmt"
	"os"
	"syscall"
)

func statIdentity(fi os.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Sprintf("size=%d mtime_ns=%d", fi.Size(), fi.ModTime().UnixNano())
	}
	return fmt.Sprintf("dev=%d ino=%d size=%d mtime_ns=%d",
		uint64(st.Dev), st.Ino, fi.Size(), fi.ModTime().UnixNano())
}
func openStagedConfig(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
}
