package apps

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

// Sizes in bytes. Variables only so tests can use small files.
var (
	bigRow int64 = 100_000_000 // what deserves its own row
	topRow int64 = 10_000_000  // the same, for a data folder with nothing big inside
)

// mediaAges are the age limits offered for media, in days.
var mediaAges = []int{30, 90, 365}

type RowKind string

const (
	RowVideo    RowKind = "video"
	RowPhoto    RowKind = "photo"
	RowAudio    RowKind = "audio"
	RowDocument RowKind = "document"
	RowFolder   RowKind = "folder"
	RowFile     RowKind = "file"
)

var mediaKinds = []RowKind{RowVideo, RowPhoto, RowAudio, RowDocument}

func (k RowKind) media() bool { return slices.Contains(mediaKinds, k) }

type Amount struct {
	Files     int   `json:"files,omitempty"`
	SizeBytes int64 `json:"size_bytes"`
}

func (a *Amount) add(b Amount) { a.Files += b.Files; a.SizeBytes += b.SizeBytes }

// DataRow is a part of an app's data that can be deleted on its own.
type DataRow struct {
	ID   string  `json:"id"`
	Kind RowKind `json:"kind"`
	Name string  `json:"name"`
	Path string  `json:"path,omitempty"` // empty for media, which is spread over DataView.MediaFolders
	Amount
	Older      map[int]Amount `json:"older,omitempty"` // media only: what is older than each of mediaAges
	Warning    string         `json:"warning,omitempty"`
	ByName     bool           `json:"by_name,omitempty"` // only matches the app's name: a guess
	Database   bool           `json:"database,omitempty"`
	Unreadable bool           `json:"unreadable,omitempty"`
}

// DataView is what the user sees about one app's data. The rows and OtherBytes add up to all of it.
type DataView struct {
	App          App       `json:"app"`
	Rows         []DataRow `json:"rows"`
	OtherBytes   int64     `json:"other_bytes"`
	MediaFolders []string  `json:"media_folders"`
	TakenAt      time.Time `json:"taken_at"`
}

var mediaExtensions = map[RowKind][]string{
	RowVideo:    {".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".3gp"},
	RowPhoto:    {".jpg", ".jpeg", ".png", ".heic", ".webp", ".gif", ".tiff"},
	RowAudio:    {".opus", ".ogg", ".mp3", ".m4a", ".aac", ".wav", ".caf", ".amr"},
	RowDocument: {".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".zip", ".rar"},
}

var (
	databaseExtensions = []string{".sqlite", ".sqlite3", ".db", ".sqlitedb"}
	databaseCompanions = []string{"-wal", "-shm", "-journal"}
	diskExtensions     = []string{".raw", ".img", ".qcow2", ".vmdk"}
	// packageExtensions are folders that macOS shows as one file. They break when a part is missing.
	packageExtensions = []string{".photoslibrary", ".app", ".bundle", ".framework", ".fcpbundle", ".logicx", ".band"}
)

func hasExt(name string, extensions []string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(name)))
}

// mediaKind returns "" when name is not media.
func mediaKind(name string) RowKind {
	for _, kind := range mediaKinds {
		if hasExt(name, mediaExtensions[kind]) {
			return kind
		}
	}
	return ""
}

func isPackage(name string) bool { return hasExt(name, packageExtensions) }

// fileAge is how long ago the file arrived or changed.
func fileAge(info os.FileInfo, now time.Time) time.Duration {
	return max(now.Sub(platform.FileChanged(info)), 0)
}

func olderThan(info os.FileInfo, now time.Time, days int) bool {
	return fileAge(info, now) >= time.Duration(days)*24*time.Hour
}

// knownName translates folders whose names say little. They are shown whole.
func knownName(cfg model.Settings, folder string) string {
	switch folder {
	case "OptGuideOnDeviceModel":
		return cfg.Tr("Modelo de IA do Chrome", "Chrome AI model")
	case "Service Worker":
		return cfg.Tr("Dados offline de sites", "Offline site data")
	case "IndexedDB":
		return cfg.Tr("Bancos de dados de sites", "Site databases")
	case "Cache", "Code Cache", "GPUCache":
		return "Cache"
	case "Extensions":
		return cfg.Tr("Extensões", "Extensions")
	}
	return ""
}

// isProgram tells folders whose images and documents belong to a program, not to the user.
func isProgram(folder string) bool {
	return isPackage(folder) || knownName(model.Settings{}, folder) != ""
}

// containerFolders are where every sandboxed app keeps everything, so what they hold is always mixed.
var containerFolders = []string{"Data", "Data/Documents", "Data/Library", "Data/Library/Application Support", "Data/Library/Caches"}

