//go:build !windows

package logfile

import (
	"os"
	"syscall"
)

func openNoFollowAppend(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
}
