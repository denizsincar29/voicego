//go:build !windows

package enginehost

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

func checkCandidatePermissions(name, entryPath, resolvedPath string) (PermissionIssue, bool) {
	p := currentOwnershipPolicy()
	fi, err := os.Stat(resolvedPath)
	if err != nil {
		return PermissionIssue{
			Name: name,
			Path: resolvedPath,
			Mode: 0,
			Detail: fmt.Sprintf("engine binary %q cannot be stat'd: %v",
				resolvedPath, err),
		}, true
	}

	// Entry-parent check: the directory holding the discovered entry name and
	// every ancestor back to "/". This closes both the activation-symlink gap
	// and a writable directory above the search dir.
	entryParent := filepath.Clean(filepath.Dir(entryPath))
	resolvedEntryParent, rerr := filepath.EvalSymlinks(entryParent)
	if rerr != nil {
		return PermissionIssue{
			Name: name,
			Path: entryParent,
			Mode: 0,
			Detail: fmt.Sprintf("engine binary %q entry parent directory %q cannot be resolved: %v",
				entryPath, entryParent, rerr),
		}, true
	}
	resolvedEntryParent = filepath.Clean(resolvedEntryParent)
	rootControlled := true
	if issue, bad, rc := checkDirectoryChainWith(p, name, resolvedEntryParent,
		"entry parent directory", "entry parent ancestor directory"); bad {
		return issue, true
	} else {
		rootControlled = rootControlled && rc
	}
	if entryParent != resolvedEntryParent {
		if issue, bad, rc := checkLexicalDirectoryChainWith(p, name, entryParent,
			"entry parent directory", "entry parent ancestor directory"); bad {
			return issue, true
		} else {
			rootControlled = rootControlled && rc
		}
	}

	// Resolved-parent check: the directory holding the pinned binary target and
	// every ancestor back to "/". Skip when its canonical parent is the entry
	// parent already walked above.
	resolvedParent := filepath.Clean(filepath.Dir(resolvedPath))
	if resolvedParent != resolvedEntryParent {
		if issue, bad, rc := checkDirectoryChainWith(p, name, resolvedParent,
			"resolved parent directory", "resolved path ancestor directory"); bad {
			return issue, true
		} else {
			rootControlled = rootControlled && rc
		}
	}
	// An overflow-uid leaf (normally a host root-installed engine under /usr in
	// a sandboxed unit) is accepted only after the entire traversal chain was
	// validated as observably root/overflow-owned and non-writable.
	if issue, bad := validateFilePermissionsWith(p, name, resolvedPath, fi, rootControlled); bad {
		return issue, true
	}
	return PermissionIssue{}, false
}

// validateFilePermissions rejects an executable that is group/world writable
// or owned by a uid other than root or the current user. A symlinked entry is
// checked through its resolved target, so a world-writable target or foreign
// owner is rejected even if the link lives in a safe directory.
func validateFilePermissions(name, path string, fi os.FileInfo) (PermissionIssue, bool) {
	return validateFilePermissionsWith(currentOwnershipPolicy(), name, path, fi, false)
}

// validateFilePermissionsWith applies the file rules to an engine binary leaf.
// allowOverflowRoot permits an overflow-uid owner only when the caller has
// already validated the entire traversal chain as observably root/overflow
// owned and non-writable; otherwise leaves require uid 0 or the current euid.
func validateFilePermissionsWith(p ownershipPolicy, name, path string, fi os.FileInfo, allowOverflowRoot bool) (PermissionIssue, bool) {
	if fi.Mode().Perm()&0o022 != 0 {
		return PermissionIssue{
			Name:   name,
			Path:   path,
			Mode:   fi.Mode().Perm(),
			Detail: fmt.Sprintf("engine binary %q is group/world writable (mode %04o)", path, fi.Mode().Perm()),
		}, true
	}
	uid, haveUID := dirOwnerUID(fi)
	if !haveUID {
		return PermissionIssue{
			Name:   name,
			Path:   path,
			Mode:   fi.Mode().Perm(),
			Detail: fmt.Sprintf("engine binary %q ownership cannot be determined", path),
		}, true
	}
	if !p.ownerAllowed(uid) && !(allowOverflowRoot && p.rootControlled(uid)) {
		return PermissionIssue{
			Name: name,
			Path: path,
			Mode: fi.Mode().Perm(),
			Detail: fmt.Sprintf("engine binary %q is improperly owned (uid %d; expected root or uid %d)",
				path, uid, p.euid),
		}, true
	}
	return PermissionIssue{}, false
}

