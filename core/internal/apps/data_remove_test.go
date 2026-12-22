package apps

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// chat is an app with the data of whatsApp, as the user saw it at now.
type chat struct {
	r    Roots
	app  string
	view DataView
	now  time.Time
}

func newChat(t *testing.T) chat {
	t.Helper()
	r, app := dataOf(t, whatsApp)
	// Later than the files' dates, whose clock is coarser.
	c := chat{r: r, app: app, now: time.Now().Add(time.Second)}
	c.look(t)
	return c
}

func (c *chat) look(t *testing.T) {
	t.Helper()
	view, err := InspectData(c.r, en, c.app, c.now)
	if err != nil {
		t.Fatal(err)
	}
	c.view = view
}

func (c chat) path(name string) string { return filepath.Join(c.r.Library, group, name) }

func (c chat) id(t *testing.T, kind RowKind) string {
	t.Helper()
	i := slices.IndexFunc(c.view.Rows, func(r DataRow) bool { return r.Kind == kind })
	if i < 0 {
		t.Fatalf("no %s row: %+v", kind, c.view.Rows)
	}
	return c.view.Rows[i].ID
}

func (c chat) remove(t *testing.T, cfg model.Settings, mac *fakeMac, picks ...Pick) model.CleanItemOutcome {
	t.Helper()
	res, err := RemoveData(c.r, cfg, mac.system(), c.view, picks, c.now, false)
	if err != nil || len(res.Outcomes) != 1 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if out := res.Outcomes[0]; res.ReclaimedBytes != out.ReclaimedBytes || out.Success != (res.CleanedCount == 1) || out.Success == (res.FailedCount == 1) {
		t.Errorf("the totals do not match: %+v", res)
	}
	return res.Outcomes[0]
}

const (
	video    = "Message/Media/a/b/v.mp4"
	photo    = "Message/Media/a/b/f.jpg"
	database = "ChatStorage.sqlite"
)

func TestParsePicks(t *testing.T) {
	got, err := ParsePicks("a@90, b")
	if want := []Pick{{"a", 90}, {"b", 0}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"", " , ", "a@", "a@0", "a@-1", "a@x", "@30"} {
		if got, err := ParsePicks(bad); err == nil {
			t.Errorf("%q: want an error, got %v", bad, got)
		}
	}
}

func TestRemovesOnlyTheChosenKind(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	out := c.remove(t, direct, mac, Pick{ID: c.id(t, RowVideo)})
	if !out.Success || out.Files != 1 || out.ReclaimedBytes != 5000 || out.Path != "" || out.Name != "Orca · Videos" || out.Action != "app_data" {
		t.Errorf("%+v", out)
	}
	if exists(c.path(video)) || !exists(c.path(photo)) || !exists(c.path(database)) {
		t.Error("only the video should be gone")
	}
}

func TestAgeLimitKeepsRecentFiles(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	recent := put(t, c.path("Message/Media/a/recent.mp4"), strings.Repeat("x", 3000))
	c.now = time.Now().AddDate(0, 0, 100)
	if err := os.Chtimes(recent, c.now, c.now); err != nil {
		t.Fatal(err)
	}
	c.look(t)
	out := c.remove(t, direct, mac, Pick{c.id(t, RowVideo), 90})
	if !out.Success || out.Files != 1 || exists(c.path(video)) || !exists(recent) {
		t.Errorf("%+v", out)
	}
}

func TestFilesNewerThanTheScreenStay(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	c.view.TakenAt = time.Now().Add(-time.Hour) // everything arrived after the user looked
	old := time.Now().AddDate(-1, 0, 0)
	if err := os.Chtimes(c.path(video), old, old); err != nil {
		t.Fatal(err)
	}
	if out := c.remove(t, direct, mac, Pick{ID: c.id(t, RowVideo)}); out.Files != 0 || !exists(c.path(video)) {
		t.Errorf("%+v", out)
	}
}

func TestDatabaseLeavesWithItsFiles(t *testing.T) {
	for _, cfg := range []model.Settings{direct, en} {
		c, mac := newChat(t), newFakeMac(t)
		out := c.remove(t, cfg, mac, Pick{ID: c.id(t, RowFile)})
		if !out.Success || out.ReclaimedBytes+out.TrashedBytes != 1600 || exists(c.path(database)) || exists(c.path(database+"-wal")) || !exists(c.path(video)) {
			t.Errorf("trash=%v: %+v", cfg.UseTrash, out)
		}
	}
}

