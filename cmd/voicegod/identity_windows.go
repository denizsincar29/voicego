//go:build windows

package main

import vg "voicego/internal/runtime"

func currentProcessIdentity() (string, uint64, string, int, error) {
	return "", 0, "", 0, vg.ErrWindowsStatusUnavailable
}