func mediaName(cfg model.Settings, kind RowKind) string {
	switch kind {
	case RowVideo:
		return cfg.Tr("Vídeos", "Videos")
	case RowPhoto:
		return cfg.Tr("Fotos", "Photos")
	case RowAudio:
		return cfg.Tr("Áudios", "Audio")
	}
	return cfg.Tr("Documentos", "Documents")
}

// tally adds up files of one media kind, in total and per age.
type tally struct {
	Amount
	older map[int]Amount
}

func (t *tally) add(o tally) {
	t.Amount.add(o.Amount)
	for days, a := range o.older {
		if t.older == nil {
			t.older = map[int]Amount{}
		}
		sum := t.older[days]
		sum.add(a)
		t.older[days] = sum
	}
}

// node is a folder or file with what is inside it already added up.
type node struct {
	path     string
	dir      bool
	size     int64
	media    map[RowKind]*tally
	children []node // only the big ones: everything else ends up in OtherBytes
	database bool   // is or contains one
	repo     bool   // is a repository
	git      bool   // is or contains one
	pack     bool   // is or contains a package
}

func (n *node) mediaSize() (total int64) {
	for _, t := range n.media {
		total += t.SizeBytes
	}
	return total
}

func (n *node) include(c node) {
	n.size += c.size
	n.database = n.database || c.database
	n.repo = n.repo || filepath.Base(c.path) == ".git"
	n.git = n.git || n.repo || c.git
	n.pack = n.pack || c.pack
	for kind, t := range c.media {
		if c.dir && isProgram(filepath.Base(c.path)) {
			break
		}
		if n.media[kind] == nil {
			n.media[kind] = &tally{}
		}
		n.media[kind].add(*t)
	}
	if c.size >= bigRow {
		n.children = append(n.children, c)
	}
}

func readNode(path string, info os.FileInfo, now time.Time) node {
	n := node{path: path, dir: info.IsDir(), media: map[RowKind]*tally{}}
	if !n.dir {
		n.size = platform.FileUsage(info)
		n.database = hasExt(path, databaseExtensions) || databaseOf(path) != ""
		if kind := mediaKind(path); kind != "" {
			one := Amount{1, n.size}
			t := &tally{Amount: one, older: map[int]Amount{}}
			for _, days := range mediaAges {
				if olderThan(info, now, days) {
					t.older[days] = one
				}
			}
			n.media[kind] = t
		}
		return n
	}
	n.pack = isPackage(path)
	entries, _ := os.ReadDir(path)
	places := map[string]int{} // file names to their place in files
	var files []node
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.IsDir() && !info.Mode().IsRegular() { // links may lead anywhere
			continue
		}
		c := readNode(filepath.Join(path, e.Name()), info, now)
		if c.dir {
			n.include(c)
			continue
		}
		// ReadDir sorts, so a database comes before its companions. Many have no known extension.
		if i, ok := places[databaseOf(e.Name())]; ok {
			files[i].size += c.size
			files[i].database = true
			continue
		}
		places[e.Name()] = len(files)
		files = append(files, c)
	}
	for _, f := range files {
		n.include(f)
	}
	return n
}

// databaseOf returns "a.sqlite" for "a.sqlite-wal", or "" for anything else.
func databaseOf(name string) string {
	for _, suffix := range databaseCompanions {
		if db, ok := strings.CutSuffix(name, suffix); ok {
			return db
		}
	}
	return ""
}

// viewer turns nodes into rows.
type viewer struct {
	cfg    model.Settings
	view   *DataView
	item   Item // the data folder being split
	media  map[RowKind]*tally
	byName bool // some media was only matched by name
}

func (v *viewer) split(n node, top bool) {
	name := filepath.Base(n.path)
	known := knownName(v.cfg, name)
	if rel, err := filepath.Rel(v.item.Path, n.path); err == nil && v.item.Folder == "Containers" {
		top = top || slices.Contains(containerFolders, rel)
	}
	switch {
	case n.size < bigRow && !top:
		v.view.OtherBytes += n.size
	case n.repo || !top && (!n.dir || known != "" || isPackage(name)):
		v.addRow(n, known)
	case !top && !n.git && !n.pack && n.mediaSize()*10 >= n.size*8:
		v.addMedia(n)
	case len(n.children) > 0:
		rest := n.size
		for _, c := range n.children {
			rest -= c.size
			v.split(c, false)
		}
		v.view.OtherBytes += rest
	case n.size >= topRow && v.item.Folder != "Preferences" && v.item.Folder != launchAgents:
		v.addRow(n, "")
	default:
		v.view.OtherBytes += n.size
	}
}