func TestAgeOnAFolderIsRefused(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	_, err := RemoveData(c.r, direct, mac.system(), c.view, []Pick{{ID: c.id(t, RowVideo)}, {c.id(t, RowFile), 30}}, c.now, false)
	if err == nil || !exists(c.path(database)) || !exists(c.path(video)) {
		t.Fatalf("err=%v", err)
	}
}

func TestDataOfAnOpenAppStays(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	put(t, filepath.Join(c.r.Library, "LaunchAgents/com.x.orca.plist"), plist(key("Program", c.app+"/x")))
	mac.running = func() bool { return true }
	_, err := RemoveData(c.r, direct, mac.system(), c.view, []Pick{{ID: c.id(t, RowVideo)}}, c.now, false)
	if err == nil || !strings.Contains(err.Error(), "still open") || len(mac.calls) != 0 || !exists(c.path(video)) {
		t.Fatalf("err=%v calls=%v", err, mac.calls)
	}
}

func TestDataOfAnotherAppVersionIsRefused(t *testing.T) {
	for name, change := range map[string]func(c *chat, picks []Pick){
		"app removed":  func(c *chat, _ []Pick) { _ = os.RemoveAll(c.app) },
		"app replaced": func(c *chat, _ []Pick) { addBundle(t, c.app, "com.y.other") },
		"unknown row":  func(_ *chat, picks []Pick) { picks[0].ID = "app_x" },
	} {
		c, mac := newChat(t), newFakeMac(t)
		picks := []Pick{{ID: c.id(t, RowVideo)}}
		change(&c, picks)
		if _, err := RemoveData(c.r, direct, mac.system(), c.view, picks, c.now, false); !errors.Is(err, ErrStalePlan) || !exists(c.path(video)) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
}

// Whatever changed after the screen was shown keeps the row in place.
func TestDataChangedSinceTheScreen(t *testing.T) {
	for name, tc := range map[string]struct {
		kind   RowKind
		stays  string
		change func(c *chat, cfg *model.Settings)
	}{
		"path outside the app's data": {RowFile, "../com.y.other/x", func(c *chat, _ *model.Settings) {
			for i := range c.view.Rows {
				if c.view.Rows[i].Kind == RowFile {
					c.view.Rows[i].Path = put(t, c.path("../com.y.other/x"), "x")
				}
			}
		}},
		"media outside the app's data": {RowVideo, "../com.y.other/v.mp4", func(c *chat, _ *model.Settings) {
			c.view.MediaFolders = []string{filepath.Dir(put(t, c.path("../com.y.other/v.mp4"), "x"))}
		}},
		"ignored": {RowFile, database, func(c *chat, cfg *model.Settings) { cfg.ExcludePaths = []string{c.path(database)} }},
		"ignored inside": {RowVideo, video, func(c *chat, cfg *model.Settings) {
			cfg.ExcludePaths = []string{c.path("Message/Media/a")}
		}},
		"new repository": {RowVideo, video, func(c *chat, _ *model.Settings) { mkdir(t, c.path("Message/Media/.git")) }},
	} {
		t.Run(name, func(t *testing.T) {
			c, mac, cfg := newChat(t), newFakeMac(t), direct
			id := c.id(t, tc.kind)
			tc.change(&c, &cfg)
			if out := c.remove(t, cfg, mac, Pick{ID: id}); out.Success || out.Error == "" || !exists(c.path(tc.stays)) {
				t.Errorf("%+v", out)
			}
		})
	}
}

func TestFolderHoldingAnIgnoredPathStays(t *testing.T) {
	r, app := dataOf(t, map[string]int{group + "A/x": 900, group + "A/keep/y": 900})
	now := time.Now().Add(time.Second)
	view, err := InspectData(r, en, app, now)
	if err != nil || len(view.Rows) != 1 {
		t.Fatalf("err=%v view=%+v", err, view)
	}
	cfg := direct
	cfg.ExcludePaths = []string{filepath.Join(r.Library, group, "A/keep")}
	c := chat{r: r, app: app, view: view, now: now}
	if out := c.remove(t, cfg, newFakeMac(t), Pick{ID: view.Rows[0].ID}); out.Success || !exists(c.path("A/keep/y")) {
		t.Errorf("%+v", out)
	}
}

func TestMediaFolderSwappedForALink(t *testing.T) {
	for _, swapped := range []string{"Message", "Message/Media"} {
		c, mac := newChat(t), newFakeMac(t)
		outside := t.TempDir()
		for _, name := range []string{"a/b/v.mp4", "Media/a/b/v.mp4"} {
			put(t, filepath.Join(outside, name), "x")
		}
		if err := errors.Join(os.Rename(c.path(swapped), c.path("old")), os.Symlink(outside, c.path(swapped))); err != nil {
			t.Fatal(err)
		}
		c.remove(t, direct, mac, Pick{ID: c.id(t, RowVideo)})
		if !exists(filepath.Join(outside, "a/b/v.mp4")) || !exists(filepath.Join(outside, "Media/a/b/v.mp4")) {
			t.Errorf("%s: followed the link", swapped)
		}
	}
}

func TestOneFailureDoesNotStopTheRest(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes everything")
	}
	c, mac := newChat(t), newFakeMac(t)
	other := put(t, c.path("Message/Media/z/w.mp4"), strings.Repeat("x", 1000))
	c.now = time.Now().Add(time.Second)
	c.look(t)
	locked := filepath.Dir(c.path(video))
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	out := c.remove(t, direct, mac, Pick{ID: c.id(t, RowVideo)})
	if out.Success || out.RemainingCount != 1 || out.Files != 1 || out.ReclaimedBytes != 1000 || exists(other) || !exists(c.path(video)) {
		t.Errorf("%+v", out)
	}
	if !strings.HasPrefix(out.Error, "1 file(s) stayed: ") || strings.Contains(out.Error, "v.mp4") {
		t.Errorf("error: %q", out.Error)
	}
}

