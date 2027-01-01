package scanner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

const (
	// MinReportSizeBytes ignores tiny < 1MB noise in most cache categories.
	MinReportSizeBytes = 1 * 1024 * 1024
)

// MakeItemID creates a stable deterministic ID for a cleanup item.
func MakeItemID(cat model.CategoryID, key string) string {
	sum := sha256.Sum256([]byte(string(cat) + "::" + key))
	return string(cat) + "_" + hex.EncodeToString(sum[:8])
}

// DirSize calculates how much the files under root occupy, without following symlinks.
func DirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += platform.FileUsage(info)
			}
		}
		return nil
	})
	return total
}

// DirSizeBounded calculates directory size up to a max duration so gigantic trees never hang a scan.
func DirSizeBounded(root string, timeout time.Duration) int64 {
	deadline := time.Now().Add(timeout)
	var total int64
	var count int
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		count++
		if count%256 == 0 && time.Now().After(deadline) {
			return fs.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += platform.FileUsage(info)
			}
		}
		return nil
	})
	return total
}

// RunCommand executes a command with timeout and enriched PATH.
func RunCommand(timeout time.Duration, dir string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, findBinary(name), args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "PATH="+platform.CommonEnvPATH())
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return stdout.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// CommandExists checks if an executable exists in the enriched PATH.
func CommandExists(name string) bool {
	_, err := exec.LookPath(findBinary(name))
	return err == nil
}

// findBinary also looks outside PATH, because an app opened from Finder gets a PATH without Homebrew.
func findBinary(name string) string {
	if _, err := exec.LookPath(name); err == nil {
		return name
	}
	for _, dir := range filepath.SplitList(platform.ExtraBinaryPaths()) {
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p
		}
	}
	return name
}

// IsExcluded returns true if target matches any user-configured exclusion prefix.
func IsExcluded(target string, excludes []string) bool {
	cleanTarget := filepath.Clean(target)
	for _, ex := range excludes {
		if ex == "" {
			continue
		}
		cleanEx := filepath.Clean(platform.ExpandPath(ex))
		if cleanTarget == cleanEx || strings.HasPrefix(cleanTarget, cleanEx+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// touchesExcluded reports whether the user ignores p, something inside it or a folder that contains it.
func touchesExcluded(p string, excludes []string) bool {
	for _, ex := range excludes {
		if p != "" && ex != "" && (IsExcluded(p, []string{ex}) || IsExcluded(platform.ExpandPath(ex), []string{p})) {
			return true
		}
	}
	return false
}

// LatestActivityTime estimates the last time a project directory was actively worked on,
// checking top-level entries, .git/HEAD, .git/index, and shallow source files without descending into node_modules/target.
func LatestActivityTime(projectDir string) time.Time {
	var latest time.Time
	check := func(p string) {
		if info, err := os.Stat(p); err == nil {
			if info.ModTime().After(latest) {
				latest = info.ModTime()
			}
		}
	}
	check(projectDir)
	check(filepath.Join(projectDir, ".git", "HEAD"))
	check(filepath.Join(projectDir, ".git", "index"))
	check(filepath.Join(projectDir, ".git", "FETCH_HEAD"))
	check(filepath.Join(projectDir, "package.json"))
	check(filepath.Join(projectDir, "go.mod"))
	check(filepath.Join(projectDir, "Cargo.toml"))
	check(filepath.Join(projectDir, "pyproject.toml"))

	entries, err := os.ReadDir(projectDir)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if name == "node_modules" || name == ".git" || name == "target" || name == "dist" || name == "build" || name == ".next" || name == ".venv" {
				continue
			}
			if info, err := e.Info(); err == nil {
				if info.ModTime().After(latest) {
					latest = info.ModTime()
				}
			}
		}
	}
	return latest
}

// ParseHumanSize parses Docker/CLI sizes like "1.42GB", "709.2MB", "512kB", "0B".
func ParseHumanSize(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" || s == "0B" {
		return 0
	}
	// Strip parenthetical percentages e.g. "2.1GB (80%)"
	if idx := strings.Index(s, "("); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, ",", ".")
	upper := strings.ToUpper(s)

	multipliers := []struct {
		suffix string
		mult   float64
	}{
		{"TIB", 1024 * 1024 * 1024 * 1024},
		{"GIB", 1024 * 1024 * 1024},
		{"MIB", 1024 * 1024},
		{"KIB", 1024},
		{"TB", 1000 * 1000 * 1000 * 1000},
		{"GB", 1000 * 1000 * 1000},
		{"MB", 1000 * 1000},
		{"KB", 1000},
		{"B", 1},
	}

	for _, m := range multipliers {
		if strings.HasSuffix(upper, m.suffix) {
			numStr := strings.TrimSuffix(upper, m.suffix)
			if v, err := strconv.ParseFloat(numStr, 64); err == nil {
				return int64(v * m.mult)
			}
		}
	}
	if v, err := strconv.ParseFloat(upper, 64); err == nil {
		return int64(v)
	}
	return 0
}

// FriendlyPath shortens paths under $HOME to ~/...
func FriendlyPath(p string) string {
	home := platform.HomeDir()
	if home != "" && strings.HasPrefix(p, home) {
		rel := strings.TrimPrefix(p, home)
		if rel == "" {
			return "~"
		}
		return "~" + rel
	}
	return p
}

// FinalizeCategory sorts items descending by size and aggregates byte counts.
func FinalizeCategory(cat model.CategoryReport) model.CategoryReport {
	if cat.Items == nil {
		cat.Items = []model.CleanupItem{}
	}
	// Sort descending by size (simple insertion/bubble since lists are small-medium)
	for i := 1; i < len(cat.Items); i++ {
		for j := i; j > 0 && cat.Items[j].SizeBytes > cat.Items[j-1].SizeBytes; j-- {
			cat.Items[j], cat.Items[j-1] = cat.Items[j-1], cat.Items[j]
		}
	}
	var safe, review int64
	for _, it := range cat.Items {
		if it.Safety == model.SafetySafe {
			safe += it.SizeBytes
		} else {
			review += it.SizeBytes
		}
	}
	cat.SafeBytes = safe
	cat.ReviewBytes = review
	cat.TotalBytes = safe + review
	cat.ItemCount = len(cat.Items)
	return cat
}
