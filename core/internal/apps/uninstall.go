package apps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

// ErrStalePlan means the selection no longer matches what the user was shown.
var ErrStalePlan = errors.New("the list changed, open the app again")

// exitTimeout is how long an app's processes may take to end after it quits. Tests shorten it.
var exitTimeout = 5 * time.Second

// Uninstall deletes the selected items of plan and pending, or moves them to the Trash with UseTrash, the app first.
// It returns the items that are still waiting: those that failed after their app was gone.
func Uninstall(r Roots, cfg model.Settings, sys System, plan Plan, pending []Item, ids []string, dryRun bool) (model.CleanResult, []Item, error) {
	res := model.CleanResult{StartedAt: time.Now(), DryRun: dryRun, Outcomes: []model.CleanItemOutcome{}}
	selected, err := choose(plan, pending, ids)
	if err != nil {
		return res, pending, err
	}
	if plan.App != nil && slices.ContainsFunc(selected, func(it Item) bool { return it.AppPath == "" }) {
		if exists(plan.App.Path) && bundleID(plan.App.Path) != plan.App.BundleID {
			return res, pending, ErrStalePlan
		}
		if !closed(sys, plan, selected, dryRun) {
			return res, pending, stillOpen(cfg, *plan.App)
		}
	}

	waiting := slices.Clone(pending)
	for i, it := range selected {
		out := remove(r, cfg, sys, it, dryRun)
		res.Outcomes = append(res.Outcomes, out)
		res.ReclaimedBytes += out.ReclaimedBytes // partial failures also free space
		if out.Success {
			res.CleanedCount++
			if !dryRun {
				waiting = slices.DeleteFunc(waiting, func(w Item) bool { return w.ID == it.ID })
			}
			continue
		}
		res.FailedCount++
		gone := plan.App != nil && !exists(plan.App.Path)
		if it.Match == MatchApp {
			if gone { // Finder may finish after an error, for example a timeout with the password still open
				for _, rest := range selected[i+1:] {
					waiting = wait(waiting, rest, plan.App.Path)
				}
			}
			break // without the app gone, its data is still in use
		}
		if gone {
			waiting = wait(waiting, it, plan.App.Path)
		}
	}
	res.FinishedAt = time.Now()
	res.DiskAfter = platform.GetDiskInfo()
	return res, waiting, nil
}

func wait(waiting []Item, it Item, appPath string) []Item {
	if it.AppPath != "" { // already waiting
		return waiting
	}
	it.AppPath = appPath
	return append(waiting, it)
}

// choose finds the selected items, the app first. A pending item wins over its copy in the last plan.
func choose(plan Plan, pending []Item, ids []string) ([]Item, error) {
	var selected []Item
	for _, it := range slices.Concat(pending, plan.Items) {
		if slices.Contains(ids, it.ID) && !slices.ContainsFunc(selected, func(s Item) bool { return s.ID == it.ID }) {
			selected = append(selected, it)
		}
	}
	for _, id := range ids {
		if !slices.ContainsFunc(selected, func(it Item) bool { return it.ID == id }) {
			return nil, ErrStalePlan
		}
	}
	slices.SortStableFunc(selected, func(a, b Item) int {
		if (a.Match == MatchApp) == (b.Match == MatchApp) {
			return 0
		}
		if a.Match == MatchApp {
			return -1
		}
		return 1
	})
	return selected, nil
}

// closed reports whether the app is closed. LaunchAgents would reopen it, so they are unloaded first,
// and helper processes may take a moment to end.
func closed(sys System, plan Plan, selected []Item, dryRun bool) bool {
	if !sys.Running(plan.App.Path) {
		return true
	}
	if dryRun {
		return false
	}
	for _, it := range plan.Items {
		chosen := slices.ContainsFunc(selected, func(s Item) bool { return s.ID == it.ID })
		if it.Folder == launchAgents && (chosen || it.Match == MatchService) {
			_ = sys.Bootout(it.Path) // fails when it was not loaded
		}
	}
	return exited(sys, plan.App.Path)
}

// exited waits a moment for the app's processes to end.
func exited(sys System, appPath string) bool {
	for deadline := time.Now().Add(exitTimeout); time.Now().Before(deadline); time.Sleep(exitTimeout / 25) {
		if !sys.Running(appPath) {
			return true
		}
	}
	return false
}

func stillOpen(cfg model.Settings, app App) error {
	return fmt.Errorf(cfg.Tr("O %s continua aberto. Feche-o e tente de novo.", "%s is still open. Quit it and try again."), app.Name)
}

