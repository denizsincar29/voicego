package enginehost

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// binaryPrefix is the FROZEN engine-binary naming prefix (SPEC_V2 §4.1,
// ARCHITECTURE_V2.md). The <name> is the suffix after it.
const binaryPrefix = "voicego-engine-"

// Default FHS search directories (ADR-0007 §2.6), in order: local admin
// override before distro packages. plugin_dir (if set) and the per-user dir are
// PREPENDED to these.
const (
	fhsLocalLibexec = "/usr/local/libexec/voicego"
	fhsLibexec      = "/usr/libexec/voicego"
)

// engineNameRE is the v2.2 accepted engine name set (ADR-0007 §2.2): names are
// exposed on SSIP LIST OUTPUT_MODULES / SET OUTPUT_MODULE, so whitespace and
// control characters are rejected at discovery and in config validation.
var engineNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// maxEngineNameLen mirrors config.MaxEngineNameLen (64 bytes; the accepted
// charset is ASCII). Names longer than this are rejected by config validation
// and must also be skipped at discovery so an over-long binary suffix can
// never enter the supervisor under a name the config layer would refuse.
const maxEngineNameLen = 64

// ValidEngineName reports whether name is an accepted v2.2 engine identifier.
func ValidEngineName(name string) bool {
	return len(name) <= maxEngineNameLen && engineNameRE.MatchString(name)
}

// Discovered is one engine binary found on the search path (SPEC_V2 §4.1).
type Discovered struct {
	// Name is the <name> suffix after "voicego-engine-" (e.g. "espeak-ng").
	Name string
	// Path is the entry path, which may be a symlink (e.g. the plugin manager's
	// activation symlink). Kept for diagnostics and provenance; spawning uses
	// ResolvedPath so a post-discovery symlink swap cannot change what is run.
	Path string
	// ResolvedPath is the canonical path of the regular executable file after
	// following symlinks (filepath.EvalSymlinks). Its permissions, every
	// directory component on its ancestor chain, and the entry path's parent
	// directory and ancestor chain passed the discovery permission checks. This
	// is the path the host spawns (ADR-0017 §2.1/§7.4). Empty only for synthetic
	// Discovered values built directly in tests/older callers; ExecPath then
	// falls back to Path.
	ResolvedPath string
	// Dir is the search directory it was found in (for logging which dir won a
	// shadowing race).
	Dir string
}

// ExecPath returns the pinned path to execute for this discovered engine:
// ResolvedPath when set, else the entry Path for backwards compatibility with
// callers that construct Discovered directly.
func (d Discovered) ExecPath() string {
	if d.ResolvedPath != "" {
		return d.ResolvedPath
	}
	return d.Path
}

// PermissionIssue reports a discovered candidate rejected because the resolved
// executable, or a directory component on the entry-parent or resolved-path
// ancestor chain, is group- or world-writable or improperly owned by another
// uid (ADR-0007 §2.9, ADR-0017 §2.1). A root-owned sticky directory such as
// /tmp is allowed only as a strict ancestor, never as the entry/search or
// resolved parent directory itself. Lint surfaces these as ERRORs; boot
// excludes the candidate.
type PermissionIssue struct {
	Name   string
	Path   string // offending resolved path (file or directory)
	Mode   os.FileMode
	Detail string
}

// Discovery is the full result of one discovery pass: resolved winners,
// cross-directory shadowing detail and permission rejections.
type Discovery struct {
	// Engines maps <name> to the winning (first-search-dir) binary.
	Engines map[string]Discovered
	// Shadowed maps <name> to every same-named binary skipped in a later search
	// directory, in search order.
	Shadowed map[string][]string
	// PermissionErrors lists candidates skipped for unsafe permissions.
	PermissionErrors []PermissionIssue
}

