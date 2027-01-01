//go:build darwin

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// GetDiskInfo returns disk space stats for the root volume on macOS.
func GetDiskInfo() model.DiskInfo {
	mount := "/"
	var stat syscall.Statfs_t
	if err := syscall.Statfs(mount, &stat); err != nil {
		return model.DiskInfo{MountPoint: mount}
	}
	bsize := uint64(stat.Bsize)
	total := stat.Blocks * bsize
	free := stat.Bavail * bsize
	var used uint64
	if total > free {
		used = total - free
	}
	return model.DiskInfo{
		MountPoint: mount,
		TotalBytes: total,
		FreeBytes:  free,
		UsedBytes:  used,
	}
}

// HasFullDiskAccess checks whether this process can read TCC-protected directories on macOS.
func HasFullDiskAccess() bool {
	home := HomeDir()
	probes := []string{
		filepath.Join(home, "Library", "Safari"),
		filepath.Join(home, "Library", "Mail"),
		filepath.Join(home, "Library", "Messages"),
		filepath.Join(home, "Library", "Application Support", "com.apple.TCC"),
		filepath.Join(home, "Library", "Cookies"),
	}
	for _, p := range probes {
		if _, err := os.Stat(p); err == nil {
			f, err := os.Open(p)
			if err == nil {
				_, readErr := f.Readdirnames(1)
				_ = f.Close()
				if readErr == nil || readErr.Error() == "EOF" {
					return true
				}
			}
		}
	}
	// Fallback: check ~/.Trash readability
	trash := filepath.Join(home, ".Trash")
	if f, err := os.Open(trash); err == nil {
		_, readErr := f.Readdirnames(1)
		_ = f.Close()
		if readErr == nil || readErr.Error() == "EOF" {
			return true
		}
	}
	return false
}

// TrashDir returns the macOS user Trash directory.
func TrashDir() string {
	return filepath.Join(HomeDir(), ".Trash")
}

// MoveToTrash safely moves a file or directory to ~/.Trash with collision avoidance.
func MoveToTrash(targetPath string) (string, error) {
	trash := TrashDir()
	if err := os.MkdirAll(trash, 0o700); err != nil {
		return "", fmt.Errorf("failed to access Trash: %w", err)
	}
	dest := filepath.Join(trash, freeTrashName(trash, filepath.Base(targetPath)))
	if err := os.Rename(targetPath, dest); err != nil {
		// Cross-volume fallback via mv
		cmd := exec.Command("/bin/mv", "-n", targetPath, dest)
		if out, mvErr := cmd.CombinedOutput(); mvErr != nil {
			return "", fmt.Errorf("failed moving to Trash: %v (%s)", mvErr, strings.TrimSpace(string(out)))
		}
	}
	return dest, nil
}

// EmptyTrash removes all entries inside ~/.Trash, returning the ones that stayed.
func EmptyTrash() []model.RemainingItem {
	return removeChildren(TrashDir())
}

// ExtraBinaryPaths returns common macOS developer binary directories.
func ExtraBinaryPaths() string {
	return "/opt/homebrew/bin:/usr/local/bin:/Applications/Docker.app/Contents/Resources/bin:/usr/bin:/bin:/usr/sbin:/sbin"
}

// AppCacheDir returns the primary user app caches directory on macOS.
func AppCacheDir() string {
	return filepath.Join(HomeDir(), "Library", "Caches")
}

// ReviewCacheDirs lists cache folders that may hold the user's data, so nothing in them is ever safe.
func ReviewCacheDirs() []string {
	return []string{filepath.Join(HomeDir(), "Library", "Application Support", "Claude", "vm_bundles")}
}

