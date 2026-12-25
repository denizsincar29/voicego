//go:build !windows

package runtime

import (
	"fmt"
	"os"
	"syscall"
)

func EnsureRuntimeDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("runtime: empty runtime dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("runtime: create runtime dir %s: %w", dir, err)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("runtime: stat runtime dir %s: %w", dir, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("runtime: %s is not a real directory", dir)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("runtime: stat runtime dir %s: missing uid", dir)
	}
	if int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("runtime: runtime dir %s owned by uid %d, want %d", dir, st.Uid, os.Geteuid())
	}
	if fi.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("runtime: chmod runtime dir %s 0700: %w", dir, err)
		}
	}
	return nil
}
