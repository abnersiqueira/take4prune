//go:build linux

package platform

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// GetDiskInfo returns disk space stats for the user's home mount on Linux.
func GetDiskInfo() model.DiskInfo {
	mount := HomeDir()
	if mount == "" {
		mount = "/"
	}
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

// HasFullDiskAccess is always true for user-owned directories on Linux.
func HasFullDiskAccess() bool {
	return true
}

// TrashDir returns the XDG FreeDesktop Trash files directory.
func TrashDir() string {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(HomeDir(), ".local", "share")
	}
	return filepath.Join(dataHome, "Trash", "files")
}

func trashInfoDir() string {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(HomeDir(), ".local", "share")
	}
	return filepath.Join(dataHome, "Trash", "info")
}

// MoveToTrash implements the FreeDesktop.org Trash specification.
func MoveToTrash(targetPath string) (string, error) {
	filesDir := TrashDir()
	infoDir := trashInfoDir()
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return "", err
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		absPath = targetPath
	}
	name := freeTrashName(filesDir, filepath.Base(absPath))
	dest := filepath.Join(filesDir, name)
	if err := os.Rename(absPath, dest); err != nil {
		cmd := exec.Command("mv", "-n", absPath, dest)
		if out, mvErr := cmd.CombinedOutput(); mvErr != nil {
			return "", fmt.Errorf("failed moving to Trash: %v (%s)", mvErr, strings.TrimSpace(string(out)))
		}
	}
	encodedPath := url.PathEscape(absPath)
	encodedPath = strings.ReplaceAll(encodedPath, "%2F", "/")
	infoContent := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", encodedPath, time.Now().Format("2006-01-02T15:04:05"))
	_ = os.WriteFile(filepath.Join(infoDir, name+".trashinfo"), []byte(infoContent), 0o600)
	return dest, nil
}

// EmptyTrash clears FreeDesktop Trash files and metadata, returning the files that stayed.
func EmptyTrash() []model.RemainingItem {
	remaining := removeChildren(TrashDir())
	if len(remaining) == 0 { // files that stayed still need their metadata to be restored
		_ = removeChildren(trashInfoDir())
	}
	return remaining
}

func ExtraBinaryPaths() string {
	return "/usr/local/bin:/usr/bin:/bin:" + filepath.Join(HomeDir(), ".local", "bin")
}

func AppCacheDir() string {
	if c := os.Getenv("XDG_CACHE_HOME"); c != "" {
		return c
	}
	return filepath.Join(HomeDir(), ".cache")
}

// ReviewCacheDirs lists cache folders that may hold the user's data, so nothing in them is ever safe.
func ReviewCacheDirs() []string { return nil }

func ExtraAppCacheTargets(cfg model.Settings) []CacheTarget {
	home := HomeDir()
	return []CacheTarget{
		{
			Name:       "VS Code cached extensions",
			Subtitle:   "~/.config/Code/CachedExtensionVSIXs",
			Path:       filepath.Join(home, ".config", "Code", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded VSIX installers already unpacked by VS Code.",
			Recreation: "VS Code downloads extensions again if reinstalled.",
		},
		{
			Name:       "Cursor cached extensions",
			Subtitle:   "~/.config/Cursor/CachedExtensionVSIXs",
			Path:       filepath.Join(home, ".config", "Cursor", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded Cursor VSIX bundles.",
			Recreation: "Cursor downloads extensions again when needed.",
		},
		{
			Name:       "Thumbnails cache",
			Subtitle:   "~/.cache/thumbnails",
			Path:       filepath.Join(AppCacheDir(), "thumbnails"),
			Safety:     model.SafetySafe,
			Reason:     "Generated desktop file thumbnails.",
			Recreation: "File manager regenerates thumbnails on demand.",
		},
	}
}

func PackageCacheTargets() []CacheTarget {
	home := HomeDir()
	cache := AppCacheDir()
	return []CacheTarget{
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
			Subtitle:   "~/.local/share/pnpm/store",
			Path:       filepath.Join(home, ".local", "share", "pnpm", "store"),
			Safety:     model.SafetySafe,
			Reason:     "Unreferenced packages in pnpm store.",
			Recreation: "pnpm downloads packages again on install.",
			Command:    []string{"pnpm", "store", "prune"},
		},
		{
			Name:       "Yarn cache",
			Subtitle:   "~/.cache/yarn",
			Path:       filepath.Join(cache, "yarn"),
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
			Subtitle:   "~/.cache/pip",
			Path:       filepath.Join(cache, "pip"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python wheels.",
			Recreation: "pip downloads packages again when needed.",
		},
		{
			Name:       "uv cache",
			Subtitle:   "~/.cache/uv",
			Path:       filepath.Join(cache, "uv"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python packages managed by uv.",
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
			Reason:     "Downloaded Go module archives.",
			Recreation: "Go fetches modules again on build.",
		},
		{
			Name:       "Gradle caches",
			Subtitle:   "~/.gradle/caches",
			Path:       filepath.Join(home, ".gradle", "caches"),
			Safety:     model.SafetySafe,
			Reason:     "Cached JVM build dependencies.",
			Recreation: "Gradle downloads dependencies on next build.",
		},
	}
}

func LargeFileScanDirs() []string {
	home := HomeDir()
	return []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Videos"),
	}
}

func ProtectedCachePrefixes() []string {
	return []string{
		"huggingface",
		"lm-studio",
		"pip",
		"uv",
		"yarn",
		"fontconfig",
		"dconf",
		"mesa_shader_cache",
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

// FileChanged is only precise on macOS, where the app data screen uses it.
func FileChanged(info os.FileInfo) time.Time { return info.ModTime() }
