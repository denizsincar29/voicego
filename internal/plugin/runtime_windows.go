//go:build windows

package enginehost

import (
	"fmt"
	"os"
	"path/filepath"
	"voicego/internal/winplatform"
)

func mkdirPrivate(dir string) error { return winplatform.EnsurePrivateDir(dir) }
func fallbackRuntimeBase() string {
	if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) {
		return filepath.Join(base, "voicego", "run")
	}
	// Do not fall back to a shared public temp path.
	return ""
}
func acquireRuntimeLock(pluginsDir string) (*os.File, bool, error) {
	path := filepath.Join(pluginsDir, ".lock")
	f, err := winplatform.OpenRegular(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, false, fmt.Errorf("open runtime lock: %w", err)
	}
	locked, err := winplatform.TryLock(f)
	if !locked || err != nil {
		_ = f.Close()
		return nil, false, err
	}
	return f, true, nil
}
func releaseRuntimeLock(f *os.File) {
	if f != nil {
		winplatform.Unlock(f)
		_ = f.Close()
	}
}
func safeReapDir(path string, fi os.FileInfo) bool { return winplatform.CheckChain(path) == nil }
