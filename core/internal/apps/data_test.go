package apps

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

const group = "Group Containers/com.x.orca/"

// dataOf creates Orca with files of the given sizes, relative to ~/Library.
func dataOf(t *testing.T, files map[string]int) (Roots, string) {
	t.Helper()
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	for name, size := range files {
		put(t, filepath.Join(r.Library, name), strings.Repeat("x", size))
	}
	return r, app
}

func rowsOf(t *testing.T, cfg model.Settings, files map[string]int) (Roots, DataView) {
	t.Helper()
	r, app := dataOf(t, files)
	view, err := InspectData(r, cfg, app, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var want, got int64
	for _, size := range files {
		want += int64(size)
	}
	for _, row := range view.Rows {
		got += row.SizeBytes
	}
	if got+view.OtherBytes != want {
		t.Errorf("rows %d + other %d, want %d", got, view.OtherBytes, want)
	}
	return r, view
}

// row finds the only row with this kind and name.
func row(t *testing.T, view DataView, kind RowKind, name string) DataRow {
	t.Helper()
	var found []DataRow
	for _, r := range view.Rows {
		if r.Kind == kind && r.Name == name {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one %s %q, got %+v", kind, name, view.Rows)
	}
	return found[0]
}

var whatsApp = map[string]int{
	group + "Message/Media/a/b/v.mp4": 5000,
	group + "Message/Media/a/b/f.jpg": 2000,
	group + "ChatStorage.sqlite":      1500,
	group + "ChatStorage.sqlite-wal":  100,
	group + "x.json":                  50,
}

func TestWhatsAppLikeContainer(t *testing.T) {
	r, view := rowsOf(t, en, whatsApp)
	if v := row(t, view, "video", "Videos"); v.SizeBytes != 5000 || v.Files != 1 || v.Path != "" {
		t.Errorf("video: %+v", v)
	}
	if p := row(t, view, "photo", "Photos"); p.SizeBytes != 2000 {
		t.Errorf("photo: %+v", p)
	}
	if db := row(t, view, "file", "ChatStorage.sqlite"); db.SizeBytes != 1600 || !db.Database || !strings.Contains(db.Warning, "conversations") {
		t.Errorf("database: %+v", db)
	}
	if len(view.Rows) != 3 || view.OtherBytes != 50 {
		t.Errorf("rows=%+v other=%d", view.Rows, view.OtherBytes)
	}
	if want := []string{filepath.Join(r.Library, group, "Message")}; !slices.Equal(view.MediaFolders, want) {
		t.Errorf("media folders %v, want %v", view.MediaFolders, want)
	}
}

func TestImagesOfAProgramAreNotMedia(t *testing.T) {
	_, view := rowsOf(t, model.Settings{Language: "pt-BR"}, map[string]int{
		group + "Extensions/e/icon.png": 400, group + "Extensions/e/app.js": 3000,
	})
	row(t, view, "folder", "Extensões")
	if len(view.Rows) != 1 || len(view.MediaFolders) != 0 {
		t.Errorf("%+v", view)
	}
}

func TestPackagesAndRepositoriesAreNotMedia(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{
		group + "L.photoslibrary/a.jpg": 3000, group + "repo/b.jpg": 3000, group + "repo/.git/HEAD": 1,
	})
	row(t, view, "folder", "L.photoslibrary")
	if repo := row(t, view, "folder", "repo"); !strings.Contains(repo.Warning, "git") {
		t.Errorf("no git warning: %+v", repo)
	}
	if len(view.MediaFolders) != 0 {
		t.Errorf("media folders: %v", view.MediaFolders)
	}
}

func TestDescendsToTheBigFolder(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{group + "A/B/big.bin": 2000, group + "A/small": 10})
	row(t, view, "file", "A/B/big.bin")
	if view.OtherBytes != 10 {
		t.Errorf("other: %d", view.OtherBytes)
	}
}

func TestKnownFolderStopsTheDescent(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{group + "OptGuideOnDeviceModel/2025/weights.bin": 4000})
	if r := row(t, view, "folder", "Chrome AI model"); filepath.Base(r.Path) != "OptGuideOnDeviceModel" {
		t.Errorf("%+v", r)
	}
}

func TestTopFolder(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{
		"Caches/com.x.orca/a": 500, "Logs/com.x.orca/a": 50, "Preferences/com.x.orca.plist": 500,
	})
	if len(view.Rows) != 1 || view.OtherBytes != 550 || !strings.HasSuffix(view.Rows[0].Path, "/Caches/com.x.orca") {
		t.Errorf("%+v", view)
	}
}

func TestUpperCaseAndNoExtension(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{group + "m/VIDEO.MP4": 5000, group + "m/semextensao": 200})
	if row(t, view, "video", "Videos").SizeBytes != 5000 || view.OtherBytes != 200 {
		t.Errorf("%+v", view)
	}
}

