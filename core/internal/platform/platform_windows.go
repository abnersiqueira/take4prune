//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/take4/take4prune/internal/model"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// GetDiskInfo queries GetDiskFreeSpaceExW for the system drive on Windows.
func GetDiskInfo() model.DiskInfo {
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	root := drive + `\`
	ptr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return model.DiskInfo{MountPoint: root}
	}
	var freeBytesAvail, totalBytes, totalFreeBytes uint64
	r1, _, _ := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeBytesAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if r1 == 0 {
		return model.DiskInfo{MountPoint: root}
	}
	var used uint64
	if totalBytes > freeBytesAvail {
		used = totalBytes - freeBytesAvail
	}
	return model.DiskInfo{
		MountPoint: root,
		TotalBytes: totalBytes,
		FreeBytes:  freeBytesAvail,
		UsedBytes:  used,
	}
}

// HasFullDiskAccess is not gated by TCC on Windows.
func HasFullDiskAccess() bool {
	return true
}

// TrashDir returns empty on Windows since Recycle Bin is managed via Shell API.
func TrashDir() string {
	return ""
}

// MoveToTrash sends a file or folder to the Windows Recycle Bin using .NET FileIO.
func MoveToTrash(targetPath string) (string, error) {
	info, err := os.Lstat(targetPath)
	if err != nil {
		return "", err
	}
	escaped := strings.ReplaceAll(targetPath, "'", "''")
	method := "DeleteFile"
	if info.IsDir() {
		method = "DeleteDirectory"
	}
	script := fmt.Sprintf(
		`Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.FileIO.FileSystem]::%s('%s','OnlyErrorDialogs','SendToRecycleBin')`,
		method, escaped,
	)
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("failed sending to Recycle Bin: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return "Recycle Bin", nil
}

// EmptyTrash clears the Windows Recycle Bin.
func EmptyTrash() []model.RemainingItem {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Clear-RecycleBin -Force -ErrorAction SilentlyContinue")
	if out, err := cmd.CombinedOutput(); err != nil {
		return []model.RemainingItem{{
			Name:   "Recycle Bin",
			Reason: fmt.Sprintf("%v (%s)", err, strings.TrimSpace(string(out))),
		}}
	}
	return nil
}

func ExtraBinaryPaths() string {
	return ""
}

func AppCacheDir() string {
	if temp := os.Getenv("TEMP"); temp != "" {
		return temp
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp")
}

func ExtraAppCacheTargets() []CacheTarget {
	localAppData := os.Getenv("LOCALAPPDATA")
	appData := os.Getenv("APPDATA")
	return []CacheTarget{
		{
			Name:       "VS Code cached extensions",
			Subtitle:   "%APPDATA%\\Code\\CachedExtensionVSIXs",
			Path:       filepath.Join(appData, "Code", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded VSIX installers already unpacked by VS Code.",
			Recreation: "VS Code downloads extensions again when needed.",
		},
		{
			Name:       "Cursor cached extensions",
			Subtitle:   "%APPDATA%\\Cursor\\CachedExtensionVSIXs",
			Path:       filepath.Join(appData, "Cursor", "CachedExtensionVSIXs"),
			Safety:     model.SafetySafe,
			Reason:     "Old downloaded Cursor VSIX bundles.",
			Recreation: "Cursor downloads extensions again when needed.",
		},
		{
			Name:       "Windows User Temp",
			Subtitle:   "%LOCALAPPDATA%\\Temp",
			Path:       filepath.Join(localAppData, "Temp"),
			Safety:     model.SafetySafe,
			Reason:     "Temporary files left behind by installers and apps.",
			Recreation: "Apps recreate temp files as needed.",
		},
	}
}

func PackageCacheTargets() []CacheTarget {
	home := HomeDir()
	localAppData := os.Getenv("LOCALAPPDATA")
	return []CacheTarget{
		{
			Name:       "npm cache",
			Subtitle:   "%LOCALAPPDATA%\\npm-cache",
			Path:       filepath.Join(localAppData, "npm-cache"),
			Safety:     model.SafetySafe,
			Reason:     "Cached npm tarballs.",
			Recreation: "npm downloads packages again when needed.",
		},
		{
			Name:       "pnpm store",
			Subtitle:   "%LOCALAPPDATA%\\pnpm\\store",
			Path:       filepath.Join(localAppData, "pnpm", "store"),
			Safety:     model.SafetySafe,
			Reason:     "Unreferenced packages in pnpm store.",
			Recreation: "pnpm downloads packages again on install.",
			Command:    []string{"pnpm", "store", "prune"},
		},
		{
			Name:       "pip cache",
			Subtitle:   "%LOCALAPPDATA%\\pip\\Cache",
			Path:       filepath.Join(localAppData, "pip", "Cache"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python wheels.",
			Recreation: "pip downloads packages again when needed.",
		},
		{
			Name:       "uv cache",
			Subtitle:   "%LOCALAPPDATA%\\uv\\cache",
			Path:       filepath.Join(localAppData, "uv", "cache"),
			Safety:     model.SafetySafe,
			Reason:     "Cached Python wheels managed by uv.",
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
		"Microsoft",
		"Windows",
	}
}

// OwnedByUser is only meaningful on macOS, where apps can belong to the administrator.
func OwnedByUser(path string) bool { return true }

// CanWrite is only meaningful on macOS.
func CanWrite(dir string) bool { return true }

// FileUsage returns a file's size. Windows does not report what sparse files occupy here.
func FileUsage(info os.FileInfo) int64 { return info.Size() }

// FileChanged is only precise on macOS, where the app data screen uses it.
func FileChanged(info os.FileInfo) time.Time { return info.ModTime() }
