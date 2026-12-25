//go:build !windows

package enginehost

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func mkdirPrivate(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("not a real directory")
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("stat: missing uid")
	}
	if int(st.Uid) != os.Getuid() {
		return fmt.Errorf("owned by uid %d, want %d", st.Uid, os.Getuid())
	}
	if fi.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("chmod 0700: %w", err)
		}
	}
	return nil
}

// acquireRuntimeLock takes an exclusive non-blocking flock on
// <pluginsDir>/.lock. The lock is held for the supervisor's lifetime (released
// when the fd is closed at Shutdown or process death) and proves this
// supervisor is the sole owner of the shared plugin runtime directory for
// reaping purposes. Returns (nil, false, nil) when another live owner holds the
// lock; the caller then skips stale reaping.
func acquireRuntimeLock(pluginsDir string) (*os.File, bool, error) {
	lockPath := filepath.Join(pluginsDir, ".lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("enginehost: open runtime lock %s: %w", lockPath, err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, false, err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, false, fmt.Errorf("enginehost: runtime lock %s is not a regular file", lockPath)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		_ = f.Close()
		return nil, false, fmt.Errorf("enginehost: runtime lock %s owned by uid %d", lockPath, st.Uid)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("enginehost: flock %s: %w", lockPath, err)
	}
	return f, true, nil
}

// releaseRuntimeLock closes the lock fd (releasing the flock). Safe on nil.
func releaseRuntimeLock(f *os.File) {
	if f == nil {
		return
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}

func safeReapDir(path string, fi os.FileInfo) bool {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return false
	}
	return true
}
func fallbackRuntimeBase() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("voicego-%d", os.Getuid()))
}
