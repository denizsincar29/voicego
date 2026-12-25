//go:build !windows

package lint

import (
	"fmt"
	"os"
	"syscall"
)

func checkPrivateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("stat staging dir %s: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("staging dir %s is not a directory", dir)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("staging dir %s is a symlink", dir)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("staging dir %s is group/world writable (mode %04o)", dir, fi.Mode().Perm())
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("staging dir %s is not owned by the current user", dir)
	}
	return nil
}