// checkDirectoryChain walks dir and all of its ancestors to "/", rejecting any
// component that is not a directory, is group/world writable (unless it is a
// root-owned sticky strict ancestor), or is owned by a uid other than root or
// the current user.
func checkDirectoryChain(name, dir, firstLabel, ancestorLabel string) (PermissionIssue, bool) {
	issue, bad, _ := checkDirectoryChainWith(currentOwnershipPolicy(), name, dir, firstLabel, ancestorLabel)
	return issue, bad
}

// checkDirectoryChainWith also reports rootControlled: true when every checked
// component is observably owned by root or an active overflow uid (never by
// the current user's euid or a foreign uid).
func checkDirectoryChainWith(p ownershipPolicy, name, dir, firstLabel, ancestorLabel string) (PermissionIssue, bool, bool) {
	cur, err := absoluteClean(dir)
	if err != nil {
		return PermissionIssue{
			Name: name,
			Path: dir,
			Mode: 0,
			Detail: fmt.Sprintf("engine binary %s %q cannot be resolved to an absolute path: %v",
				firstLabel, dir, err),
		}, true, false
	}
	first := true
	rootControlled := true
	for {
		label := ancestorLabel
		if first {
			label = firstLabel
		}
		di, err := os.Stat(cur)
		if err != nil {
			return PermissionIssue{
				Name: name,
				Path: cur,
				Mode: 0,
				Detail: fmt.Sprintf("engine binary %s %q cannot be stat'd: %v",
					label, cur, err),
			}, true, false
		}
		if issue, bad := validateDirPermissionsWith(p, name, cur, label, di, !first); bad {
			return issue, true, false
		}
		if uid, ok := dirOwnerUID(di); !ok || !p.rootControlled(uid) {
			rootControlled = false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return PermissionIssue{}, false, rootControlled
		}
		cur = parent
		first = false
	}
}

// checkLexicalDirectoryChain walks the lexically spelled directory path and
// all of its ancestors to "/". Symlink components are skipped (their targets
// are checked by the canonical chain) but their containing directories are
// still checked, so a writable lexical ancestor cannot swap a symlinked search
// directory.
func checkLexicalDirectoryChain(name, dir, firstLabel, ancestorLabel string) (PermissionIssue, bool) {
	issue, bad, _ := checkLexicalDirectoryChainWith(currentOwnershipPolicy(), name, dir, firstLabel, ancestorLabel)
	return issue, bad
}