func remove(r Roots, cfg model.Settings, sys System, it Item, dryRun bool) model.CleanItemOutcome {
	out := model.CleanItemOutcome{ItemID: it.ID, Name: it.Name, Path: it.Path, Action: "uninstall", DryRun: dryRun}
	if !exists(it.Path) {
		out.Success = true
		return out
	}
	if err := check(r, cfg, it); err != nil {
		out.Error = err.Error()
		return out
	}
	if it.Folder == launchAgents && !dryRun {
		_ = sys.Bootout(it.Path) // fails when it was not loaded, which is what we want
	}
	dispose(cfg, sys, it.Path, it.Match == MatchApp, dryRun, &out)
	out.Success = out.Error == ""
	return out
}

// dispose deletes path for good, or moves it to the Trash with UseTrash, and adds the result to out.
func dispose(cfg model.Settings, sys System, path string, isApp, dryRun bool, out *model.CleanItemOutcome) {
	size := scanner.DirSizeBounded(path, sizeTimeout)
	if !cfg.UseTrash {
		if !dryRun {
			if err := erase(cfg, sys, path, isApp); err != nil {
				out.Error = err.Error()
				size -= scanner.DirSizeBounded(path, sizeTimeout)
			}
		}
		out.ReclaimedBytes += max(size, 0)
		return
	}
	if !platform.CanWrite(filepath.Dir(path)) {
		out.Error = cfg.Tr("A pasta é protegida: ali o Finder apagaria em definitivo.", "The folder is protected: Finder would delete it permanently there.")
		return
	}
	if dryRun {
		out.TrashedBytes += size
		return
	}
	dest, err := sys.Trash(path)
	switch {
	case err != nil:
		out.Error = err.Error()
	case dest == "" && exists(path):
		out.Error = cfg.Tr("Não foi movido. A senha pode ter sido cancelada.", "It was not moved. The password may have been cancelled.")
	case dest == "":
		out.Error = cfg.Tr("Saiu do lugar, mas não está na Lixeira.", "It is gone, but not in the Trash.")
	default:
		if out.TrashedTo == "" {
			out.TrashedTo = dest
		}
		out.TrashedBytes += size
	}
}

// erase deletes path for good. Only an app may need the administrator.
func erase(cfg model.Settings, sys System, path string, isApp bool) error {
	if isApp && needsAdmin(path) {
		return sys.EraseAsAdmin(path)
	}
	err := os.RemoveAll(path)
	if errors.Is(err, fs.ErrPermission) {
		return errors.New(deniedMessage(cfg))
	}
	return err
}

func deniedMessage(cfg model.Settings) string {
	return cfg.Tr(
		"O macOS não deixou apagar tudo. Libere o Acesso Total ao Disco para o Take4Prune em Ajustes > Privacidade e Segurança e tente de novo.",
		"macOS did not allow deleting everything. Give Take4Prune Full Disk Access in Settings > Privacy & Security and try again.")
}

// needsAdmin finds out before anything is deleted, so a cancelled password never leaves half an app.
func needsAdmin(app string) bool {
	if !platform.CanWrite(filepath.Dir(app)) {
		return true
	}
	return filepath.WalkDir(app, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && !platform.CanWrite(path) {
			return fs.ErrPermission
		}
		return nil
	}) != nil
}

// check repeats, right before removing, everything that may have changed since the plan was shown.
func check(r Roots, cfg model.Settings, it Item) error {
	if err := validate(r, it); err != nil {
		return err
	}
	if it.Match == MatchApp {
		return nil
	}
	if why := scanner.NotSafeNow(cfg, model.CleanupItem{Path: it.Path}); why != "" {
		return errors.New(why)
	}
	if git := gitWarning(cfg, it.Path); git != "" && !strings.Contains(it.Warning, git) {
		return errors.New(git)
	}
	return nil
}

// validate only lets through an app in the listed folders or an entry of the known Library folders.
func validate(r Roots, it Item) error {
	refuse := fmt.Errorf("refusing path: %s", it.Path)
	if it.Path == "" || it.Path != filepath.Clean(it.Path) {
		return refuse
	}
	if info, err := os.Lstat(it.Path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return refuse
	}
	switch it.Match {
	case MatchApp:
		for _, root := range r.Apps {
			parts := inside(root, it.Path)
			if len(parts) == 0 || len(parts) > 2 || filepath.Ext(it.Path) != ".app" {
				continue
			}
			if len(parts) == 1 || filepath.Ext(parts[0]) != ".app" {
				return nil
			}
		}
	case MatchExact, MatchName, MatchLeftover:
		parts := inside(r.Library, it.Path)
		if len(parts) == 2 && slices.Contains(dataFolders, parts[0]) {
			return nil
		}
		if len(parts) == 3 && parts[0] == appSupport && it.Match == MatchName {
			return nil
		}
	}
	return refuse
}

// inside splits path into its parts below root, or returns nil when a link in between leads elsewhere.
func inside(root, path string) []string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return nil
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || parent != filepath.Join(realRoot, filepath.Dir(rel)) {
		return nil
	}
	return strings.Split(rel, string(filepath.Separator))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
