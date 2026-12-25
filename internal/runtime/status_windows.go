//go:build windows

package runtime

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnsafeRuntimeFile        = errors.New("runtime: unsafe runtime file")
	ErrInvalidRuntime           = errors.New("runtime: invalid runtime file")
	ErrUnsupportedSchema        = errors.New("runtime: unsupported schema_version")
	ErrVerifyProcess            = errors.New("runtime: process verification failed")
	ErrProcessNotRunning        = errors.New("runtime: daemon process is not running")
	ErrProcessMismatch          = errors.New("runtime: daemon process identity mismatch")
	ErrWindowsStatusUnavailable = errors.New("runtime: verified runtime status and reload not yet available on Windows")
)

const ReloadPollInterval = 50 * time.Millisecond

func ReadVerified(path string, euid int) (*RuntimeFile, error) {
	return nil, ErrWindowsStatusUnavailable
}
func VerifyProcess(rt *RuntimeFile, euid int) error { return ErrWindowsStatusUnavailable }
func VerifyProcessAt(rt *RuntimeFile, euid int, procRoot string) error {
	return ErrWindowsStatusUnavailable
}
func SendReload(rt *RuntimeFile) error { return ErrWindowsStatusUnavailable }
func WaitReload(ctx context.Context, p string, g uint64, t time.Time) (*ReloadRecord, error) {
	return nil, ErrWindowsStatusUnavailable
}
func WaitReloadWithEUID(ctx context.Context, p string, g uint64, t time.Time, euid int) (*ReloadRecord, error) {
	return nil, ErrWindowsStatusUnavailable
}
func WriteRuntime(dir string, rt *RuntimeFile) error      { return ErrWindowsStatusUnavailable }
func WriteRuntimeFile(path string, rt *RuntimeFile) error { return ErrWindowsStatusUnavailable }
func RemoveRuntime(dir string, pid int, ticks uint64) (bool, error) {
	return false, ErrWindowsStatusUnavailable
}
func RemoveRuntimeFile(path string, pid int, ticks uint64) (bool, error) {
	return false, ErrWindowsStatusUnavailable
}
