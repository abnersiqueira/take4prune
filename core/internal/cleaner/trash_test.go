package cleaner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
	"github.com/take4/take4prune/internal/scanner"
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
