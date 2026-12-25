//go:build windows

package enginehost

import (
	"path/filepath"
	"voicego/internal/winplatform"
)

func checkCandidatePermissions(name, entry, resolved string) (PermissionIssue, bool) {
	for _, path := range []string{entry, resolved, filepath.Dir(entry), filepath.Dir(resolved)} {
		if err := winplatform.CheckChain(path); err != nil {
			return PermissionIssue{Name: name, Path: path, Detail: err.Error()}, true
		}
	}
	return PermissionIssue{}, false
}
