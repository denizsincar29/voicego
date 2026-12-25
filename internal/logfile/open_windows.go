//go:build windows

package logfile

import (
	"os"
	"voicego/internal/winplatform"
)

func openNoFollowAppend(path string) (*os.File, error) {
	return winplatform.OpenRegular(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
}
