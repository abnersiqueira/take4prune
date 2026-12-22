package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

func TestParseHumanSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"0B", 0},
		{"512kB", 512000},
		{"709.2MB", 709200000},
		{"1.5GB (80%)", 1500000000},
		{"2GiB", 2 * 1024 * 1024 * 1024},
	}
	for _, tc := range cases {
		got := ParseHumanSize(tc.in)
		if got != tc.want {
			t.Errorf("ParseHumanSize(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestScanNodeModulesRespectsIdleThreshold(t *testing.T) {
	tmp := t.TempDir()

	// Create an active project (modified now)
	activeProj := filepath.Join(tmp, "active-app")
	activeNM := filepath.Join(activeProj, "node_modules")
	if err := os.MkdirAll(activeNM, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeProj, "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(activeNM, "big.bin"), make([]byte, 6*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create an idle project (modified 30 days ago)
	idleProj := filepath.Join(tmp, "idle-app")
	idleNM := filepath.Join(idleProj, "node_modules")
	if err := os.MkdirAll(idleNM, 0o755); err != nil {
		t.Fatal(err)
	}
	pkgPath := filepath.Join(idleProj, "package.json")
	if err := os.WriteFile(pkgPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(idleNM, "big.bin"), make([]byte, 6*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-30 * 24 * time.Hour)
	_ = os.Chtimes(pkgPath, oldTime, oldTime)
	_ = os.Chtimes(idleProj, oldTime, oldTime)

	cfg := model.Settings{
		ScanRoots:       []string{tmp},
		IdleProjectDays: 14,
	}
	rep := FinalizeCategory(ScanNodeModules(cfg))
	if rep.ItemCount != 1 {
		t.Fatalf("expected 1 idle node_modules item, got %d (%+v)", rep.ItemCount, rep.Items)
	}
	if rep.Items[0].Safety != model.SafetySafe {
		t.Errorf("expected idle node_modules to be Safe, got %s", rep.Items[0].Safety)
	}
	if rep.Items[0].Path != idleNM {
		t.Errorf("expected path %s, got %s", idleNM, rep.Items[0].Path)
	}
}

func TestComputeScanDiffDetectsGrowth(t *testing.T) {
	now := time.Now()
	base := model.ScanReport{
		ScannedAt:       now.Add(-2 * time.Hour),
		GrandTotalBytes: 100 * 1024 * 1024,
		Disk:            model.DiskInfo{FreeBytes: 12_000_000_000},
		Categories: []model.CategoryReport{
			{ID: model.CatAppCaches, Title: "App caches", TotalBytes: 100 * 1024 * 1024},
		},
	}
	curr := model.ScanReport{
		ScannedAt:       now,
		GrandTotalBytes: 350 * 1024 * 1024,
		Disk:            model.DiskInfo{FreeBytes: 11_750_000_000},
		Categories: []model.CategoryReport{
			{ID: model.CatAppCaches, Title: "App caches", TotalBytes: 350 * 1024 * 1024},
		},
	}
	diff := ComputeScanDiff(curr, base)
	if diff == nil {
		t.Fatal("expected non-nil ScanDiff")
	}
	if len(diff.TopGrowth) != 1 || diff.TopGrowth[0].CategoryID != model.CatAppCaches {
		t.Fatalf("unexpected TopGrowth: %+v", diff.TopGrowth)
	}
	if diff.TopGrowth[0].DeltaBytes != 250*1024*1024 {
		t.Errorf("expected 250MB delta, got %d", diff.TopGrowth[0].DeltaBytes)
	}
}


// A virtual disk declares its full capacity but only uses what was written.
func TestDirSizeCountsWhatFilesOccupy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "normal"), make([]byte, 1500), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DirSize(dir); got != 1500 {
		t.Fatalf("normal file: %d, want 1500", got)
	}
	disk, err := os.Create(filepath.Join(dir, "disk.img"))
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	if err := disk.Truncate(10 << 30); err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]int64{"DirSize": DirSize(dir), "DirSizeBounded": DirSizeBounded(dir, time.Minute)} {
		if got > 10<<20 {
			t.Errorf("%s: %d bytes for an empty virtual disk", name, got)
		}
	}
}
