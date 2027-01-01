package scanner

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// oldVersion is a version of a CLI that is no longer the current one.
type oldVersion struct {
	name    string
	current string
	paths   []string
	again   string // how to get it back, when there is a command for it
}

// agentCLIItems offers versions of agent CLIs older than the current one. Without a clear current version,
// or while a process uses it, a version is not offered.
func agentCLIItems(cfg model.Settings) []model.CleanupItem {
	old := slices.Concat(oldCodexReleases(), oldClaudeVersions(), oldClaudeDesktopVersions(), oldBinaries())
	if len(old) == 0 {
		return nil
	}
	open, ok := openFiles()
	if !ok {
		return nil
	}
	var items []model.CleanupItem
	for _, v := range old {
		var size int64
		skip := false
		for _, p := range v.paths {
			skip = skip || touchesExcluded(p, cfg.ExcludePaths) || anyInside(open, p)
			size += DirSizeBounded(p, 2*time.Second)
		}
		if skip || size < 5*1024*1024 {
			continue
		}
		item := model.CleanupItem{
			ID:         MakeItemID(model.CatDevRuntimes, v.paths[0]),
			CategoryID: model.CatDevRuntimes,
			Kind:       kindAgentCLI,
			Name:       v.name,
			Subtitle:   cfg.Tr("Atual: ", "Current: ") + v.current + " · " + FriendlyPath(v.paths[0]),
			Path:       v.paths[0],
			SizeBytes:  size,
			Safety:     model.SafetyReview,
			Action:     model.ActionTrashPath,
			Reason:     cfg.Tr("Versão antiga que nenhum processo usa agora.", "Old version that no process is using now."),
			Recreation: cfg.Tr(
				"A versão atual continua instalada; você só perde a volta rápida para esta.",
				"The current version stays installed; you only lose the quick way back to this one."),
		}
		if len(v.paths) > 1 {
			item.Action, item.Paths = model.ActionTrashPaths, v.paths
		}
		items = append(items, item)
	}
	return items
}

// oldCodexReleases looks at ~/.codex/packages/<package>/releases/<version>, where `current` links to one.
func oldCodexReleases() []oldVersion {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		home = filepath.Join(platform.HomeDir(), ".codex")
	}
	links, _ := filepath.Glob(filepath.Join(home, "packages", "*", "current"))
	var old []oldVersion
	for _, link := range links {
		pkg := filepath.Dir(link)
		releases := filepath.Join(pkg, "releases")
		current, err := filepath.EvalSymlinks(link)
		if err != nil || !sameFile(filepath.Dir(current), releases) {
			continue
		}
		entries, _ := os.ReadDir(releases)
		for _, e := range entries {
			if e.IsDir() && compareVersions(e.Name(), filepath.Base(current)) < 0 {
				old = append(old, oldVersion{
					name:    "Codex " + leadingVersion(e.Name()) + " (" + filepath.Base(pkg) + ")",
					current: leadingVersion(filepath.Base(current)),
					paths:   []string{filepath.Join(releases, e.Name())},
				})
			}
		}
	}
	return old
}

// oldClaudeVersions looks at ~/.local/share/claude/versions. A version is a file named after it or a link to
// bundles/<version>@<hash>. ~/.local/bin/claude links to the current one.
func oldClaudeVersions() []oldVersion {
	home := platform.HomeDir()
	dir := filepath.Join(home, ".local", "share", "claude", "versions")
	bin := filepath.Join(home, ".local", "bin")
	target, err := os.Readlink(filepath.Join(bin, "claude"))
	if !filepath.IsAbs(target) {
		target = filepath.Join(bin, target)
	}
	if err != nil || !sameFile(filepath.Dir(target), dir) || !pathExists(target) {
		return nil
	}
	current := filepath.Base(target)
	byVersion := map[string][]string{}
	for _, d := range []string{filepath.Join(dir, "bundles"), dir} { // the bundle first: it has the size
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			version, _, _ := strings.Cut(e.Name(), "@")
			if e.Name() != "bundles" && compareVersions(version, current) < 0 {
				byVersion[version] = append(byVersion[version], filepath.Join(d, e.Name()))
			}
		}
	}
	var old []oldVersion
	for version, paths := range byVersion {
		old = append(old, oldVersion{name: "Claude Code " + version, current: current, paths: paths})
	}
	return old
}

// oldClaudeDesktopVersions looks at the copies of Claude Code that the Claude app downloads for itself.
func oldClaudeDesktopVersions() []oldVersion {
	if runtime.GOOS != "darwin" {
		return nil
	}
	dir := filepath.Join(platform.HomeDir(), "Library", "Application Support", "Claude", "claude-code")
	entries, _ := os.ReadDir(dir)
	newest := ""
	for _, e := range entries {
		if e.IsDir() && versionRe.MatchString(e.Name()) && (newest == "" || compareVersions(e.Name(), newest) > 0) {
			newest = e.Name()
		}
	}
	var old []oldVersion
	for _, e := range entries {
		if e.IsDir() && newest != "" && compareVersions(e.Name(), newest) < 0 {
			old = append(old, oldVersion{
				name:    "Claude Code " + e.Name() + " (Claude.app)",
				current: newest,
				paths:   []string{filepath.Join(dir, e.Name())},
			})
		}
	}
	return old
}

// oldBinaries looks for <name>.old and <name>.bak next to <name> in ~/.local/bin. Scripts stay out:
// they may be the user's own work.
func oldBinaries() []oldVersion {
	dir := filepath.Join(platform.HomeDir(), ".local", "bin")
	entries, _ := os.ReadDir(dir)
	var old []oldVersion
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		name := strings.TrimSuffix(e.Name(), ext)
		p := filepath.Join(dir, e.Name())
		if (ext != ".old" && ext != ".bak") || !e.Type().IsRegular() || !isNativeBinary(p) {
			continue
		}
		if !isNativeBinary(filepath.Join(dir, name)) {
			continue
		}
		old = append(old, oldVersion{name: e.Name(), current: name, paths: []string{p}})
	}
	return old
}

// isNativeBinary recognizes Mach-O, ELF and Windows executables. It follows links.
func isNativeBinary(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := f.Read(head); err != nil {
		return false
	}
	for _, magic := range []string{"\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\x7fELF", "MZ"} {
		if bytes.HasPrefix(head, []byte(magic)) {
			return true
		}
	}
	return false
}

var versionRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-((?:alpha|beta|rc|next|canary|nightly|dev|pre|preview)(?:[.-]?\d+)*))?`)

var prereleaseParts = regexp.MustCompile(`[a-z]+|\d+`)

func leadingVersion(s string) string { return versionRe.FindString(s) }

// compareVersions orders a and b by the version they start with. Names without one compare as equal, so
// they are never older than anything.
func compareVersions(a, b string) int {
	ma, mb := versionRe.FindStringSubmatch(a), versionRe.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return 0
	}
	for i := 1; i <= 3; i++ {
		if c := compareNumbers(ma[i], mb[i]); c != 0 {
			return c
		}
	}
	switch {
	case ma[4] == mb[4]:
		return 0
	case ma[4] == "": // a release comes after its prereleases
		return 1
	case mb[4] == "":
		return -1
	}
	pa, pb := prereleaseParts.FindAllString(ma[4], -1), prereleaseParts.FindAllString(mb[4], -1)
	for i := range min(len(pa), len(pb)) {
		if c := compareNumbers(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	return len(pa) - len(pb)
}

// compareNumbers compares as numbers when both are, and as text otherwise.
func compareNumbers(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		return na - nb
	}
	return strings.Compare(a, b)
}