// UserPluginDir returns the per-user engine plugin directory
// ($XDG_DATA_HOME/voicego/plugins, falling back to
// $HOME/.local/share/voicego/plugins) or "" when no usable path can be
// resolved (system daemon without HOME, or HOME=/). ADR-0007 §2.6.
func UserPluginDir() string {
	if runtime.GOOS == "windows" {
		if dir := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "voicego", "plugins")
		}
		return ""
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" &&
		filepath.IsAbs(xdg) && filepath.Clean(xdg) != "/" {
		return filepath.Join(xdg, "voicego", "plugins")
	}
	home := strings.TrimSpace(os.Getenv("HOME"))
	if home == "" || home == "/" || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".local", "share", "voicego", "plugins")
}

// SearchDirs builds the resolved search order (ADR-0007 §2.6):
//
//  1. pluginDir (explicit operator override) if non-empty;
//  2. the per-user directory ($XDG_DATA_HOME/voicego/plugins or
//     $HOME/.local/share/voicego/plugins) when resolvable;
//  3. /usr/local/libexec/voicego (local admin override);
//  4. /usr/libexec/voicego (distro packages).
//
// Duplicate entries (e.g. pluginDir == an FHS dir) are de-duplicated keeping
// the first position.
func SearchDirs(pluginDir string) []string {
	dirs := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	add := func(d string) {
		if d == "" {
			return
		}
		d = filepath.Clean(d)
		if _, ok := seen[d]; ok {
			return
		}
		seen[d] = struct{}{}
		dirs = append(dirs, d)
	}
	add(pluginDir) // prepended: shadows same-named user/FHS binaries (first match wins)
	add(UserPluginDir())
	if runtime.GOOS != "windows" {
		add(fhsLocalLibexec) // local admin override shadows distro packages
		add(fhsLibexec)
	}
	return dirs
}

// ErrDuplicateInDir reports two binaries claiming the same <name> within a
// SINGLE search directory — a fatal config/install error (SPEC_V2 §5.3,
// mirroring the in-process duplicate-Register panic as a boot error). This is
// distinct from the cross-dir shadowing case, which is first-dir-wins.
var ErrDuplicateInDir = errors.New("duplicate engine name in one search dir")

// Discover scans the resolved search dirs (SearchDirs(pluginDir)) for executable
// voicego-engine-<name> binaries and returns them keyed by <name>. It is a thin
// wrapper over DiscoverWithReport.
func Discover(pluginDir string, logger *slog.Logger) (map[string]Discovered, error) {
	report, err := DiscoverWithReport(pluginDir, logger)
	if err != nil {
		return nil, err
	}
	return report.Engines, nil
}

