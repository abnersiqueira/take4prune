package scanner

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

const (
	kindAndroid   = "android_sdk"
	kindAgentCLI  = "agent_cli"
	kindColima    = "colima"
	kindInstaller = "electron_builder"
)

// ReviewNow finds a review item again right before its removal: since the scan, an old version may
// have become the current one or a stopped VM may be running. It returns the item as it is now, or why it
// may not be removed.
func ReviewNow(cfg model.Settings, item model.CleanupItem) (model.CleanupItem, string) {
	var found []model.CleanupItem
	switch item.Kind {
	case "":
		if item.CategoryID == model.CatElectronCaches {
			if open, _ := chromiumAppOpen(item.Path); open {
				return item, appIsOpen(cfg)
			}
		}
		return item, ""
	case kindAndroid:
		found = androidItems(cfg)
	case kindAgentCLI:
		found = agentCLIItems(cfg)
	case kindColima:
		found = colimaItems(cfg)
	case kindInstaller:
		found = builderVersionItems(cfg, filepath.Dir(item.Path))
	}
	for _, now := range found {
		if now.ID == item.ID && now.Path == item.Path && slices.Equal(now.Paths, item.Paths) {
			return now, ""
		}
	}
	return item, cfg.Tr("mudou ou passou a ser usado desde a varredura", "it changed or is in use since the scan")
}

// openFiles lists what the user's processes have open, including the programs they run.
// ok is false when there is no way to tell.
func openFiles() (files []string, ok bool) {
	// Without a locale lsof escapes accents.
	out, err := RunCommand(20*time.Second, "", "env", "LC_ALL=en_US.UTF-8", "lsof", "-n", "-P", "-w", "-u", strconv.Itoa(os.Getuid()), "-Fn")
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) { // 1: some file could not be listed
		return nil, false
	}
	for line := range strings.Lines(out) {
		if name, isName := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "n"); isName && filepath.IsAbs(name) {
			files = append(files, name)
		}
	}
	return files, len(files) > 0
}

// anyInside reports whether one of files is dir or is inside it.
func anyInside(files []string, dir string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real // processes report real paths
	}
	return slices.ContainsFunc(files, func(f string) bool { return IsExcluded(f, []string{dir}) })
}
