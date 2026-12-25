//go:build windows

package main

import "voicego/internal/winplatform"

func ensurePrivateDir(dir string) error { return winplatform.EnsurePrivateDir(dir) }
