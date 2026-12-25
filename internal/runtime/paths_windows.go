//go:build windows

package runtime

import "voicego/internal/winplatform"

func EnsureRuntimeDir(dir string) error { return winplatform.EnsurePrivateDir(dir) }
