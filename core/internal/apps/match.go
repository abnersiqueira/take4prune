package apps

import (
	"cmp"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

const (
	appSupport   = "Application Support"
	launchAgents = "LaunchAgents"

	sizeTimeout = 10 * time.Second
	gitTimeout  = 5 * time.Second

	leftoverIdleDays = 30
)

// dataFolders are the parts of ~/Library where apps keep files named after themselves.
var dataFolders = []string{
	appSupport, "Caches", "Containers", "Group Containers", "Application Scripts", "Preferences",
	"HTTPStorages", "WebKit", "Saved Application State", "Logs", launchAgents,
}

// leftoverFolders skips LaunchAgents, often made by command line tools, and the
// folders named after a developer team, which do not say which app they belong to.
var leftoverFolders = []string{
	appSupport, "Caches", "Containers", "Preferences", "HTTPStorages", "WebKit", "Saved Application State", "Logs",
}

var identifierShape = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9_-]+){2,}$`)

// entry is something directly inside one of the folders above.
type entry struct {
	path, folder string
	id           string // the name in lower case, without .plist and the like
}

func readEntries(root string, folders []string) []entry {
	var all []entry
	for _, folder := range folders {
		dir := filepath.Join(root, folder)
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			// A link may point at another disk or at someone else's data.
			if f.Type()&os.ModeSymlink != 0 || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			all = append(all, entry{filepath.Join(dir, f.Name()), folder, trimSuffix(f.Name())})
		}
	}
	return all
}

func trimSuffix(name string) string {
	id := strings.ToLower(name)
	for _, suffix := range []string{".plist", ".binarycookies", ".savedstate"} {
		if trimmed, ok := strings.CutSuffix(id, suffix); ok {
			return trimmed
		}
	}
	return id
}

// normalize makes "T3 Code (Beta)" and "t3-code-beta" equal. Very short names match too much to be useful.
func normalize(name string) string {
	s := strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			return unicode.ToLower(c)
		}
		return -1
	}, name)
	if len(s) < 3 {
		return ""
	}
	return s
}

func isApple(id string) bool {
	return strings.Contains(id+".", "com.apple.")
}

// owners maps an identifier or group to the app that declares it, or to "" when several do.
type owners map[string]string

func claim(apps []App) owners {
	o := owners{}
	for _, a := range apps {
		for _, id := range append(slices.Clone(a.ids), a.groups...) {
			if owner, taken := o[id]; taken && owner != a.Path {
				o[id] = ""
			} else {
				o[id] = a.Path
			}
		}
	}
	return o
}

// matcher answers what belongs to each of the installed apps.
type matcher struct {
	owners  owners
	entries []entry
	agents  map[string]string // LaunchAgent path to the program it starts
}

func newMatcher(r Roots, apps []App) matcher {
	m := matcher{owners: claim(apps), entries: readEntries(r.Library, dataFolders), agents: map[string]string{}}
	for _, e := range m.entries {
		if e.folder == launchAgents {
			m.agents[e.path] = program(e.path)
		}
	}
	return m
}

// match returns "" when e does not belong to a.
func (m matcher) match(a App, e entry) Match {
	if owner, taken := m.owners[e.id]; taken {
		if owner == a.Path {
			return MatchExact
		}
		return ""
	}
	if e.folder == launchAgents {
		if strings.HasPrefix(m.agents[e.path], a.Path+"/") {
			return MatchExact
		}
	}
	if isApple(e.id) {
		return ""
	}
	names := []string{normalize(e.id)}
	if identifierShape.MatchString(e.id) {
		names = append(names, normalize(e.id[strings.LastIndex(e.id, ".")+1:]))
	}
	for _, own := range a.names {
		if n := normalize(own); n != "" && slices.Contains(names, n) {
			return MatchName
		}
	}
	return ""
}

// program returns what a launchd plist starts.
func program(plist string) string {
	return cmp.Or(plistValue(plist, "Program"), plistValue(plist, "ProgramArguments.0"))
}

// List returns the installed apps with their sizes, largest first.
func List(r Roots, cfg model.Settings) []App {
	apps := Discover(r)
	m := newMatcher(r, apps)
	parallel(len(apps), func(i int) {
		apps[i].SizeBytes = scanner.DirSizeBounded(apps[i].Path, sizeTimeout)
		for _, it := range related(r, cfg, m, apps[i]) {
			apps[i].SizeBytes += scanner.DirSizeBounded(it.Path, sizeTimeout)
			apps[i].ByName = apps[i].ByName || it.Match == MatchName
		}
	})
	slices.SortStableFunc(apps, func(a, b App) int { return cmp.Compare(b.SizeBytes, a.SizeBytes) })
	return apps
}

// related finds the app's data in the user's Library, leaving out what the user ignores.
func related(r Roots, cfg model.Settings, m matcher, app App) []Item {
	var items []Item
	for _, e := range m.entries {
		if match := m.match(app, e); match != "" {
			items = append(items, Item{Path: e.path, Folder: e.folder, Match: match})
		}
	}
	for _, v := range vendorFolders(r, app) {
		// Already counted when the vendor's whole folder matches too.
		if !slices.ContainsFunc(items, func(it Item) bool { return strings.HasPrefix(v.Path, it.Path+"/") }) {
			items = append(items, v)
		}
	}
	return slices.DeleteFunc(items, func(it Item) bool { return ignored(cfg, it.Path) })
}

// Inspect lists everything related to one app.
func Inspect(r Roots, cfg model.Settings, appPath string) (Plan, error) {
	apps := Discover(r)
	i := slices.IndexFunc(apps, func(a App) bool { return a.Path == filepath.Clean(appPath) })
	if i < 0 {
		return Plan{}, fmt.Errorf(cfg.Tr("app não encontrado: %s", "app not found: %s"), appPath)
	}
	app := apps[i]
	m := newMatcher(r, apps)

	items := append([]Item{{Path: app.Path, Match: MatchApp}}, related(r, cfg, m, app)...)
	items = append(items, services(r, app)...)
	items = append(items, homeFolders(r, app)...)
	items = slices.DeleteFunc(items, func(it Item) bool { return it.Match != MatchApp && ignored(cfg, it.Path) })
	measure(cfg, items)

	order := []Match{MatchApp, MatchExact, MatchName, MatchService, MatchInfo}
	slices.SortStableFunc(items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(slices.Index(order, a.Match), slices.Index(order, b.Match)), cmp.Compare(b.SizeBytes, a.SizeBytes))
	})
	for _, it := range items {
		if it.Match == MatchApp || it.Match == MatchExact || it.Match == MatchName {
			app.SizeBytes += it.SizeBytes
			app.ByName = app.ByName || it.Match == MatchName
		}
	}
	return Plan{App: &app, Items: items}, nil
}

func ignored(cfg model.Settings, path string) bool {
	return scanner.NotSafeNow(cfg, model.CleanupItem{Path: path}) != ""
}

// measure fills in what the user needs to decide about each item.
func measure(cfg model.Settings, items []Item) {
	parallel(len(items), func(i int) {
		it := &items[i]
		it.ID = itemID(it.Path)
		it.Name = filepath.Base(it.Path)
		it.NeedsPassword = !platform.OwnedByUser(it.Path)
		it.Unreadable = !readable(it.Path)
		it.SizeBytes = scanner.DirSizeBounded(it.Path, sizeTimeout)
		switch it.Match {
		case MatchApp:
			it.Selected = true
		case MatchExact:
			it.Warning = gitWarning(cfg, it.Path)
			it.Selected = it.Warning == ""
		case MatchName:
			it.Warning = cfg.Tr("Associado só pelo nome. Confira antes.", "Matched by name only. Check it first.")
			if git := gitWarning(cfg, it.Path); git != "" {
				it.Warning += " " + git
			}
		case MatchService:
			it.Warning = cfg.Tr("Serviço do sistema. Remova pelo Finder, que apaga em definitivo.", "System service. Remove it in Finder, which deletes it permanently.")
		case MatchInfo:
			it.Warning = gitWarning(cfg, it.Path)
		}
	})
}

// readable is false for what macOS protects. In a container only the Data folder inside is protected.
func readable(path string) bool {
	return canList(path) && (!exists(filepath.Join(path, "Data")) || canList(filepath.Join(path, "Data")))
}

func canList(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.IsDir() {
		// macOS lets some protected folders open and only refuses to list them.
		if _, err := f.Readdirnames(1); err != nil && err != io.EOF {
			return false
		}
	}
	return true
}

// vendorFolders finds "Application Support/Google/Chrome" for an app called "Google Chrome".
func vendorFolders(r Roots, app App) []Item {
	var items []Item
	for _, vendor := range readEntries(r.Library, []string{appSupport}) {
		v := normalize(filepath.Base(vendor.path))
		if v == "" {
			continue
		}
		folder := filepath.Join(appSupport, filepath.Base(vendor.path))
		for _, e := range vendorEntries(r, app, folder, v) {
			items = append(items, Item{Path: e.path, Folder: folder, Match: MatchName})
		}
	}
	return items
}

func vendorEntries(r Roots, app App, folder, vendor string) []entry {
	products := []string{}
	for _, name := range app.names {
		if rest, ok := strings.CutPrefix(normalize(name), vendor); ok && rest != "" {
			products = append(products, rest)
		}
	}
	if len(products) == 0 {
		return nil
	}
	return slices.DeleteFunc(readEntries(r.Library, []string{folder}), func(e entry) bool {
		return !slices.Contains(products, normalize(filepath.Base(e.path)))
	})
}

// services finds what the app installed in /Library. Finder deletes those for good, so they are only shown.
func services(r Roots, app App) []Item {
	var items []Item
	for _, e := range readEntries(r.SysLibrary, []string{"LaunchDaemons", launchAgents, "PrivilegedHelperTools"}) {
		declared := slices.ContainsFunc(app.helpers, func(h string) bool { return strings.EqualFold(h, e.id) })
		if declared || e.folder != "PrivilegedHelperTools" && strings.HasPrefix(program(e.path), app.Path+"/") {
			items = append(items, Item{Path: e.path, Folder: e.folder, Match: MatchService})
		}
	}
	return items
}

// homeFolders finds ~/name and ~/.name. They often hold code or belong to other tools, so they are only shown.
func homeFolders(r Roots, app App) []Item {
	var items []Item
	files, _ := os.ReadDir(r.Home)
	for _, f := range files {
		name := normalize(f.Name())
		if f.IsDir() && name != "" && slices.ContainsFunc(app.names, func(n string) bool { return normalize(n) == name }) {
			items = append(items, Item{Path: filepath.Join(r.Home, f.Name()), Folder: "~", Match: MatchInfo})
		}
	}
	return items
}

// hasGit looks for a git repository inside dir. finished is false when it could not look everywhere.
func hasGit(dir string, timeout time.Duration) (found, finished bool) {
	deadline := time.Now().Add(timeout)
	finished = readable(dir)
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if time.Now().After(deadline) {
			finished = false
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if d.Name() == ".git" {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found, finished
}

// usedSince looks at every file, because writing deep inside a folder does not change the folder's date.
// It says yes when it could not look at everything in time.
func usedSince(path string, cutoff time.Time, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	used := false
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if time.Now().After(deadline) || err == nil && info.ModTime().After(cutoff) {
			used = true
			return fs.SkipAll
		}
		return nil
	})
	return used
}

func gitFound(cfg model.Settings) string {
	return cfg.Tr("Contém repositório git.", "Contains a git repository.")
}

func gitWarning(cfg model.Settings, path string) string { return gitWarningIn(cfg, path, gitTimeout) }

func gitWarningIn(cfg model.Settings, path string, timeout time.Duration) string {
	switch found, finished := hasGit(path, timeout); {
	case found:
		return gitFound(cfg)
	case !finished:
		return cfg.Tr("Não deu para conferir se há repositório git.", "Could not check for git repositories.")
	}
	return ""
}

// Leftovers lists data that no installed app seems to own. It can be wrong, so nothing is preselected.
func Leftovers(r Roots, cfg model.Settings, now time.Time) Plan {
	apps := Discover(r)
	installed := claim(apps)
	names := map[string]bool{}
	vendors := map[string]string{} // "com.microsoft" to the name of an installed app
	for _, a := range apps {
		for _, n := range a.names {
			names[normalize(n)] = true
		}
		if v := vendor(strings.ToLower(a.BundleID)); v != "" {
			vendors[v] = a.Name
		}
	}
	for _, root := range r.SystemApps {
		found, _ := filepath.Glob(filepath.Join(root, "*.app"))
		for _, p := range found {
			names[normalize(strings.TrimSuffix(filepath.Base(p), ".app"))] = true
		}
	}
	delete(names, "")

	claimed := func(id string) bool {
		for owner := range installed {
			if id == owner || strings.HasPrefix(id, owner+".") {
				return true
			}
		}
		return slices.ContainsFunc(strings.Split(id, ".")[1:], func(part string) bool { return names[normalize(part)] })
	}
	items := []Item{}
	for _, e := range readEntries(r.Library, leftoverFolders) {
		if !identifierShape.MatchString(e.id) || isApple(e.id) || claimed(e.id) || ignored(cfg, e.path) {
			continue
		}
		if usedSince(e.path, now.AddDate(0, 0, -leftoverIdleDays), gitTimeout) {
			continue
		}
		items = append(items, Item{Path: e.path, Folder: e.folder, Match: MatchLeftover})
	}
	measure(cfg, items)
	for i := range items {
		var warnings []string
		if app := vendors[vendor(trimSuffix(items[i].Name))]; app != "" {
			warnings = append(warnings, fmt.Sprintf(cfg.Tr("Pode ser compartilhado com o %s.", "May be shared with %s."), app))
		}
		if git := gitWarning(cfg, items[i].Path); git != "" {
			warnings = append(warnings, git)
		}
		items[i].Warning = strings.Join(warnings, " ")
	}
	slices.SortStableFunc(items, func(a, b Item) int { return cmp.Compare(b.SizeBytes, a.SizeBytes) })
	return Plan{Items: items}
}

// vendor returns "com.microsoft" for "com.microsoft.Word".
func vendor(id string) string {
	parts := strings.SplitN(id, ".", 3)
	if len(parts) < 3 {
		return ""
	}
	return parts[0] + "." + parts[1]
}
