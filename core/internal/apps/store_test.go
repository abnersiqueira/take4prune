package apps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abnersiqueira/take4prune/core/internal/cleaner"
	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
)

func TestPlanRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	want := Plan{App: &App{Name: "Orca", Path: "/Applications/Orca.app", BundleID: "com.x.orca"}, Items: []Item{{ID: "a", Path: "/p", Match: MatchExact, Selected: true}}}
	if err := SavePlan(want); err != nil {
		t.Fatal(err)
	}

	got := LoadPlan()

	if got.App == nil || got.App.BundleID != "com.x.orca" || len(got.Items) != 1 || got.Items[0] != want.Items[0] {
		t.Fatalf("got %+v", got)
	}
}

func TestPendingDropsWhatNoLongerApplies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	keep := put(t, filepath.Join(home, "fica"), "x")
	ignored := put(t, filepath.Join(home, "ignorado"), "x")
	inUse := put(t, filepath.Join(home, "em-uso"), "x")
	reinstalled := put(t, filepath.Join(home, "Voltou.app"), "x")
	gone := filepath.Join(home, "Saiu.app")
	if err := SavePending([]Item{
		{ID: "1", Path: keep, AppPath: gone},
		{ID: "2", Path: filepath.Join(home, "sumiu"), AppPath: gone},
		{ID: "3", Path: ignored, AppPath: gone},
		{ID: "4", Path: inUse, AppPath: reinstalled},
	}); err != nil {
		t.Fatal(err)
	}

	got := LoadPending(model.Settings{ExcludePaths: []string{ignored}})

	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("want only the item that still needs attention, got %+v", got)
	}
}

func TestSafeCleanNeverSeesAppItems(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	data := put(t, filepath.Join(home, "Library", "Caches", "com.x.orca"), "x")
	item := Item{ID: "app_1", Path: data, Match: MatchExact, Selected: true}
	if err := SavePlan(Plan{Items: []Item{item}}); err != nil {
		t.Fatal(err)
	}
	if err := SavePending([]Item{item}); err != nil {
		t.Fatal(err)
	}
	if err := SaveData(DataView{Rows: []DataRow{{ID: "app_2", Kind: RowFolder, Path: data}}}); err != nil {
		t.Fatal(err)
	}

	res := cleaner.Execute(model.Settings{}, model.ScanReport{}, model.CleanRequest{SafeOnly: true})

	if len(res.Outcomes) != 0 || !exists(data) {
		t.Fatalf("the safe clean touched an app item: %+v", res)
	}
	files, err := os.ReadDir(config.ConfigDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), "uninstall_") && f.Name() != "app_data.json" {
			t.Errorf("unexpected file %s: app data must stay out of the scan files", f.Name())
		}
	}
}