func TestMediaGoesToOneTrashFolder(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	t.Setenv("HOME", t.TempDir())
	out := c.remove(t, en, mac, Pick{ID: c.id(t, RowVideo)})
	if !out.Success || out.TrashedBytes != 5000 || out.ReclaimedBytes != 0 || len(mac.calls) != 0 {
		t.Errorf("%+v", out)
	}
	entries, _ := os.ReadDir(platform.TrashDir())
	if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "Orca · Videos ") {
		t.Fatalf("trash: %v", entries)
	}
	if out.TrashedTo != filepath.Join(platform.TrashDir(), entries[0].Name()) || !exists(filepath.Join(out.TrashedTo, group, video)) || exists(c.path(video)) {
		t.Errorf("the subfolders were lost: %+v", out)
	}
}

func TestDataDryRunChangesNothing(t *testing.T) {
	c, mac := newChat(t), newFakeMac(t)
	picks := []Pick{{ID: c.id(t, RowVideo)}, {ID: c.id(t, RowFile)}}
	res, err := RemoveData(c.r, direct, mac.system(), c.view, picks, c.now, true)
	if err != nil || res.ReclaimedBytes != 6600 || res.CleanedCount != 2 || !exists(c.path(video)) || !exists(c.path(database)) {
		t.Fatalf("err=%v res=%+v", err, res)
	}
}

// inspected is an app with these files, as the user sees it now.
func inspected(t *testing.T, files map[string]int) chat {
	t.Helper()
	r, app := dataOf(t, files)
	c := chat{r: r, app: app, now: time.Now().Add(time.Second)}
	c.look(t)
	return c
}

func TestPhotosOfAProgramStay(t *testing.T) {
	c := inspected(t, map[string]int{
		group + "Default/Media/v.mp4": 9000, group + "Default/Media/f.jpg": 300, group + "Default/Extensions/e/icon.png": 300,
	})
	out := c.remove(t, direct, newFakeMac(t), Pick{ID: c.id(t, RowPhoto)})
	if out.Files != 1 || exists(c.path("Default/Media/f.jpg")) || !exists(c.path("Default/Extensions/e/icon.png")) {
		t.Errorf("%+v", out)
	}
}

func TestDatabaseWithoutAKnownExtensionLeavesWhole(t *testing.T) {
	c := inspected(t, map[string]int{group + "db_sqlite": 300, group + "db_sqlite-wal": 2000, group + "db_sqlite-extra": 10})
	out := c.remove(t, direct, newFakeMac(t), Pick{ID: c.id(t, RowFile)})
	if out.ReclaimedBytes != 2300 || exists(c.path("db_sqlite")) || exists(c.path("db_sqlite-wal")) || !exists(c.path("db_sqlite-extra")) {
		t.Errorf("%+v", out)
	}
}

// The result goes into the history, which must not say which videos the user had.
func TestBigMediaFileLeavesNoNameBehind(t *testing.T) {
	c := inspected(t, map[string]int{group + "A/private name.mp4": 2000, group + "A/x.bin": 1500})
	i := slices.IndexFunc(c.view.Rows, func(r DataRow) bool { return strings.Contains(r.Name, "private") })
	out := c.remove(t, direct, newFakeMac(t), Pick{ID: c.view.Rows[i].ID})
	if !out.Success || out.Name != "Orca · Videos" || out.Path != "" || exists(c.path("A/private name.mp4")) {
		t.Errorf("%+v", out)
	}
}
