package apps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// Pick is a row the user chose. OlderThan, in days, limits media; 0 means all of it.
type Pick struct {
	ID        string
	OlderThan int
}

// ParsePicks reads "id@90,id".
func ParsePicks(s string) ([]Pick, error) {
	var picks []Pick
	for _, field := range strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == ' ' }) {
		id, days, limited := strings.Cut(field, "@")
		p := Pick{ID: id}
		if limited {
			p.OlderThan, _ = strconv.Atoi(days)
		}
		if id == "" || limited && p.OlderThan <= 0 {
			return nil, fmt.Errorf("invalid item: %s", field)
		}
		picks = append(picks, p)
	}
	if len(picks) == 0 {
		return nil, errors.New("pass --ids <id1@days,id2>")
	}
	return picks, nil
}

// RemoveData deletes the chosen rows of view, or moves them to the Trash with UseTrash.
func RemoveData(r Roots, cfg model.Settings, sys System, view DataView, picks []Pick, now time.Time, dryRun bool) (model.CleanResult, error) {
	res := model.CleanResult{StartedAt: time.Now(), DryRun: dryRun, Outcomes: []model.CleanItemOutcome{}}
	rows := make([]DataRow, len(picks))
	for i, p := range picks {
		found := slices.IndexFunc(view.Rows, func(row DataRow) bool { return row.ID == p.ID && !row.Unreadable })
		if found < 0 {
			return res, ErrStalePlan
		}
		rows[i] = view.Rows[found]
		if p.OlderThan > 0 && !rows[i].Kind.media() {
			return res, fmt.Errorf(cfg.Tr("%s: a idade só vale para mídias", "%s: the age only applies to media"), rows[i].Name)
		}
	}
	apps := Discover(r)
	i := slices.IndexFunc(apps, func(a App) bool { return a.Path == view.App.Path && a.BundleID == view.App.BundleID })
	if i < 0 {
		return res, ErrStalePlan
	}
	app := apps[i]
	if sys.Running(app.Path) && (dryRun || !exited(sys, app.Path)) {
		return res, stillOpen(cfg, app)
	}

	d := dataRemover{r: r, cfg: cfg, sys: sys, view: view, app: app, items: related(r, cfg, newMatcher(r, apps), app), now: now, dryRun: dryRun}
	for i, row := range rows {
		out := model.CleanItemOutcome{ItemID: row.ID, Name: app.Name + " · " + row.Name, Path: row.Path, Action: "app_data", DryRun: dryRun}
		if row.Kind.media() {
			d.removeMedia(row, picks[i].OlderThan, &out)
		} else {
			d.removeWhole(row, &out)
			if kind := mediaKind(row.Path); row.Kind == RowFile && kind != "" { // the history does not name media
				out.Name, out.Path = app.Name+" · "+mediaName(cfg, kind), ""
			}
		}
		out.Success = out.Error == ""
		res.Outcomes = append(res.Outcomes, out)
		res.ReclaimedBytes += out.ReclaimedBytes
		if out.Success {
			res.CleanedCount++
		} else {
			res.FailedCount++
		}
	}
	res.FinishedAt = time.Now()
	res.DiskAfter = platform.GetDiskInfo()
	return res, nil
}

type dataRemover struct {
	r      Roots
	cfg    model.Settings
	sys    System
	view   DataView
	app    App
	items  []Item // what belongs to the app now
	now    time.Time
	dryRun bool
}

// check repeats, right before removing, what may have changed since the user looked.
func (d dataRemover) check(path, warned string) error {
	owned := slices.ContainsFunc(d.items, func(it Item) bool {
		return path == it.Path && inside(d.r.Library, path) != nil || inside(it.Path, path) != nil
	})
	info, err := os.Lstat(path)
	if !owned || path != filepath.Clean(path) || err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf(d.cfg.Tr("Não pertence mais ao %s ou está na lista de ignorados.", "It no longer belongs to %s or is on the ignored list."), d.app.Name)
	}
	// The user is waiting for exactly this, and a chat app may hold hundreds of thousands of files.
	if git := gitWarningIn(d.cfg, path, time.Minute); git != "" && !strings.Contains(warned, git) {
		return errors.New(git)
	}
	return nil
}

