package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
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

// ReadTrash lists the Trash, refusing one whose contents would live somewhere else.
func ReadTrash() ([]os.DirEntry, error) {
	return readRealDir(TrashDir())
}

// readRealDir refuses symlinks and relative paths (HOME unset), so emptying never reaches other folders.
func readRealDir(dir string) ([]os.DirEntry, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("refusing non-absolute path: %s", dir)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("refusing %s: it is a link or not a folder", dir)
	}
	return os.ReadDir(dir)
}

// removeChildren deletes every entry inside dir, returning the ones that stayed and why.
func removeChildren(dir string) []model.RemainingItem {
	entries, err := readRealDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []model.RemainingItem{remainingItem(filepath.Base(dir), err)}
	}
	var remaining []model.RemainingItem
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			remaining = append(remaining, remainingItem(e.Name(), err))
		}
	}
	return remaining
}

func remainingItem(name string, err error) model.RemainingItem {
	reason := err
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		reason = pathErr.Err
	}
	return model.RemainingItem{
		Name:       name,
		Reason:     reason.Error(),
		Permission: errors.Is(err, fs.ErrPermission),
	}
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

// freeTrashName returns a name for base that is not taken in dir. Moving onto a taken one would
// replace a file or end up inside a folder.
func freeTrashName(dir, base string) string {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stamp := time.Now().Format("20060102-150405")
	name := base
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			return name
		}
		name = fmt.Sprintf("%s-%s%s", stem, stamp, ext)
		if i > 1 {
			name = fmt.Sprintf("%s-%s-%d%s", stem, stamp, i, ext)
		}
	}
}
