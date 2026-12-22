package cleaner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// TestMain points HOME at a temp dir so no test can write to the real ~/.take4prune or Trash.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "take4prune-test-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	os.Unsetenv("XDG_DATA_HOME")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func TestValidateTargetPathRejectsProtected(t *testing.T) {
	home := platform.HomeDir()
	bad := []string{
		"",
		"relative/path",
		"/",
		"/System",
		"/Applications",
		"/Users",
		home,
		filepath.Join(home, "Library"),
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Downloads"),
	}
	for _, p := range bad {
		if err := ValidateTargetPath(p); err == nil {
			t.Errorf("expected ValidateTargetPath(%q) to fail, got nil", p)
		}
	}
}

func TestValidateTargetPathAllowsSafeSubpaths(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "project", "node_modules")
	if err := ValidateTargetPath(target); err != nil {
		t.Fatalf("expected safe subpath %q to be valid, got: %v", target, err)
	}
}

func TestSafeOnlyNeverTouchesReviewItems(t *testing.T) {
	tmp := t.TempDir()
	safeFile := filepath.Join(tmp, "sub", "cache_dir")
	reviewFile := filepath.Join(tmp, "sub", "important_movie.mov")
	if err := os.MkdirAll(safeFile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(safeFile, "a.tmp"), make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reviewFile, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	report := model.ScanReport{
		Categories: []model.CategoryReport{
			{
				ID: model.CatAppCaches,
				Items: []model.CleanupItem{
					{
						ID:        "safe_1",
						Name:      "cache_dir",
						Path:      safeFile,
						SizeBytes: 1024,
						Safety:    model.SafetySafe,
						Action:    model.ActionDeletePath,
					},
					{
						ID:        "review_1",
						Name:      "important_movie.mov",
						Path:      reviewFile,
						SizeBytes: 2048,
						Safety:    model.SafetyReview,
						Action:    model.ActionTrashPath,
					},
				},
			},
		},
	}

	cfg := model.Settings{PatchBackupDir: filepath.Join(tmp, "patches")}
	res := Execute(cfg, report, model.CleanRequest{SafeOnly: true, DryRun: false})

	if res.CleanedCount != 1 {
		t.Fatalf("expected 1 cleaned item, got %d", res.CleanedCount)
	}
	if _, err := os.Stat(safeFile); !os.IsNotExist(err) {
		t.Errorf("expected safe cache dir to be deleted")
	}
	if _, err := os.Stat(reviewFile); err != nil {
		t.Errorf("expected review file to remain untouched, got err: %v", err)
	}
}

func TestDryRunDoesNotDeleteAnything(t *testing.T) {
	tmp := t.TempDir()
	safeFile := filepath.Join(tmp, "sub", "cache_dir")
	if err := os.MkdirAll(safeFile, 0o755); err != nil {
		t.Fatal(err)
	}

	report := model.ScanReport{
		Categories: []model.CategoryReport{
			{
				ID: model.CatAppCaches,
				Items: []model.CleanupItem{
					{
						ID:        "safe_1",
						Name:      "cache_dir",
						Path:      safeFile,
						SizeBytes: 4096,
						Safety:    model.SafetySafe,
						Action:    model.ActionDeletePath,
					},
				},
			},
		},
	}

	res := Execute(model.Settings{}, report, model.CleanRequest{SafeOnly: true, DryRun: true})
	if res.CleanedCount != 1 || res.ReclaimedBytes != 4096 {
		t.Fatalf("unexpected dry run result: %+v", res)
	}
	if _, err := os.Stat(safeFile); err != nil {
		t.Fatalf("dry run should not delete file, got err: %v", err)
	}
}
