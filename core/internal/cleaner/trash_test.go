package cleaner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

// tempTrash isolates HOME for one test and returns its (not yet created) Trash directory.
func tempTrash(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	trash := platform.TrashDir()
	if trash == "" {
		t.Skip("the Trash is not a directory on this OS")
	}
	if !strings.HasPrefix(trash, home) {
		t.Fatalf("Trash %q is outside the temporary home, refusing to run", trash)
	}
	return trash
}

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lockDir makes dir's contents undeletable until the test ends.
func lockDir(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func scanTrashReport() (model.ScanReport, []string) {
	cat := scanner.FinalizeCategory(scanner.ScanTrash(model.Settings{}))
	var ids []string
	for _, it := range cat.Items {
		ids = append(ids, it.ID)
	}
	return model.ScanReport{Categories: []model.CategoryReport{cat}}, ids
}

func TestEmptyTrashSuccess(t *testing.T) {
	trash := tempTrash(t)
	writeFile(t, filepath.Join(trash, "a.bin"), 1000)
	report, ids := scanTrashReport()
	// Added after the scan: what counts is what was really removed.
	writeFile(t, filepath.Join(trash, "dir", "b.bin"), 500)

	res := Execute(model.Settings{}, report, model.CleanRequest{ItemIDs: ids})

	if res.CleanedCount != 1 || res.FailedCount != 0 || res.ReclaimedBytes != 1500 {
		t.Fatalf("unexpected result: %+v", res)
	}
	entries, err := os.ReadDir(trash)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected an existing, empty Trash, got %v (err %v)", entries, err)
	}
}

func TestEmptyTrashAlreadyEmpty(t *testing.T) {
	trash := tempTrash(t)
	if left := platform.EmptyTrash(); len(left) != 0 {
		t.Fatalf("missing Trash should not fail: %+v", left)
	}
	writeFile(t, filepath.Join(trash, ".DS_Store"), 100)
	if _, ids := scanTrashReport(); len(ids) != 0 {
		t.Fatalf("a Trash with only .DS_Store should scan as empty, got %v", ids)
	}
	if err := os.Remove(filepath.Join(trash, ".DS_Store")); err != nil {
		t.Fatal(err)
	}
	if _, ids := scanTrashReport(); len(ids) != 0 {
		t.Fatalf("empty Trash should have no items, got %v", ids)
	}
	if left := platform.EmptyTrash(); len(left) != 0 {
		t.Fatalf("empty Trash should not fail: %+v", left)
	}
}

