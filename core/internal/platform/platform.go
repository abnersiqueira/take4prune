package platform

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/take4/take4prune/internal/model"
)

// CacheTarget describes a known OS-specific cache directory or tool cache.
type CacheTarget struct {
	Name       string
	Subtitle   string
	Path       string
	Safety     model.SafetyLevel
	Reason     string
	Recreation string
	Command    []string // Optional native prune command instead of deleting directory
}

// OSName returns runtime.GOOS.
func OSName() string {
	return runtime.GOOS
}

// ArchName returns runtime.GOARCH.
func ArchName() string {
	return runtime.GOARCH
}

// HomeDir returns the user's home directory.
func HomeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// ExpandPath expands leading ~ to the user's home directory.
func ExpandPath(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" {
		return HomeDir()
	}
	if len(p) >= 2 && p[0] == '~' && (p[1] == '/' || p[1] == '\\') {
		return filepath.Join(HomeDir(), p[2:])
	}
	return p
}

// CommonEnvPATH returns an augmented PATH so bundled GUI apps find Homebrew, Docker, pnpm, etc.
func CommonEnvPATH() string {
	current := os.Getenv("PATH")
	extra := ExtraBinaryPaths()
	if extra == "" {
		return current
	}
	if current == "" {
		return extra
	}
	return extra + string(os.PathListSeparator) + current
}