func (d dataRemover) removeWhole(row DataRow, out *model.CleanItemOutcome) {
	if !exists(row.Path) {
		return
	}
	if err := d.check(row.Path, row.Warning); err != nil {
		out.Error = err.Error()
		return
	}
	paths := []string{row.Path}
	if row.Kind == RowFile {
		for _, suffix := range databaseCompanions {
			paths = append(paths, row.Path+suffix)
		}
	}
	// The database goes first: without its companions, one that stayed could lose its latest changes.
	for _, path := range paths {
		if exists(path) && out.Error == "" {
			dispose(d.cfg, d.sys, path, false, d.dryRun, out)
		}
	}
}

func (d dataRemover) removeMedia(row DataRow, days int, out *model.CleanItemOutcome) {
	trash := ""
	if d.cfg.UseTrash {
		name := strings.ReplaceAll(d.app.Name+" · "+row.Name, "/", "-")
		trash = filepath.Join(platform.TrashDir(), name+" "+time.Now().Format("2006-01-02 150405"))
	}
	var reason error
	fail := func(err error) {
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		out.RemainingCount++
		if reason == nil {
			reason = err
		}
	}
	for _, folder := range d.view.MediaFolders {
		if !exists(folder) {
			continue
		}
		if err := d.check(folder, ""); err != nil {
			fail(err)
			continue
		}
		// Through root, a subfolder swapped for a link cannot lead anywhere else.
		root, err := os.OpenRoot(folder)
		if err != nil {
			fail(err)
			continue
		}
		_ = filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				fail(err)
				return nil
			}
			if e.IsDir() {
				if path != folder && isProgram(filepath.Base(path)) {
					return fs.SkipDir
				}
				return nil
			}
			if !e.Type().IsRegular() || mediaKind(path) != row.Kind {
				return nil
			}
			info, err := e.Info()
			if err != nil {
				fail(err)
				return nil
			}
			if platform.FileChanged(info).After(d.view.TakenAt) || !olderThan(info, d.now, days) {
				return nil
			}
			if !d.dryRun {
				if trash != "" {
					err = d.moveTo(trash, path)
				} else if rel, relErr := filepath.Rel(folder, path); relErr == nil {
					err = root.Remove(rel)
				}
				if err != nil {
					fail(err)
					return nil
				}
			}
			out.Files++
			if trash != "" {
				out.TrashedBytes += platform.FileUsage(info)
			} else {
				out.ReclaimedBytes += platform.FileUsage(info)
			}
			return nil
		})
		root.Close()
	}
	if trash != "" && out.Files > 0 && !d.dryRun {
		out.TrashedTo = trash
	}
	if out.RemainingCount > 0 {
		out.Error = fmt.Sprintf(d.cfg.Tr("%d arquivo(s) não saíram: %s", "%d file(s) stayed: %s"), out.RemainingCount, plainReason(d.cfg, reason))
	}
}

// moveTo keeps the file's place in the Library, so putting it back is possible by hand.
func (d dataRemover) moveTo(trash, path string) error {
	rel, err := filepath.Rel(d.r.Library, path)
	if err != nil {
		return err
	}
	dest := filepath.Join(trash, rel)
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	return os.Rename(path, dest)
}

// plainReason leaves out the file's name, which may be private and goes into the history.
func plainReason(cfg model.Settings, err error) string {
	if errors.Is(err, fs.ErrPermission) {
		return deniedMessage(cfg)
	}
	var onPath *fs.PathError
	var onLink *os.LinkError
	switch {
	case errors.As(err, &onPath):
		return onPath.Err.Error()
	case errors.As(err, &onLink):
		return onLink.Err.Error()
	}
	return err.Error()
}