// ExtraAppCacheTargets returns high-impact macOS developer app caches outside ~/Library/Caches.
func ExtraAppCacheTargets(cfg model.Settings) []CacheTarget {
	home := HomeDir()
	return []CacheTarget{
		{
			Name:       "VS Code cached extensions",
			Subtitle:   "Cached VSIX installers",
			Path:       filepath.Join(home, "Library", "Application Support", "Code", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded VSIX installers already unpacked by VS Code.",
			Recreation: "VS Code downloads extensions again if reinstalled.",
		},
		{
			Name:       "Cursor cache",
			Subtitle:   "Cached VSIX & renderer cache",
			Path:       filepath.Join(home, "Library", "Application Support", "Cursor", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded extension bundles.",
			Recreation: "Cursor downloads extensions again when needed.",
		},
		{
			Name:       "Claude desktop VM bundles",
			Subtitle:   "Cached VM images",
			Path:       filepath.Join(home, "Library", "Application Support", "Claude", "vm_bundles"),
			Safety:     model.SafetyReview,
			Reason:     "Cached virtual machine bundles for Claude desktop.",
			Recreation: "Claude downloads the images again, but session data kept inside them may be lost.",
		},
		{
			Name:       cfg.Tr("Cache do atualizador do Google", "Google updater cache"),
			Subtitle:   "GoogleUpdater/crx_cache",
			Path:       filepath.Join(home, "Library", "Application Support", "Google", "GoogleUpdater", "crx_cache"),
			Safety:     model.SafetySafe,
			Reason:     cfg.Tr("Pacotes de atualização do Chrome e de outros apps do Google já instalados.", "Update packages of Chrome and other Google apps, already installed."),
			Recreation: cfg.Tr("O atualizador baixa o pacote inteiro na próxima atualização.", "The updater downloads the full package on the next update."),
		},
		{
			Name:       "User diagnostic logs",
			Subtitle:   "~/Library/Logs",
			Path:       filepath.Join(home, "Library", "Logs"),
			Safety:     model.SafetySafe,
			Reason:     "Historical application log files.",
			Recreation: "Apps write fresh logs automatically.",
		},
	}
}

// PackageCacheTargets returns macOS package manager cache locations.
func PackageCacheTargets() []CacheTarget {
	home := HomeDir()
	return []CacheTarget{
		{
			Name:       "Homebrew cache",
			Subtitle:   "Downloaded bottles & casks",
			Path:       filepath.Join(home, "Library", "Caches", "Homebrew"),
			Safety:     model.SafetySafe,
			Reason:     "Downloaded installers already installed by Homebrew.",
			Recreation: "Homebrew downloads bottles again when needed.",
		},
		{
			Name:       "npm cache",
			Subtitle:   "~/.npm/_cacache",
			Path:       filepath.Join(home, ".npm", "_cacache"),
			Safety:     model.SafetySafe,
			Reason:     "Cached npm tarballs and metadata.",
			Recreation: "npm downloads packages again when needed.",
		},
		{
			Name:       "pnpm store",
			Subtitle:   "~/Library/pnpm/store",
			Path:       filepath.Join(home, "Library", "pnpm", "store"),
			Safety:     model.SafetySafe,
			Reason:     "Unreferenced packages in the global pnpm store.",
			Recreation: "pnpm downloads packages again on install.",
			Command:    []string{"pnpm", "store", "prune"},
		},
		{
			Name:       "Yarn cache",
			Subtitle:   "~/Library/Caches/Yarn",
			Path:       filepath.Join(home, "Library", "Caches", "Yarn"),
			Safety:     model.SafetySafe,
			Reason:     "Downloaded Yarn package archives.",
			Recreation: "Yarn downloads packages again when needed.",
		},
		{
			Name:       "Bun cache",
			Subtitle:   "~/.bun/install/cache",
			Path:       filepath.Join(home, ".bun", "install", "cache"),
			Safety:     model.SafetySafe,
			Reason:     "Global Bun install cache.",
			Recreation: "Bun fetches packages again on install.",
		},
		{
			Name:       "pip cache",
			Subtitle:   "~/Library/Caches/pip",
			Path:       filepath.Join(home, "Library", "Caches", "pip"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python wheels and sdists.",
			Recreation: "pip downloads packages again when needed.",
		},
		{
			Name:       "uv cache",
			Subtitle:   "~/.cache/uv",
			Path:       filepath.Join(home, ".cache", "uv"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python packages & wheels managed by uv.",
			Recreation: "uv downloads packages again on demand.",
		},
		{
			Name:       "Cargo registry cache",
			Subtitle:   "~/.cargo/registry/cache",
			Path:       filepath.Join(home, ".cargo", "registry", "cache"),
			Safety:     model.SafetySafe,
			Reason:     "Downloaded Rust crate archives.",
			Recreation: "Cargo downloads crates again when needed.",
		},
		{
			Name:       "Go module cache",
			Subtitle:   "~/go/pkg/mod/cache",
			Path:       filepath.Join(home, "go", "pkg", "mod", "cache"),
			Safety:     model.SafetySafe,
			Reason:     "Downloaded Go module zip archives.",
			Recreation: "Go fetches modules again on build.",
		},
		{
			Name:       "CocoaPods cache",
			Subtitle:   "~/Library/Caches/CocoaPods",
			Path:       filepath.Join(home, "Library", "Caches", "CocoaPods"),
			Safety:     model.SafetySafe,
			Reason:     "Cached iOS/macOS CocoaPods specs and pods.",
			Recreation: "CocoaPods re-downloads pods on pod install.",
		},
		{
			Name:       "Gradle caches",
			Subtitle:   "~/.gradle/caches",
			Path:       filepath.Join(home, ".gradle", "caches"),
			Safety:     model.SafetySafe,
			Reason:     "Cached JVM build artifacts and dependencies.",
			Recreation: "Gradle re-downloads dependencies on next build.",
		},
		{
			Name:       "Maven repository cache",
			Subtitle:   "~/.m2/repository",
			Path:       filepath.Join(home, ".m2", "repository"),
			Safety:     model.SafetyReview,
			Reason:     "Local Maven dependency cache (may include local SNAPSHOT installs).",
			Recreation: "Remote artifacts re-download on build; local installs must be rebuilt.",
		},
	}
}

// LargeFileScanDirs returns directories scanned for large user files on macOS.
func LargeFileScanDirs() []string {
	home := HomeDir()
	return []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Movies"),
	}
}

// ProtectedCachePrefixes lists macOS system/Apple caches that should never be auto-deleted.
func ProtectedCachePrefixes() []string {
	return []string{
		"com.apple.",
		"CloudKit",
		"FamilyCircle",
		"GeoServices",
		"PassKit",
		"SiriTTS",
		"take4prune",
	}
}

// OwnedByUser reports whether path belongs to the current user. Others' files need the administrator.
func OwnedByUser(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// CanWrite reports whether the user can add and remove entries in dir.
func CanWrite(dir string) bool {
	const writeOK = 2
	return syscall.Access(dir, writeOK) == nil
}

// FileUsage returns how much of the disk a file occupies. It is less than its size for virtual disks.
func FileUsage(info os.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return min(info.Size(), st.Blocks*512)
	}
	return info.Size()
}

// FileChanged returns when a file last arrived or changed. Apps often keep a download's original
// modification and creation dates, but no app can set the date of the last change to the file's record.
func FileChanged(info os.FileInfo) time.Time {
	newest := info.ModTime()
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if changed := time.Unix(st.Ctimespec.Unix()); changed.After(newest) {
			return changed
		}
	}
	return newest
}