func TestEmptyTrashPartialFailure(t *testing.T) {
	trash := tempTrash(t)
	writeFile(t, filepath.Join(trash, "free.bin"), 1000)
	writeFile(t, filepath.Join(trash, "mixed", "free.bin"), 500)
	writeFile(t, filepath.Join(trash, "mixed", "locked", "kept.bin"), 300)
	writeFile(t, filepath.Join(trash, "stuck", "kept.bin"), 2000)
	lockDir(t, filepath.Join(trash, "mixed", "locked"), 0o555)
	lockDir(t, filepath.Join(trash, "stuck"), 0o555)

	report, ids := scanTrashReport()
	res := Execute(model.Settings{}, report, model.CleanRequest{ItemIDs: ids})

	if res.CleanedCount != 0 || res.FailedCount != 1 || res.ReclaimedBytes != 1500 {
		t.Fatalf("expected a failure that still freed 1500 bytes, got %+v", res)
	}
	out := res.Outcomes[0]
	if out.Success || out.Error == "" || out.RemainingCount != 2 || len(out.Remaining) != 2 {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	for i, name := range []string{"mixed", "stuck"} {
		if r := out.Remaining[i]; r.Name != name || !r.Permission || r.Reason == "" {
			t.Errorf("remaining[%d] = %+v, want %s with a permission reason", i, r, name)
		}
	}
	history := ReadHistory(1)
	if history.TotalReclaimedBytes != 1500 || len(history.RecentRuns) != 1 ||
		history.RecentRuns[0].Outcomes[0].RemainingCount != 2 {
		t.Errorf("history did not record the partial failure: %+v", history)
	}
}

func TestEmptyTrashUnreadable(t *testing.T) {
	trash := tempTrash(t)
	writeFile(t, filepath.Join(trash, "a.bin"), 1000)
	report, ids := scanTrashReport()
	lockDir(t, trash, 0o000)

	res := Execute(model.Settings{}, report, model.CleanRequest{ItemIDs: ids})

	out := res.Outcomes[0]
	if out.Success || res.ReclaimedBytes != 0 || len(out.Remaining) != 1 || !out.Remaining[0].Permission {
		t.Fatalf("unexpected outcome: %+v", out)
	}
}

// "Clean what's safe" and both daily auto-cleans run `clean --safe`, which is SafeOnly here.
func TestSafeOnlyNeverEmptiesTrash(t *testing.T) {
	trash := tempTrash(t)
	kept := filepath.Join(trash, "a.bin")
	writeFile(t, kept, 1000)
	report, ids := scanTrashReport()
	if len(ids) != 1 {
		t.Fatalf("expected the Trash to be scanned, got %v", ids)
	}

	// Even when the Trash ID is passed along, SafeOnly wins.
	res := Execute(model.Settings{}, report, model.CleanRequest{SafeOnly: true, ItemIDs: ids})

	if len(res.Outcomes) != 0 {
		t.Errorf("SafeOnly acted on the Trash: %+v", res.Outcomes)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("SafeOnly removed a file from the Trash: %v", err)
	}
}

func TestEmptyTrashNeverFollowsSymlinks(t *testing.T) {
	trash := tempTrash(t)
	outside := filepath.Join(t.TempDir(), "outside")
	kept := filepath.Join(outside, "thesis.txt")
	writeFile(t, kept, 1000)

	// Links inside the Trash: the link goes, its target stays.
	writeFile(t, filepath.Join(trash, "dir", "a.bin"), 10)
	for _, link := range []string{filepath.Join(trash, "link"), filepath.Join(trash, "dir", "nested")} {
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
	}
	if left := platform.EmptyTrash(); len(left) != 0 {
		t.Fatalf("links should be removed: %+v", left)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("a link inside the Trash deleted its target: %v", err)
	}

	// The Trash itself is a link: refuse, whatever the scan or a stale ID says.
	if err := os.Remove(trash); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, trash); err != nil {
		t.Fatal(err)
	}
	report, ids := scanTrashReport()
	if len(ids) != 0 || report.Categories[0].Note == "" {
		t.Errorf("a linked Trash should be unavailable, with a note: %+v", report.Categories[0])
	}
	stale := model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{
		{ID: "stale", Safety: model.SafetyReview, Action: model.ActionEmptyTrash},
	}}}}
	res := Execute(model.Settings{}, stale, model.CleanRequest{ItemIDs: []string{"stale"}})
	if res.CleanedCount != 0 || res.FailedCount != 1 {
		t.Errorf("a linked Trash should fail: %+v", res)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("a linked Trash deleted files elsewhere: %v", err)
	}
}

func TestEmptyTrashRefusesWithoutHome(t *testing.T) {
	tempTrash(t)
	t.Chdir(t.TempDir())
	writeFile(t, filepath.Join(".Trash", "a.bin"), 10)
	t.Setenv("HOME", "")
	if filepath.IsAbs(platform.TrashDir()) {
		t.Skip("the Trash does not depend on HOME here")
	}
	if left := platform.EmptyTrash(); len(left) != 1 {
		t.Errorf("expected a refusal, got %+v", left)
	}
	if _, err := os.Stat(filepath.Join(".Trash", "a.bin")); err != nil {
		t.Errorf("deleted a .Trash relative to the working directory: %v", err)
	}
}

// With the home folder as a scan root, a trashed project's node_modules must not become a safe item.
func TestSafeOnlyNeverReachesInsideTrash(t *testing.T) {
	trash := tempTrash(t)
	project := filepath.Join(trash, "old-app")
	modules := filepath.Join(project, "node_modules")
	writeFile(t, filepath.Join(modules, "big.bin"), 6*1024*1024)
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, p := range []string{modules, project} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	cfg := model.Settings{ScanRoots: []string{platform.HomeDir()}, IdleProjectDays: 14}
	if unfiltered := scanner.ScanNodeModules(cfg); len(unfiltered.Items) != 1 {
		t.Fatalf("the fixture should look like an idle project: %+v", unfiltered.Items)
	}
	if rep := scanner.RunFullScan(cfg, string(model.CatNodeModules)); rep.SafeTotalBytes != 0 {
		t.Errorf("the scan offers Trash contents as safe: %+v", rep.Categories)
	}

	// Cached scans may still carry such items, or a Trash item marked safe.
	stale := model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{
		{ID: "a", Path: modules, Safety: model.SafetySafe, Action: model.ActionDeletePath},
		{ID: "b", Path: trash, Safety: model.SafetySafe, Action: model.ActionEmptyTrash},
	}}}}
	res := Execute(cfg, stale, model.CleanRequest{SafeOnly: true})
	if len(res.Outcomes) != 0 {
		t.Errorf("SafeOnly acted on the Trash: %+v", res.Outcomes)
	}
	if _, err := os.Stat(filepath.Join(modules, "big.bin")); err != nil {
		t.Errorf("SafeOnly deleted Trash contents: %v", err)
	}
}
