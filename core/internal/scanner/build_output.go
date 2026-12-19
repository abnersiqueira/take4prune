package scanner

import (
	"fmt"
	"io/fs"
	"os"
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
				safety, action := model.SafetySafe, model.ActionDeletePath
				reason := fmt.Sprintf("%s in a project untouched for %d days.", rule.label, daysIdle)
				recreation := "The next build recreates it automatically."
				if mayHoldUserFiles(p) {
					safety, action = model.SafetyReview, model.ActionTrashPath
					reason = cfg.Tr("O git não ignora tudo nesta pasta.", "Git does not ignore everything in this folder.")
					recreation = cfg.Tr(
						"Pode ter arquivos seus, pois o git não confirma que tudo aqui é gerado. Vai para a Lixeira.",
						"It may hold your own files, since git does not confirm that everything here is generated. It goes to the Trash.")
				}
				cat.Items = append(cat.Items, model.CleanupItem{
					ID:           MakeItemID(model.CatBuildOutput, p),
					CategoryID:   model.CatBuildOutput,
					Name:         filepath.Base(parent) + "/" + name,
					Subtitle:     fmt.Sprintf("%s · idle %d days", rule.label, daysIdle),
					Path:         p,
					SizeBytes:    size,
					Safety:       safety,
					Action:       action,
					Reason:       reason,
					Recreation:   recreation,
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

	return cat
}

// mayHoldUserFiles reports whether dist/ or build/, names people also use for sources and assets,
// has anything git does not ignore. The other build folders are named by the tool that creates them.
func mayHoldUserFiles(dir string) bool {
	name := filepath.Base(dir)
	if name != "dist" && name != "build" {
		return false
	}
	out, err := RunCommand(5*time.Second, filepath.Dir(dir), "git", "ls-files", "--cached", "--others", "--exclude-standard", "--", name)
	return err != nil || out != ""
}
