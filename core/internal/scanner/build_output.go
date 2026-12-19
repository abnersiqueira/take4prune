package scanner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
)

type buildDirRule struct {
	dirName    string
	markerFile string // Only match if sibling project marker exists (prevents deleting unrelated folders named "build" or "target")
	label      string
}

var buildRules = []buildDirRule{
	{dirName: "target", markerFile: "Cargo.toml", label: "Rust target"},
	{dirName: "target", markerFile: "pom.xml", label: "Maven target"},
	{dirName: ".next", markerFile: "package.json", label: "Next.js build"},
	{dirName: ".nuxt", markerFile: "package.json", label: "Nuxt build"},
	{dirName: ".turbo", markerFile: "package.json", label: "Turborepo cache"},
	{dirName: "dist", markerFile: "package.json", label: "JS dist output"},
	{dirName: "build", markerFile: "package.json", label: "JS build output"},
	{dirName: "build", markerFile: "build.gradle", label: "Gradle build"},
	{dirName: "build", markerFile: "build.gradle.kts", label: "Gradle build"},
	{dirName: ".build", markerFile: "Package.swift", label: "SwiftPM .build"},
	{dirName: "__pycache__", markerFile: "", label: "Python __pycache__"},
}

// ScanBuildOutput locates regeneratable compiler/bundler artifacts in idle projects.
func ScanBuildOutput(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatBuildOutput,
		Title:       "Build output",
		Description: "Compiled artifacts (target, .next, dist, .build, __pycache__) from idle projects.",
		Icon:        "hammer",
		Order:       7,
		Available:   true,
	}

	idleDays := cfg.IdleProjectDays
	if idleDays <= 0 {
		idleDays = 14
	}
	cutoff := time.Now().Add(-time.Duration(idleDays) * 24 * time.Hour)
	deadline := time.Now().Add(5 * time.Second)
	seen := map[string]bool{}

	for _, root := range cfg.ScanRoots {
		expanded := platform.ExpandPath(root)
		if _, err := os.Stat(expanded); err != nil {
			continue
		}
		baseDepth := strings.Count(filepath.Clean(expanded), string(os.PathSeparator))

		_ = filepath.WalkDir(expanded, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if time.Now().After(deadline) {
				return fs.SkipAll
			}
			if !d.IsDir() {
				return nil
			}
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == ".venv" || name == "Library" {
				return filepath.SkipDir
			}

			parent := filepath.Dir(p)
			for _, rule := range buildRules {
				if name != rule.dirName {
					continue
				}
				if rule.markerFile != "" {
					if _, err := os.Stat(filepath.Join(parent, rule.markerFile)); err != nil {
						continue
					}
				}
				if seen[p] || IsExcluded(p, cfg.ExcludePaths) {
					return filepath.SkipDir
				}
				seen[p] = true

				lastMod := LatestActivityTime(parent)
				if !lastMod.IsZero() && lastMod.After(cutoff) && name != "__pycache__" {
					return filepath.SkipDir
				}

				size := DirSizeBounded(p, 2*time.Second)
				if size < 5*1024*1024 {
					return filepath.SkipDir
				}
				daysIdle := int(time.Since(lastMod).Hours() / 24)
				t := lastMod
				cat.Items = append(cat.Items, model.CleanupItem{
					ID:           MakeItemID(model.CatBuildOutput, p),
					CategoryID:   model.CatBuildOutput,
					Name:         filepath.Base(parent) + "/" + name,
					Subtitle:     fmt.Sprintf("%s · idle %d days", rule.label, daysIdle),
					Path:         p,
					SizeBytes:    size,
					Safety:       model.SafetySafe,
					Action:       model.ActionDeletePath,
					Reason:       fmt.Sprintf("%s in a project untouched for %d days.", rule.label, daysIdle),
					Recreation:   "The next build recreates it automatically.",
					LastModified: &t,
				})
				return filepath.SkipDir
			}

			depth := strings.Count(filepath.Clean(p), string(os.PathSeparator)) - baseDepth
			if depth > 4 {
				return filepath.SkipDir
			}
			return nil
		})
	}

	reviewUserFiles(cfg, cat.Items)
	return cat
}

// reviewUserFiles downgrades safe project folders (dependencies, venvs, builds) that may hold the user's work.
func reviewUserFiles(cfg model.Settings, items []model.CleanupItem) {
	for i := range items {
		it := &items[i]
		if it.Safety != model.SafetySafe {
			continue
		}
		if why := userFilesIn(cfg, it.Path); why != "" {
			it.Safety = model.SafetyReview
			it.Action = model.ActionTrashPath
			it.Reason = why
			it.Recreation = cfg.Tr(
				"Pode ter arquivos seus: "+why+". Vai para a Lixeira.",
				"It may hold your own files: "+why+". It goes to the Trash.")
		}
	}
}

// userFilesIn says why a folder that tools normally recreate may hold the user's work, or "".
func userFilesIn(cfg model.Settings, dir string) string {
	if holdsRepo(dir) {
		return cfg.Tr("contém um repositório git", "it contains a git repository")
	}
	// People also use these two names for sources and assets. The others belong to the tool that creates them.
	name := filepath.Base(dir)
	if name != "dist" && name != "build" {
		return ""
	}
	parent := filepath.Dir(dir)
	out, err := RunCommand(5*time.Second, parent, "git", "ls-files", "--cached", "--others", "--exclude-standard", "--", name)
	if err == nil && out == "" {
		// If an outer repository ignores the whole project, it says nothing about this folder.
		_, err = RunCommand(5*time.Second, parent, "git", "check-ignore", "-q", ".")
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 { // 1 means not ignored
			return ""
		}
	}
	return cfg.Tr("o git não confirma que tudo ali é gerado", "git does not confirm that everything there is generated")
}

// holdsRepo reports whether dir is or contains a git checkout. A folder it cannot read counts as one.
func holdsRepo(dir string) bool {
	if filepath.Base(dir) == ".build" {
		return false // SwiftPM keeps its own clones there
	}
	found := false
	deadline := time.Now().Add(10 * time.Second)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.Name() == ".git" || time.Now().After(deadline) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found || err != nil
}
