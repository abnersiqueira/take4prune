package cleaner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

const mb = 1 << 20

// colimaSandbox is a HOME whose Docker daemon runs in Colima's "work" profile, with a 20 MB disk.
// trim is what the fake `colima ssh` runs.
func colimaSandbox(t *testing.T, trim string) (home, disk string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("COLIMA_HOME", "")
	s := sandbox{t: t}
	s.write(filepath.Join(home, ".colima", "work", "docker.sock"), "")
	s.write(filepath.Join(home, ".colima", "_lima", "colima-work", "lima.yaml"), "")
	disk = filepath.Join(home, ".colima", "_lima", "_disks", "colima-work", "datadisk")
	s.write(disk, string(make([]byte, 20*mb)))

	bin := t.TempDir()
	s.write(filepath.Join(bin, "docker"), "#!/bin/sh\necho \"docker $*\" >> \"$HOME/log\"\n[ \"$1\" = context ] && echo \"unix://$HOME/.colima/work/docker.sock\"\nexit 0\n")
	s.write(filepath.Join(bin, "colima"), "#!/bin/sh\necho \"colima $*\" >> \"$HOME/log\"\nDISK=\"$HOME/.colima/_lima/_disks/colima-work/datadisk\"\n"+trim+"\n")
	for _, name := range []string{"docker", "colima"} {
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	pause := scanner.TrimPause
	scanner.TrimPause = 0
	t.Cleanup(func() { scanner.TrimPause = pause })
	return home, disk
}

func reportOf(items ...model.CleanupItem) (model.ScanReport, model.CleanRequest) {
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return model.ScanReport{Categories: []model.CategoryReport{{Items: items}}}, model.CleanRequest{ItemIDs: ids}
}

func dockerItem(id string, size int64) model.CleanupItem {
	return model.CleanupItem{ID: id, CategoryID: model.CatDocker, Name: id, SizeBytes: size, Safety: model.SafetyReview,
		Action: model.ActionCommand, Command: []string{"docker", "image", "prune", "-af"}}
}

func TestDockerCleanGivesSpaceBackThroughColima(t *testing.T) {
	// Like the real one, the first trim returns only part of the space.
	home, _ := colimaSandbox(t, `if [ -f "$HOME/once" ]; then head -c 4194304 /dev/zero > "$DISK"; else touch "$HOME/once"; head -c 15728640 /dev/zero > "$DISK"; fi`)
	report, req := reportOf(dockerItem("images", 12*mb), dockerItem("volumes", 4*mb))
	res := Execute(model.Settings{}, report, req)
	if res.ReclaimedBytes != 16*mb || res.Outcomes[0].ReclaimedBytes != 12*mb || res.CleanedCount != 2 {
		t.Errorf("unexpected result: %+v", res)
	}
	log, _ := os.ReadFile(filepath.Join(home, "log"))
	if n := strings.Count(string(log), "colima ssh --profile work -- sudo fstrim -a\n"); n != 2 {
		t.Errorf("%d trims, want 2:\n%s", n, log)
	}
}

func TestFailedTrimIsNotAFailedClean(t *testing.T) {
	colimaSandbox(t, "echo no sudo >&2; exit 1")
	report, req := reportOf(dockerItem("images", 12*mb))
	res := Execute(model.Settings{}, report, req)
	if out := res.Outcomes[0]; !out.Success || out.Error != "" || out.ReclaimedBytes != 0 || !strings.Contains(out.Note, "no sudo") {
		t.Errorf("unexpected outcome: %+v", out)
	}
}

func TestDockerOutsideColimaIsNotTrimmed(t *testing.T) {
	home, _ := colimaSandbox(t, "exit 0")
	if err := os.RemoveAll(filepath.Join(home, ".colima", "_lima", "colima-work")); err != nil {
		t.Fatal(err)
	}
	report, req := reportOf(dockerItem("images", 12*mb))
	res := Execute(model.Settings{}, report, req)
	if res.ReclaimedBytes != 12*mb {
		t.Errorf("unexpected result: %+v", res)
	}
	log, _ := os.ReadFile(filepath.Join(home, "log"))
	if strings.Contains(string(log), "fstrim") {
		t.Errorf("trimmed:\n%s", log)
	}
}

func TestDryRunNeverTrims(t *testing.T) {
	home, _ := colimaSandbox(t, "exit 0")
	report, req := reportOf(dockerItem("images", 12*mb))
	req.DryRun = true
	Execute(model.Settings{}, report, req)
	if log, err := os.ReadFile(filepath.Join(home, "log")); err == nil {
		t.Errorf("dry run called:\n%s", log)
	}
}

func TestColimaProfileIsDeletedOnlyWhileStopped(t *testing.T) {
	home, _ := colimaSandbox(t, `[ "$1" = list ] && cat "$HOME/list.json"; exit 0`)
	list := filepath.Join(home, "list.json")
	write := sandbox{t: t}.write
	write(list, `{"name":"work","status":"Stopped"}`)
	var item model.CleanupItem
	for _, it := range scanner.ScanDocker(model.Settings{}).Items {
		if it.Kind != "" {
			item = it
		}
	}
	deleted := func() bool {
		log, _ := os.ReadFile(filepath.Join(home, "log"))
		return strings.Contains(string(log), "colima delete --force --data --profile work\n")
	}

	report, req := reportOf(item)
	write(list, `{"name":"work","status":"Running"}`)
	if res := Execute(model.Settings{}, report, req); res.FailedCount != 1 || deleted() {
		t.Fatalf("running profile: %+v", res)
	}
	write(list, `{"name":"work","status":"Stopped"}`)
	forged := item
	forged.Kind, forged.Command = "", []string{"colima", "delete", "--force", "--data"}
	bad, badReq := reportOf(forged)
	if res := Execute(model.Settings{}, bad, badReq); res.FailedCount != 1 || deleted() {
		t.Fatalf("command that did not come from the scan: %+v", res)
	}
	if res := Execute(model.Settings{}, report, req); res.CleanedCount != 1 || !deleted() {
		t.Fatalf("stopped profile: %+v", res)
	}
}

func TestTrashPathsRemovesOnlyTheListedFiles(t *testing.T) {
	for _, useTrash := range []bool{false, true} {
		s := newSandbox(t)
		out := filepath.Join(s.repo, "release")
		s.write(filepath.Join(s.repo, ".gitignore"), "release/\n")
		s.write(filepath.Join(out, "builder-debug.yml"), "")
		big := string(make([]byte, 6*mb))
		for _, name := range []string{"app-1.0.0.dmg", "app-1.0.0.exe", "app-1.1.0.dmg"} {
			s.write(filepath.Join(out, name), big)
		}
		s.cfg.ScanRoots = []string{filepath.Dir(s.repo)}
		s.cfg.UseTrash = useTrash

		report, req := reportOf(scanner.ScanInstallers(s.cfg).Items...)
		res := Execute(s.cfg, report, req)
		if res.CleanedCount != 1 || res.ReclaimedBytes != 12*mb {
			t.Fatalf("trash %v: %+v", useTrash, res)
		}
		if exists(filepath.Join(out, "app-1.0.0.dmg")) || exists(filepath.Join(out, "app-1.0.0.exe")) || !exists(filepath.Join(out, "app-1.1.0.dmg")) {
			t.Errorf("trash %v: wrong files removed", useTrash)
		}
		if (res.Outcomes[0].TrashedTo != "") != useTrash {
			t.Errorf("trash %v: %+v", useTrash, res.Outcomes[0])
		}
	}
}

func TestNestedItemsAreReclaimedOnce(t *testing.T) {
	s := newSandbox(t)
	outer := filepath.Join(s.repo, "old")
	inner := filepath.Join(outer, "node_modules")
	s.write(filepath.Join(inner, "x"), "x")
	report, req := reportOf(
		model.CleanupItem{ID: "outer", Path: outer, SizeBytes: 100, Safety: model.SafetyReview, Action: model.ActionTrashPath},
		model.CleanupItem{ID: "inner", Path: inner, SizeBytes: 70, Safety: model.SafetyReview, Action: model.ActionTrashPath},
	)
	for _, dry := range []bool{true, false} {
		req.DryRun = dry
		if res := Execute(s.cfg, report, req); res.ReclaimedBytes != 100 || res.CleanedCount != 2 {
			t.Errorf("dry run %v: %+v", dry, res)
		}
	}
}
