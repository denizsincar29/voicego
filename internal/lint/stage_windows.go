//go:build windows

package lint

import "voicego/internal/winplatform"

func checkPrivateDir(dir string) error { return winplatform.CheckChain(dir) }