func checkLexicalDirectoryChainWith(p ownershipPolicy, name, dir, firstLabel, ancestorLabel string) (PermissionIssue, bool, bool) {
	cur, err := absoluteClean(dir)
	if err != nil {
		return PermissionIssue{
			Name: name,
			Path: dir,
			Mode: 0,
			Detail: fmt.Sprintf("engine binary %s %q cannot be resolved to an absolute path: %v",
				firstLabel, dir, err),
		}, true, false
	}
	first := true
	rootControlled := true
	for {
		label := ancestorLabel
		if first {
			label = firstLabel
		}
		fi, err := os.Lstat(cur)
		if err != nil {
			return PermissionIssue{
				Name: name,
				Path: cur,
				Mode: 0,
				Detail: fmt.Sprintf("engine binary %s %q cannot be lstat'd: %v",
					label, cur, err),
			}, true, false
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			if issue, bad := validateDirPermissionsWith(p, name, cur, label, fi, !first); bad {
				return issue, true, false
			}
			if uid, ok := dirOwnerUID(fi); !ok || !p.rootControlled(uid) {
				rootControlled = false
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return PermissionIssue{}, false, rootControlled
		}
		cur = parent
		first = false
	}
}

// validateDirPermissions applies the directory permission/ownership rules to
// one directory component. strictAncestor is true for components above the
// enumerated entry-parent/resolved-parent directory; only those may be
// root-owned sticky directories (such as /tmp).
func validateDirPermissions(name, dir, label string, di os.FileInfo, strictAncestor bool) (PermissionIssue, bool) {
	return validateDirPermissionsWith(currentOwnershipPolicy(), name, dir, label, di, strictAncestor)
}

func validateDirPermissionsWith(p ownershipPolicy, name, dir, label string, di os.FileInfo, strictAncestor bool) (PermissionIssue, bool) {
	if !di.IsDir() {
		return PermissionIssue{
			Name:   name,
			Path:   dir,
			Mode:   di.Mode().Perm(),
			Detail: fmt.Sprintf("engine binary %s %q is not a directory", label, dir),
		}, true
	}
	perm := di.Mode().Perm()
	uid, haveUID := dirOwnerUID(di)
	if !haveUID {
		return PermissionIssue{
			Name:   name,
			Path:   dir,
			Mode:   perm,
			Detail: fmt.Sprintf("engine binary %s %q ownership cannot be determined", label, dir),
		}, true
	}
	if !p.ownerAllowed(uid) && !p.rootControlled(uid) {
		return PermissionIssue{
			Name: name,
			Path: dir,
			Mode: perm,
			Detail: fmt.Sprintf("engine binary %s %q is improperly owned (uid %d; expected root or uid %d)",
				label, dir, uid, p.euid),
		}, true
	}
	if perm&0o022 != 0 {
		rootSticky := uid == 0 && di.Mode()&os.ModeSticky != 0
		if !rootSticky || !strictAncestor {
			return PermissionIssue{
				Name: name,
				Path: dir,
				Mode: perm,
				Detail: fmt.Sprintf("engine binary %s %q is group/world writable (mode %04o)",
					label, dir, perm),
			}, true
		}
	}
	return PermissionIssue{}, false
}

const defaultOverflowUID uint32 = 65534

// ownershipPolicy captures the ownership facts used by the discovery
// permission checks. Under an unprivileged systemd user unit with mount
// sandboxing (ReadWritePaths/ProtectSystem), the service runs in a user
// namespace whose uid_map does not map host root. The kernel then reports the
// overflow uid (normally 65534) for root-owned system paths such as "/",
// "/home" and /usr/libexec/voicego. While the namespace cannot tell root
// apart from any other unmapped host owner, overflowUID is not a mapped inside
// id when overflowTranslationActive is true.
//
// The overflow uid is accepted only on traversal directories and only when
// they are not group/world-writable; sticky world-writable overflow dirs such
// as /tmp remain rejected. Engine binary leaves require uid 0 or the current
// euid, except that an overflow leaf (a root-installed engine under /usr) is
// accepted only when the full validated traversal chain is observably
// root/overflow-owned and non-writable. Residual: any unmapped host owner
// (host root, another unmapped host uid, or a genuine host 65534) still
// translates to the same overflow uid inside the namespace.
type ownershipPolicy struct {
	euid           uint32
	overflowUID    uint32
	overflowActive bool
}

var currentOwnershipPolicy = sync.OnceValue(loadOwnershipPolicy)

func loadOwnershipPolicy() ownershipPolicy {
	p := ownershipPolicy{
		euid:        uint32(os.Geteuid()),
		overflowUID: readOverflowUID(),
	}
	if b, err := os.ReadFile("/proc/self/uid_map"); err == nil {
		p.overflowActive = overflowTranslationActive(b, p.overflowUID)
	}
	return p
}

func readOverflowUID() uint32 {
	b, err := os.ReadFile("/proc/sys/kernel/overflowuid")
	if err != nil {
		return defaultOverflowUID
	}
	v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 32)
	if err != nil || v == 0 {
		return defaultOverflowUID
	}
	return uint32(v)
}

// overflowTranslationActive reports whether an observed uid equal to
// overflowUID can only be the kernel's overflow translation of an unmapped
// owner. uid_map fields map inside ids to ids in the parent user namespace;
// this assumes the parent is the initial namespace (the systemd user-unit
// case). In a nested user namespace outside==0 identifies parent uid 0, not
// provably host root; treating it as mapped is conservative (overflow stays
// rejected) rather than granting extra trust. The map must also not map
// overflowUID as an inside id, since it could then be a genuine owner. In the
// initial namespace or a malformed/unreadable map this returns false, so a
// genuine overflowUID owner stays rejected.
func overflowTranslationActive(uidMap []byte, overflowUID uint32) bool {
	sawRange := false
	for _, raw := range strings.Split(string(uidMap), "\n") {
		fields := strings.Fields(raw)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 {
			return false
		}
		inside, err1 := strconv.ParseUint(fields[0], 10, 64)
		outside, err2 := strconv.ParseUint(fields[1], 10, 64)
		length, err3 := strconv.ParseUint(fields[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || length == 0 {
			return false
		}
		sawRange = true
		if outside == 0 {
			// Parent uid 0 is mapped; assuming the parent is the initial
			// namespace this is host root (so files do not translate to the
			// overflow uid). In a nested namespace this stays conservative.
			return false
		}
		if uint64(overflowUID) >= inside && uint64(overflowUID)-inside < length {
			// overflowUID is a genuine inside id; do not conflate it with
			// unmapped hosts.
			return false
		}
	}
	return sawRange
}

// ownerAllowed is the exact-identity rule for leaves and directories: real
// uid 0 or the current euid (observable as such in the active namespace).
func (p ownershipPolicy) ownerAllowed(uid uint32) bool {
	return uid == 0 || uid == p.euid
}

// rootControlled reports an observably root-owned uid: real uid 0, or the
// overflow uid when overflow translation is active.
func (p ownershipPolicy) rootControlled(uid uint32) bool {
	if uid == 0 {
		return true
	}
	return p.overflowActive && uid == p.overflowUID
}

func dirOwnerUID(fi os.FileInfo) (uint32, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return st.Uid, true
}