func (v *viewer) addRow(n node, name string) {
	row := DataRow{ID: itemID(n.path), Kind: RowFile, Name: name, Path: n.path, ByName: v.item.Match == MatchName, Amount: Amount{SizeBytes: n.size}}
	if n.dir {
		row.Kind = RowFolder
	}
	if row.Name == "" {
		if rel, err := filepath.Rel(v.item.Path, n.path); err == nil && rel != "." {
			row.Name = rel
		} else {
			row.Name = filepath.Base(n.path)
		}
	}
	// Caches hold databases too, but nothing the user would miss.
	row.Database = n.database && v.item.Folder != "Caches" && name != "Cache" || filepath.Base(n.path) == "IndexedDB"
	var warnings []string
	if n.git {
		warnings = append(warnings, gitFound(v.cfg))
	}
	if n.dir && isPackage(n.path) {
		warnings = append(warnings, v.cfg.Tr("Biblioteca ou pacote: tudo o que há dentro sai junto.", "Library or package: everything inside goes with it."))
	}
	if row.Database {
		warnings = append(warnings, v.cfg.Tr("Banco de dados: pode conter conversas ou contas.", "Database: may contain conversations or accounts."))
	}
	if !n.dir && hasExt(n.path, diskExtensions) {
		warnings = append(warnings, v.cfg.Tr("Disco virtual: contém suas máquinas e arquivos.", "Virtual disk: holds your machines and files."))
	}
	row.Warning = strings.Join(warnings, " ")
	v.view.Rows = append(v.view.Rows, row)
}

func (v *viewer) addMedia(n node) {
	v.view.MediaFolders = append(v.view.MediaFolders, n.path)
	v.byName = v.byName || v.item.Match == MatchName
	for kind, t := range n.media {
		if v.media[kind] == nil {
			v.media[kind] = &tally{}
		}
		v.media[kind].add(*t)
	}
	v.view.OtherBytes += n.size - n.mediaSize() - v.bigParts(n)
}

// bigParts gives the big parts of a media folder that are not media their own rows.
func (v *viewer) bigParts(n node) (total int64) {
	for _, c := range n.children {
		known := knownName(v.cfg, filepath.Base(c.path))
		switch {
		case c.dir && known == "":
			total += v.bigParts(c)
		case c.dir || mediaKind(c.path) == "":
			v.addRow(c, known)
			total += c.size
		}
	}
	return total
}

// InspectData splits an app's data into rows. Nothing is preselected.
func InspectData(r Roots, cfg model.Settings, appPath string, now time.Time) (DataView, error) {
	apps := Discover(r)
	i := slices.IndexFunc(apps, func(a App) bool { return a.Path == filepath.Clean(appPath) })
	if i < 0 {
		return DataView{}, fmt.Errorf(cfg.Tr("app não encontrado: %s", "app not found: %s"), appPath)
	}
	view := DataView{App: apps[i], Rows: []DataRow{}, MediaFolders: []string{}, TakenAt: now}
	items := related(r, cfg, newMatcher(r, apps), apps[i])
	nodes := make([]node, len(items))
	parallel(len(items), func(i int) {
		if info, err := os.Lstat(items[i].Path); err == nil {
			nodes[i] = readNode(items[i].Path, info, now)
		}
	})

	v := viewer{cfg: cfg, view: &view, media: map[RowKind]*tally{}}
	for i, n := range nodes {
		if n.path == "" { // gone meanwhile
			continue
		}
		v.item = items[i]
		view.App.SizeBytes += n.size
		view.App.ByName = view.App.ByName || v.item.Match == MatchName
		if !readable(n.path) {
			view.OtherBytes += n.size
			view.Rows = append(view.Rows, DataRow{ID: itemID(n.path), Kind: RowFolder, Name: filepath.Base(n.path), Path: n.path, Unreadable: true})
			continue
		}
		v.split(n, true)
	}
	view.App.SizeBytes += scanner.DirSizeBounded(view.App.Path, sizeTimeout)

	for kind, t := range v.media {
		row := DataRow{ID: itemID(string(kind) + ":" + view.App.Path), Kind: kind, Name: mediaName(cfg, kind), Amount: t.Amount, Older: t.older, ByName: v.byName}
		view.Rows = append(view.Rows, row)
	}
	slices.SortFunc(view.Rows, func(a, b DataRow) int {
		if a.Kind.media() != b.Kind.media() {
			if a.Kind.media() {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.SizeBytes, a.SizeBytes), cmp.Compare(a.ID, b.ID))
	})
	return view, nil
}
