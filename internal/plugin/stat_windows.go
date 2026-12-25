//go:build windows

package enginehost

import (
	"fmt"
	"os"
	"voicego/internal/winplatform"
)

func statIdentity(fi os.FileInfo) string {
	return fmt.Sprintf("size=%d mtime_ns=%d", fi.Size(), fi.ModTime().UnixNano())
}
func openStagedConfig(path string) (*os.File, error) {
	return winplatform.OpenRegular(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
}