// DiscoverWithReport scans the resolved search dirs and returns winners,
// shadowing detail and permission rejections.
//
// Resolution rules (ADR-0007 §2.6, §2.9):
//
//   - First match by <name> WINS across dirs: plugin_dir, then the per-user
//     dir, then /usr/local/libexec/voicego, then /usr/libexec/voicego. Shadowed
//     later binaries are recorded in Discovery.Shadowed.
//   - A missing search dir is skipped (logged at debug). An unreadable dir is
//     logged and skipped, never fatal.
//   - Only names matching [A-Za-z0-9][A-Za-z0-9._-]* are considered; unsafe
//     names are skipped.
//   - Symlinks are resolved; only regular files with at least one execute bit
//     are candidates. A candidate whose resolved binary, entry-parent
//     directory, resolved parent directory, or any ancestor directory all the
//     way to "/" is group- or world-writable (mode&0o022 != 0) or improperly
//     owned is skipped and recorded in PermissionErrors (never executed). A
//     root-owned sticky directory such as /tmp is allowed only as a strict
//     ancestor (not as the entry/search or resolved parent itself), because its
//     pre-existing root-owned children cannot be renamed by other users. The
//     search dir may itself be a symlink; both its resolved directory chain and
//     its lexical ancestor chain are checked.
//   - Two candidates with the SAME <name> in the SAME dir → ErrDuplicateInDir
//     (fatal). Cross-dir collisions are shadowing, not this error.
//
// Discovery is boot-time only; callers run it once at startup.
func DiscoverWithReport(pluginDir string, logger *slog.Logger) (Discovery, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	report := Discovery{
		Engines:  make(map[string]Discovered),
		Shadowed: make(map[string][]string),
	}
	for _, dir := range SearchDirs(pluginDir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				logger.Debug("engine search dir absent; skipping", "dir", dir)
				continue
			}
			// A present-but-unreadable dir (perms) is a real operator-visible
			// problem, but not fatal: log it and continue so other dirs still
			// resolve (consistent with the per-engine isolation philosophy).
			logger.Warn("engine search dir unreadable; skipping", "dir", dir, "err", err)
			continue
		}

		// Track names seen IN THIS DIR to catch same-dir duplicates (§5.3).
		seenInDir := make(map[string]string, len(entries))
		for _, e := range entries {
			name, ok := engineFilename(e.Name())
			if !ok || name == "" {
				continue
			}
			full := filepath.Join(dir, e.Name())
			if !ValidEngineName(name) {
				logger.Warn("engine candidate has unsafe name; skipping",
					"name", name, "path", full)
				continue
			}

			resolved, reason := inspectEngineCandidate(full)
			if resolved == "" {
				logger.Debug("engine candidate skipped",
					"name", name, "path", full, "reason", reason)
				continue
			}
			if issue, bad := checkCandidatePermissions(name, full, resolved); bad {
				report.PermissionErrors = append(report.PermissionErrors, issue)
				logger.Warn("engine binary has insecure permissions; skipping",
					"name", name, "path", issue.Path, "mode", fmt.Sprintf("%04o", issue.Mode),
					"detail", issue.Detail)
				continue
			}

			if prev, dup := seenInDir[name]; dup {
				return Discovery{}, fmt.Errorf("%w: %q both as %q and %q",
					ErrDuplicateInDir, name, prev, full)
			}
			seenInDir[name] = full

			if existing, shadowed := report.Engines[name]; shadowed {
				// Cross-dir shadow: earlier dir already won. Record + log at
				// debug; boot logs one WARN per shadow through Supervisor.New.
				report.Shadowed[name] = append(report.Shadowed[name], full)
				logger.Debug("engine shadowed by earlier search dir",
					"name", name, "winner", existing.Path, "winner_dir", existing.Dir, "shadowed", full)
				continue
			}
			report.Engines[name] = Discovered{
				Name:         name,
				Path:         full,
				ResolvedPath: resolved,
				Dir:          dir,
			}
			logger.Debug("engine discovered",
				"name", name, "path", full, "resolved_path", resolved, "dir", dir)
		}
	}
	return report, nil
}

// inspectEngineCandidate resolves path (following symlinks) and returns the
// resolved path when it is an executable regular file; otherwise "" plus a
// short reason for debug logging.
func inspectEngineCandidate(path string) (resolvedPath, reason string) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "unresolvable symlink: " + err.Error()
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return "", "stat: " + err.Error()
	}
	if !fi.Mode().IsRegular() {
		return "", "not a regular file"
	}
	if !executableFile(resolved, fi) {
		return "", "not executable"
	}
	return resolved, ""
}

// checkCandidatePermissions enforces ADR-0007 §2.9 and ADR-0017 §2.1/§7.4:
// the resolved executable, the entry path's parent directory and its full
// ancestor chain, and the resolved executable's parent directory and its full
// ancestor chain must be free of group/world write bits and owned by root or
// the current uid. Walking every component to "/" closes TOCTOU gaps where a
// writable intermediate directory (e.g. plugins/<name> between plugins and
// plugins/<name>/<version>), or a writable parent that can rename a private
// child, could substitute the executable path. Root-owned sticky directories
// such as /tmp are allowed only as strict ancestors, never as the enumerated
// entry/search directory or the resolved parent. Symlinked directories are
// checked after resolving them (§5.2); lexical ancestors are also checked so a
// writable directory holding a symlink cannot swap it.
func absoluteClean(path string) (string, error) {
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	return filepath.Clean(path), nil
}

func engineFilename(filename string) (string, bool) {
	if runtime.GOOS == "windows" {
		if !strings.EqualFold(filepath.Ext(filename), ".exe") {
			return "", false
		}
		filename = filename[:len(filename)-4]
	}
	return strings.CutPrefix(filename, binaryPrefix)
}
func executableFile(path string, fi os.FileInfo) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(path), ".exe")
	}
	return fi.Mode().Perm()&0111 != 0
}