func TestBigFileAmongMediaHasItsOwnRow(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{group + "m/v.mp4": 9000, group + "m/disk.img": 1500})
	if d := row(t, view, "file", "m/disk.img"); !strings.Contains(d.Warning, "Virtual disk") {
		t.Errorf("%+v", d)
	}
}

func TestAppWithoutData(t *testing.T) {
	_, view := rowsOf(t, en, nil)
	if view.Rows == nil || len(view.Rows) != 0 || view.OtherBytes != 0 {
		t.Errorf("%+v", view)
	}
}

func TestDataMatchedByNameSaysSo(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{"Application Support/orca/m/v.mp4": 5000, "Application Support/orca/big": 2000})
	for _, r := range view.Rows {
		if !r.ByName {
			t.Errorf("no warning: %+v", r)
		}
	}
}

func TestUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	r, app := dataOf(t, map[string]int{group + "x": 2000})
	dir := filepath.Join(r.Library, group)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	view, err := InspectData(r, en, app, time.Now())
	if err != nil || len(view.Rows) != 1 || !view.Rows[0].Unreadable {
		t.Fatalf("err=%v view=%+v", err, view)
	}
}

func TestAgesUseTheNewestDate(t *testing.T) {
	r, app := dataOf(t, map[string]int{group + "m/v.mp4": 5000})
	// The app keeps the original date of a video that arrived just now.
	old := time.Now().AddDate(0, 0, -400)
	if err := os.Chtimes(filepath.Join(r.Library, group, "m/v.mp4"), old, old); err != nil {
		t.Fatal(err)
	}
	for days, want := range map[int][3]int{0: {0, 0, 0}, 100: {1, 1, 0}} {
		view, err := InspectData(r, en, app, time.Now().AddDate(0, 0, days))
		if err != nil {
			t.Fatal(err)
		}
		v := row(t, view, "video", "Videos")
		if got := [3]int{v.Older[30].Files, v.Older[90].Files, v.Older[365].Files}; got != want {
			t.Errorf("%d days later: %v, want %v", days, got, want)
		}
	}
}

type fakeInfo struct {
	fs.FileInfo
	mod time.Time
}

func (f fakeInfo) ModTime() time.Time { return f.mod }
func (f fakeInfo) Sys() any           { return nil }

func TestFileAge(t *testing.T) {
	now := time.Now()
	if got := fileAge(fakeInfo{mod: now.AddDate(0, 0, -100)}, now); got < 99*24*time.Hour || got > 101*24*time.Hour {
		t.Errorf("100 days: %v", got)
	}
	if got := fileAge(fakeInfo{mod: now.Add(time.Hour)}, now); got != 0 {
		t.Errorf("a date in the future must count as new: %v", got)
	}
}

// The rest of Default is mostly media, but an extension's icon is still part of a program.
func TestSmallProgramFolderInsideMediaIsNotMedia(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{
		group + "Default/Media/v.mp4": 9000, group + "Default/Extensions/e/icon.png": 300, group + "Default/Cache/big.jpg": 1200,
	})
	row(t, view, "folder", "Cache")
	if len(view.Rows) != 2 || view.OtherBytes != 300 {
		t.Errorf("%+v", view)
	}
}

// Everything in a container sits in Data, next to settings and the user's documents.
func TestContainerDataIsNotAMediaFolder(t *testing.T) {
	const data = "Containers/com.x.orca/Data/"
	r, view := rowsOf(t, en, map[string]int{
		data + "Library/Media/v.mp4": 9000, data + "Documents/contract.pdf": 300, data + "Library/sticker.png": 200,
	})
	if len(view.Rows) != 1 || view.OtherBytes != 500 || !slices.Equal(view.MediaFolders, []string{filepath.Join(r.Library, data, "Library/Media")}) {
		t.Errorf("%+v", view)
	}
}

func TestDatabaseWithoutAKnownExtension(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{
		group + "postbox/db_sqlite": 300, group + "postbox/db_sqlite-wal": 2000, group + "lost-wal": 1500,
	})
	if db := row(t, view, "file", "postbox/db_sqlite"); db.SizeBytes != 2300 || !db.Database {
		t.Errorf("%+v", db)
	}
	if !row(t, view, "file", "lost-wal").Database {
		t.Errorf("no warning: %+v", view.Rows)
	}
}

func TestPackageHasAWarning(t *testing.T) {
	_, view := rowsOf(t, en, map[string]int{group + "L.photoslibrary/a.jpg": 3000})
	if l := row(t, view, "folder", "L.photoslibrary"); l.Warning == "" {
		t.Errorf("%+v", l)
	}
}
