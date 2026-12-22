package cleaner

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

// sandbox is a temporary HOME with a repository already pushed to a local bare remote.
type sandbox struct {
	t    *testing.T
	repo string
	cfg  model.Settings
}

func newSandbox(t *testing.T) sandbox {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "Test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}
	s := sandbox{t: t, repo: filepath.Join(home, "src", "proj"), cfg: model.Settings{
		WorktreeRecentHours: 4,
		WorktreeAutoDays:    7,
		IdleProjectDays:     14,
		PatchBackupDir:      filepath.Join(home, "patches"),
		UseTrash:            true,
	}}
	remote := filepath.Join(home, "remote.git")
	s.git(home, "init", "-q", "--bare", "-b", "main", remote)
	s.git(home, "init", "-q", "-b", "main", s.repo)
	s.write(filepath.Join(s.repo, ".gitignore"), "node_modules/\n.env\n/dist/\n")
	s.write(filepath.Join(s.repo, "src", "app.txt"), "v1\n")
	s.write(filepath.Join(s.repo, "big.bin"), strings.Repeat("x", 600*1024)) // above the scan's minimum size
	s.git(s.repo, "add", "-A")
	s.git(s.repo, "commit", "-qm", "init")
	s.git(s.repo, "remote", "add", "origin", remote)
	s.git(s.repo, "push", "-q", "origin", "main")
	return s
}

func (s sandbox) git(dir string, args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (s sandbox) write(path, content string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s sandbox) workspace(name string) string {
	return filepath.Join(platform.HomeDir(), "conductor", "workspaces", "proj", name)
}

// worktree adds a clean worktree whose only commit is already pushed.
func (s sandbox) worktree(name string) string {
	s.t.Helper()
	path := s.workspace(name)
	s.git(s.repo, "worktree", "add", "-q", "-b", name, path)
	return path
}

func (s sandbox) commit(dir, msg string) {
	s.t.Helper()
	s.write(filepath.Join(dir, "src", "app.txt"), msg+"\n")
	s.git(dir, "commit", "-qam", msg)
}

// age makes a worktree and its git metadata look untouched for d.
func (s sandbox) age(path string, d time.Duration) {
	s.t.Helper()
	when := time.Now().Add(-d)
	roots := []string{path}
	if out, err := exec.Command("git", "-C", path, "rev-parse", "--absolute-git-dir").Output(); err == nil {
		roots = append(roots, strings.TrimSpace(string(out)))
	}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.Type()&os.ModeSymlink != 0 {
				return err
			}
			return os.Chtimes(p, when, when)
		})
		if err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s sandbox) scan(path string) (model.ScanReport, model.CleanupItem) {
	s.t.Helper()
	cat := scanner.ScanWorktrees(s.cfg)
	for _, it := range cat.Items {
		if it.Path == path {
			cat.Items = []model.CleanupItem{it}
			return model.ScanReport{Categories: []model.CategoryReport{cat}}, it
		}
	}
	s.t.Fatalf("%s was not scanned: %+v", path, cat.Items)
	return model.ScanReport{}, model.CleanupItem{}
}

func (s sandbox) clean(report model.ScanReport, safeOnly bool) model.CleanItemOutcome {
	s.t.Helper()
	req := model.CleanRequest{SafeOnly: safeOnly}
	if !safeOnly {
		req.ItemIDs = []string{report.Categories[0].Items[0].ID}
	}
	res := Execute(s.cfg, report, req)
	if len(res.Outcomes) != 1 {
		s.t.Fatalf("expected one outcome, got %+v", res)
	}
	return res.Outcomes[0]
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

const week = 8 * 24 * time.Hour

// riskyChanges turn a clean, pushed, idle worktree into one that must never be removed as safe.
var riskyChanges = map[string]func(s sandbox, wt string){
	"uncommitted change": func(s sandbox, wt string) {
		s.write(filepath.Join(wt, "src", "app.txt"), "edited\n")
	},
	"untracked file": func(s sandbox, wt string) {
		s.write(filepath.Join(wt, "src", "new.txt"), "new\n")
	},
	"untracked file hidden by config": func(s sandbox, wt string) {
		s.git(wt, "config", "status.showUntrackedFiles", "no")
		s.write(filepath.Join(wt, "src", "new.txt"), "new\n")
	},
	"ignored file that no tool recreates": func(s sandbox, wt string) {
		s.write(filepath.Join(wt, ".env"), "SECRET=1\n")
	},
	"change hidden by assume-unchanged": func(s sandbox, wt string) {
		s.git(wt, "update-index", "--assume-unchanged", "src/app.txt")
		s.write(filepath.Join(wt, "src", "app.txt"), "edited\n")
	},
	"commit on a branch without upstream": func(s sandbox, wt string) {
		s.commit(wt, "local")
	},
	"commit on a detached HEAD": func(s sandbox, wt string) {
		s.git(wt, "checkout", "-q", "--detach")
		s.commit(wt, "detached")
	},
	"commit left behind on a detached HEAD": func(s sandbox, wt string) {
		branch := s.git(wt, "branch", "--show-current")
		s.git(wt, "checkout", "-q", "--detach")
		s.commit(wt, "left behind")
		s.git(wt, "checkout", "-q", branch)
	},
	"unfinished merge": func(s sandbox, wt string) {
		s.write(filepath.Join(s.git(wt, "rev-parse", "--absolute-git-dir"), "MERGE_HEAD"), s.git(wt, "rev-parse", "HEAD")+"\n")
	},
	"locked": func(s sandbox, wt string) {
		s.git(s.repo, "worktree", "lock", wt)
	},
	"initialised submodule": func(s sandbox, wt string) {
		s.git(wt, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", filepath.Join(platform.HomeDir(), "remote.git"), "sub")
		s.git(wt, "commit", "-qm", "submodule")
		s.git(wt, "push", "-q", "origin", "HEAD")
	},
	"git data missing": func(s sandbox, wt string) {
		s.write(filepath.Join(wt, ".git"), "gitdir: /nonexistent/worktrees/x\n")
	},
	"broken .git inside another repository": func(s sandbox, wt string) {
		s.git(platform.HomeDir(), "init", "-q")
		s.write(filepath.Join(platform.HomeDir(), ".gitignore"), "*\n")
		if err := os.Remove(filepath.Join(wt, ".git")); err != nil {
			s.t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(wt, ".git"), 0o755); err != nil {
			s.t.Fatal(err)
		}
	},
}

func TestCleanPushedIdleWorktreeIsSafeAndRemoved(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("done")
	s.write(filepath.Join(wt, "node_modules", "dep", "index.js"), "x")
	s.commit(wt, "pushed")
	s.git(wt, "commit", "-q", "--amend", "-m", "amended")
	s.git(wt, "push", "-q", "origin", "done")
	s.age(wt, week)

	report, item := s.scan(wt)
	if item.Safety != model.SafetySafe {
		t.Fatalf("expected safe, got %+v", item)
	}
	out := s.clean(report, true)
	if !out.Success || exists(wt) {
		t.Fatalf("expected the worktree to be removed: %+v", out)
	}
	if list := s.git(s.repo, "worktree", "list"); strings.Contains(list, "done") {
		t.Errorf("git still lists the worktree:\n%s", list)
	}
	s.git(s.repo, "rev-parse", "--verify", "refs/heads/done")
}

func TestRiskyWorktreeIsNeverSafe(t *testing.T) {
	for name, change := range riskyChanges {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			wt := s.worktree("wt")
			change(s, wt)
			s.age(wt, week)
			if _, item := s.scan(wt); item.Safety != model.SafetyReview {
				t.Errorf("expected review, got %s (%s)", item.Safety, item.Reason)
			}
		})
	}
}

func TestStaleScanNeverRemovesRiskyWorktree(t *testing.T) {
	for name, change := range riskyChanges {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			wt := s.worktree("wt")
			s.age(wt, week)
			report, item := s.scan(wt)
			if item.Safety != model.SafetySafe {
				t.Fatalf("fixture should start safe: %+v", item)
			}
			change(s, wt)
			s.age(wt, week)
			for _, safeOnly := range []bool{true, false} {
				if out := s.clean(report, safeOnly); out.Success || out.Error == "" || !exists(wt) {
					t.Fatalf("safeOnly=%v: expected a refusal with a reason, got %+v", safeOnly, out)
				}
			}
		})
	}
}

func TestStaleScanNeverRemovesWorktreeInUseAgain(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.age(wt, week)
	report, _ := s.scan(wt)
	s.git(wt, "commit", "-q", "--allow-empty", "-m", "back to work")
	s.git(wt, "push", "-q", "origin", "wt")
	if out := s.clean(report, true); out.Success || !exists(wt) {
		t.Fatalf("removed a worktree used after the scan: %+v", out)
	}
}

func TestStandaloneRepositoryIsNeverSafe(t *testing.T) {
	for _, pushed := range []bool{false, true} {
		s := newSandbox(t)
		path := s.workspace("solo")
		if pushed {
			s.git(s.repo, "clone", "-q", filepath.Join(platform.HomeDir(), "remote.git"), "-b", "main", path)
		} else {
			s.git(s.repo, "init", "-q", path)
			s.write(filepath.Join(path, "big.bin"), strings.Repeat("y", 600*1024))
			s.git(path, "add", "-A")
			s.git(path, "commit", "-qm", "only here")
		}
		s.age(path, week)
		report, item := s.scan(path)
		if item.Safety != model.SafetyReview {
			t.Errorf("pushed=%v: expected review, got %s", pushed, item.Safety)
		}
		// A scan saved by an older version may still call it safe.
		report.Categories[0].Items[0].Safety = model.SafetySafe
		if out := s.clean(report, true); out.Success || !exists(path) {
			t.Fatalf("pushed=%v: removed a standalone repository as safe: %+v", pushed, out)
		}
		// Chosen by hand it goes to the Trash, history included.
		report.Categories[0].Items[0].Safety = model.SafetyReview
		if out := s.clean(report, false); !out.Success || !exists(filepath.Join(out.TrashedTo, ".git", "HEAD")) {
			t.Fatalf("pushed=%v: expected the repository in the Trash: %+v", pushed, out)
		}
	}
}

func TestWorktreeIdleThreshold(t *testing.T) {
	cases := []struct {
		idle time.Duration
		days int
		want model.SafetyLevel
	}{
		{5 * time.Hour, 7, model.SafetyReview},
		{6 * 24 * time.Hour, 7, model.SafetyReview},
		{week, 7, model.SafetySafe},
		{week, 30, model.SafetyReview},
		{week, 0, model.SafetySafe}, // unset falls back to 7 days
		{6 * 24 * time.Hour, 0, model.SafetyReview},
	}
	for _, tc := range cases {
		s := newSandbox(t)
		s.cfg.WorktreeAutoDays = tc.days
		wt := s.worktree("wt")
		s.age(wt, tc.idle)
		if _, item := s.scan(wt); item.Safety != tc.want {
			t.Errorf("idle %v with a %d-day limit: got %s, want %s", tc.idle, tc.days, item.Safety, tc.want)
		}
	}
}

func TestManualRemovalKeepsUntrackedFiles(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	binary := "\x00\x01\xff binary"
	s.write(filepath.Join(wt, "src", "app.txt"), "edited\n")
	s.write(filepath.Join(wt, "notes", "idéia nova.md"), "only copy\n")
	s.write(filepath.Join(wt, "logo.bin"), binary)
	s.write(filepath.Join(wt, ".env"), "SECRET=1\n")
	index := s.git(wt, "ls-files", "-s")

	report, item := s.scan(wt)
	if !item.HasChanges {
		t.Errorf("the app needs has_changes to announce the backup: %+v", item)
	}
	out := s.clean(report, false)
	if !out.Success || exists(wt) {
		t.Fatalf("expected the worktree to be removed: %+v", out)
	}

	for name, want := range map[string]string{"notes/idéia nova.md": "only copy\n", "logo.bin": binary, ".env": "SECRET=1\n"} {
		if got, err := os.ReadFile(filepath.Join(out.TrashedTo, name)); err != nil || string(got) != want {
			t.Errorf("%s is not intact in the Trash: %q, %v", name, got, err)
		}
	}

	// The patch must stand on its own, since the Trash can be emptied.
	s.git(s.repo, "apply", out.PatchPath)
	for name, want := range map[string]string{"src/app.txt": "edited\n", "notes/idéia nova.md": "only copy\n", "logo.bin": binary} {
		if got, err := os.ReadFile(filepath.Join(s.repo, name)); err != nil || string(got) != want {
			t.Errorf("%s was not restored by the patch: %q, %v", name, got, err)
		}
	}

	// Putting the folder back restores a working worktree, with the same index.
	if err := os.Rename(out.TrashedTo, wt); err != nil {
		t.Fatal(err)
	}
	if got := s.git(wt, "ls-files", "-s"); got != index {
		t.Errorf("the backup changed the worktree's index:\n%s\nwant\n%s", got, index)
	}
}

func TestManualRemovalKeepsDetachedCommits(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.git(wt, "checkout", "-q", "--detach")
	s.commit(wt, "detached")
	sha := s.git(wt, "rev-parse", "HEAD")
	report, _ := s.scan(wt)
	if out := s.clean(report, false); !out.Success || out.TrashedTo == "" {
		t.Fatalf("expected the worktree in the Trash: %+v", out)
	}
	s.git(s.repo, "gc", "-q", "--prune=now")
	s.git(s.repo, "cat-file", "-e", sha)
}

func TestManualRemovalStopsWithoutCompleteBackup(t *testing.T) {
	cases := map[string]func(s *sandbox, wt string){
		"patch folder not writable": func(s *sandbox, wt string) {
			s.write(s.cfg.PatchBackupDir, "a file, not a folder")
		},
		"nested repository": func(s *sandbox, wt string) {
			nested := filepath.Join(wt, "nested")
			s.git(wt, "init", "-q", nested)
			s.write(filepath.Join(nested, "a.txt"), "a\n")
			s.git(nested, "add", "-A")
			s.git(nested, "commit", "-qm", "nested")
		},
		"unreadable file": func(s *sandbox, wt string) {
			if os.Geteuid() == 0 {
				s.t.Skip("root reads everything")
			}
			s.write(filepath.Join(wt, "secret.txt"), "x")
			if err := os.Chmod(filepath.Join(wt, "secret.txt"), 0); err != nil {
				s.t.Fatal(err)
			}
		},
		"git stopped answering after the scan": func(s *sandbox, wt string) {
			s.write(filepath.Join(wt, ".git"), "gitdir: /nonexistent/worktrees/x\n")
		},
	}
	for name, breakBackup := range cases {
		t.Run(name, func(t *testing.T) {
			s := newSandbox(t)
			wt := s.worktree("wt")
			s.write(filepath.Join(wt, "new.txt"), "only copy\n")
			report, _ := s.scan(wt)
			breakBackup(&s, wt)
			out := s.clean(report, false)
			if out.Success || out.Error == "" || !exists(filepath.Join(wt, "new.txt")) {
				t.Fatalf("expected a refusal with a reason, got %+v", out)
			}
			if left, _ := filepath.Glob(filepath.Join(s.cfg.PatchBackupDir, "*")); len(left) != 0 {
				t.Errorf("left an incomplete backup behind: %v", left)
			}
		})
	}
}

func TestGitGCKeepsRecentUnreachableObjects(t *testing.T) {
	s := newSandbox(t)
	for i := range 2 {
		name := filepath.Join(s.repo, "random.bin")
		data := make([]byte, 16*1024*1024)
		state := uint32(i + 1)
		for j := range data { // incompressible, so the loose objects pass the scan's minimum
			state ^= state << 13
			state ^= state >> 17
			state ^= state << 5
			data[j] = byte(state)
		}
		s.write(name, string(data))
		s.git(s.repo, "hash-object", "-w", name)
	}
	// What another git process has written but not referenced yet.
	s.write(filepath.Join(s.repo, "pending.txt"), "pending\n")
	pending := s.git(s.repo, "hash-object", "-w", "pending.txt")

	s.cfg.ScanRoots = []string{filepath.Dir(s.repo)}
	cat := scanner.ScanGitDebris(s.cfg)
	if len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetySafe {
		t.Fatalf("expected one safe item, got %+v", cat.Items)
	}
	// A scan saved by an older version carries its own command.
	old := cat.Items[0]
	old.Command = []string{"git", "gc", "--prune=now"}
	for _, item := range []model.CleanupItem{cat.Items[0], old} {
		out := s.clean(model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{item}}}}, true)
		if !out.Success {
			t.Fatalf("gc failed: %+v", out)
		}
		s.git(s.repo, "cat-file", "-e", pending)
	}
}

func TestBuildFolderWithUserFilesIsNeverSafe(t *testing.T) {
	const size = 6 * 1024 * 1024
	cases := []struct {
		name  string
		dir   string // .gitignore has /dist/ only
		inGit bool
		want  model.SafetyLevel
	}{
		{"ignored by git", "dist", true, model.SafetySafe},
		{"not ignored", "build", true, model.SafetyReview},
		{"outside git", "dist", false, model.SafetyReview},
		{"named by its tool", ".next", false, model.SafetySafe},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSandbox(t)
			project := s.repo
			if !tc.inGit {
				project = filepath.Join(platform.HomeDir(), "src", "plain")
			}
			s.write(filepath.Join(project, "package.json"), "{}")
			s.write(filepath.Join(project, tc.dir, "icon.psd"), strings.Repeat("i", size))
			s.age(project, 30*24*time.Hour)
			s.cfg.ScanRoots = []string{filepath.Dir(project)}
			cat := scanner.ScanBuildOutput(s.cfg)
			if len(cat.Items) != 1 || cat.Items[0].Safety != tc.want {
				t.Fatalf("expected one %s item, got %+v", tc.want, cat.Items)
			}
			if tc.want == model.SafetySafe {
				return
			}
			if cat.Items[0].Action != model.ActionTrashPath {
				t.Errorf("a folder under review must go to the Trash, got %s", cat.Items[0].Action)
			}
			cat.Items[0].Safety = model.SafetySafe
			cat.Items[0].Action = model.ActionDeletePath
			out := s.clean(model.ScanReport{Categories: []model.CategoryReport{cat}}, true)
			if out.Success || !exists(filepath.Join(project, tc.dir, "icon.psd")) {
				t.Errorf("an old scan deleted user files: %+v", out)
			}
		})
	}
}

// JetBrains IDEs keep Local History, often the only copy of unsaved work, inside the cache folder.
func TestCacheWithLocalHistoryIsNeverSafe(t *testing.T) {
	s := newSandbox(t)
	cache := filepath.Join(platform.AppCacheDir(), "JetBrains")
	s.write(filepath.Join(cache, "IntelliJIdea2026.2", "LocalHistory", "changes.storageData"), strings.Repeat("h", 6*1024*1024))
	cat := scanner.ScanAppCaches(s.cfg)
	if len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetyReview || cat.Items[0].Action != model.ActionTrashPath {
		t.Fatalf("expected one review item that goes to the Trash, got %+v", cat.Items)
	}
	cat.Items[0].Safety = model.SafetySafe
	cat.Items[0].Action = model.ActionDeletePath
	if out := s.clean(model.ScanReport{Categories: []model.CategoryReport{cat}}, true); out.Success || !exists(cache) {
		t.Errorf("an old scan deleted the Local History: %+v", out)
	}
}

func TestCacheThatMayHoldUserDataIsNeverSafe(t *testing.T) {
	s := newSandbox(t)
	if len(platform.ReviewCacheDirs()) == 0 {
		t.Skip("no such folder on this system")
	}
	dir := filepath.Join(platform.ReviewCacheDirs()[0], "bundle")
	s.write(filepath.Join(dir, "sessions.img"), strings.Repeat("s", 6*1024*1024))
	cat := scanner.ScanAppCaches(s.cfg)
	if len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetyReview || cat.Items[0].Action != model.ActionTrashPath {
		t.Fatalf("expected one review item that can go to the Trash, got %+v", cat.Items)
	}
	cat.Items[0].Safety = model.SafetySafe
	cat.Items[0].Action = model.ActionDeletePath
	if out := s.clean(model.ScanReport{Categories: []model.CategoryReport{cat}}, true); out.Success || !exists(dir) {
		t.Errorf("an old scan deleted user data: %+v", out)
	}
}

func TestOldScanNeverPrunesContainersOrExcludedPathsAsSafe(t *testing.T) {
	s := newSandbox(t)
	excluded := filepath.Join(platform.HomeDir(), "src", "app", "node_modules")
	s.write(filepath.Join(excluded, "a.js"), "a")
	s.cfg.ExcludePaths = []string{filepath.Dir(excluded)}
	for _, item := range []model.CleanupItem{
		// The command is harmless on purpose: this test must never reach a real Docker.
		{ID: scanner.MakeItemID(model.CatDocker, "docker:containers"), CategoryID: model.CatDocker, Action: model.ActionCommand, Command: []string{"git", "--version"}},
		{ID: "excluded", CategoryID: model.CatNodeModules, Path: excluded, Action: model.ActionDeletePath},
	} {
		item.Safety = model.SafetySafe
		out := s.clean(model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{item}}}}, true)
		if out.Success || out.Error == "" {
			t.Errorf("expected a refusal with a reason, got %+v", out)
		}
	}
	if !exists(excluded) {
		t.Error("deleted a path the user excluded after the scan")
	}
}

func TestReviewReasonFollowsTheAppLanguage(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.write(filepath.Join(wt, ".env"), "SECRET=1\n")
	for lang, want := range map[string]string{"pt-BR": "arquivo ignorado pelo git: .env", "en": "file ignored by git: .env", "": "file ignored by git: .env"} {
		t.Setenv("TAKE4PRUNE_LANG", lang)
		if _, item := s.scan(wt); item.Subtitle != "Conductor · "+want {
			t.Errorf("%q: got %q, want %q", lang, item.Subtitle, want)
		}
	}
}

// clone puts a repository with work that exists nowhere else inside dir.
func (s sandbox) clone(dir string) {
	s.t.Helper()
	s.git(platform.HomeDir(), "clone", "-q", filepath.Join(platform.HomeDir(), "remote.git"), dir)
	s.commit(dir, "only here")
}

func TestRepositoryInsideRegenerableFolderIsNeverSafe(t *testing.T) {
	for folder, scan := range map[string]scanner.ScannerFunc{
		"node_modules/lib": scanner.ScanNodeModules,
		".venv/src/lib":    scanner.ScanDevRuntimes,
		"dist":             scanner.ScanBuildOutput,
	} {
		t.Run(folder, func(t *testing.T) {
			s := newSandbox(t)
			top := strings.Split(folder, "/")[0]
			s.write(filepath.Join(s.repo, "package.json"), "{}")
			if top == ".venv" {
				s.write(filepath.Join(s.repo, top, "pyvenv.cfg"), "")
			}
			clone := filepath.Join(s.repo, folder)
			s.clone(clone)
			s.write(filepath.Join(clone, "large.bin"), strings.Repeat("l", 11*1024*1024))
			s.age(s.repo, 30*24*time.Hour)
			s.cfg.ScanRoots = []string{filepath.Dir(s.repo)}
			cat := scan(s.cfg)
			if len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetyReview || cat.Items[0].Action != model.ActionTrashPath {
				t.Fatalf("expected one review item that goes to the Trash, got %+v", cat.Items)
			}
			cat.Items[0].Safety = model.SafetySafe
			cat.Items[0].Action = model.ActionDeletePath
			if out := s.clean(model.ScanReport{Categories: []model.CategoryReport{cat}}, true); out.Success || !exists(clone) {
				t.Errorf("an old scan deleted the repository: %+v", out)
			}
		})
		t.Run("worktree/"+folder, func(t *testing.T) {
			s := newSandbox(t)
			s.write(filepath.Join(s.repo, ".gitignore"), "node_modules/\n.venv/\ndist/\n")
			s.write(filepath.Join(s.repo, "package.json"), "{}")
			s.git(s.repo, "add", "-A")
			s.git(s.repo, "commit", "-qm", "ignore")
			s.git(s.repo, "push", "-q", "origin", "main")
			wt := s.worktree("wt")
			s.clone(filepath.Join(wt, folder))
			s.write(filepath.Join(wt, ".venv", "pyvenv.cfg"), "")
			s.age(wt, week)
			if _, item := s.scan(wt); item.Safety != model.SafetyReview {
				t.Errorf("expected review, got %s", item.Safety)
			}
		})
	}
}

// A dotfiles repository that ignores everything says nothing about a project's build folder.
func TestBuildFolderOfAnIgnoredProjectIsNeverSafe(t *testing.T) {
	s := newSandbox(t)
	s.git(platform.HomeDir(), "init", "-q")
	s.write(filepath.Join(platform.HomeDir(), ".gitignore"), "*\n")
	project := filepath.Join(platform.HomeDir(), "src", "plain")
	s.write(filepath.Join(project, "package.json"), "{}")
	s.write(filepath.Join(project, "build", "icon.psd"), strings.Repeat("i", 6*1024*1024))
	s.age(project, 30*24*time.Hour)
	s.cfg.ScanRoots = []string{filepath.Dir(project)}
	if cat := scanner.ScanBuildOutput(s.cfg); len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetyReview {
		t.Errorf("expected one review item, got %+v", cat.Items)
	}
}

func TestOldLocalHistoryLayoutIsNeverSafe(t *testing.T) {
	s := newSandbox(t)
	s.write(filepath.Join(platform.AppCacheDir(), "AndroidStudio4.0", "LocalHistory", "changes.storageData"), strings.Repeat("h", 6*1024*1024))
	if cat := scanner.ScanAppCaches(s.cfg); len(cat.Items) != 1 || cat.Items[0].Safety != model.SafetyReview {
		t.Errorf("expected one review item, got %+v", cat.Items)
	}
}

func TestGitFailureDuringTheScanDoesNotSkipTheBackup(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.write(filepath.Join(wt, "new.txt"), "only copy\n")
	link, err := os.ReadFile(filepath.Join(wt, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(wt, ".git"), "gitdir: /nonexistent\n")
	report, _ := s.scan(wt)
	s.write(filepath.Join(wt, ".git"), string(link))
	if out := s.clean(report, false); !out.Success || out.PatchPath == "" {
		t.Errorf("expected a patch once git answers again: %+v", out)
	}
}

// A repository deleted by hand leaves worktrees git cannot read; they still can go to the Trash.
func TestOrphanWorktreeGoesToTheTrash(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.write(filepath.Join(wt, "new.txt"), "only copy\n")
	if err := os.RemoveAll(s.repo); err != nil {
		t.Fatal(err)
	}
	report, _ := s.scan(wt)
	if out := s.clean(report, false); !out.Success || !exists(filepath.Join(out.TrashedTo, "new.txt")) {
		t.Errorf("expected the folder in the Trash: %+v", out)
	}
}

// The default: nothing reaches the Trash, and the patch is the only backup.
func TestWithoutTheTrashItemsAreDeletedForGood(t *testing.T) {
	s := newSandbox(t)
	s.cfg.UseTrash = false
	wt := s.worktree("wt")
	s.git(wt, "checkout", "-q", "--detach")
	s.commit(wt, "detached")
	sha := s.git(wt, "rev-parse", "HEAD")
	s.write(filepath.Join(wt, "new.txt"), "only copy\n")
	report, _ := s.scan(wt)
	out := s.clean(report, false)
	if !out.Success || out.TrashedTo != "" || out.PatchPath == "" || exists(wt) {
		t.Fatalf("worktree: %+v", out)
	}
	s.git(s.repo, "apply", out.PatchPath)
	if got, err := os.ReadFile(filepath.Join(s.repo, "new.txt")); err != nil || string(got) != "only copy\n" {
		t.Errorf("the patch did not restore the new file: %q, %v", got, err)
	}
	s.git(s.repo, "gc", "-q", "--prune=now")
	s.git(s.repo, "cat-file", "-e", sha)

	file := filepath.Join(platform.HomeDir(), "Downloads", "video.mov")
	s.write(file, "x")
	item := model.CleanupItem{ID: "f", Path: file, Safety: model.SafetyReview, Action: model.ActionTrashPath}
	out = s.clean(model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{item}}}}, false)
	if !out.Success || out.TrashedTo != "" || out.Action != string(model.ActionDeletePath) || exists(file) {
		t.Errorf("file: %+v", out)
	}
	if left, _ := os.ReadDir(platform.TrashDir()); len(left) != 0 {
		t.Errorf("something reached the Trash: %v", left)
	}
}

func TestTrashNeverMixesItemsWithTheSameName(t *testing.T) {
	s := newSandbox(t)
	seen := map[string]bool{}
	for _, parent := range []string{"a", "b", "c", "d"} {
		file := filepath.Join(platform.HomeDir(), "x", parent, "same.bin")
		dir := filepath.Join(platform.HomeDir(), "x", parent, "main")
		s.write(file, parent)
		s.write(filepath.Join(dir, "name.txt"), parent)
		for _, path := range []string{file, dir} {
			dest, err := platform.MoveToTrash(path)
			if err != nil || seen[dest] {
				t.Fatalf("%s: dest %q (seen: %v), err %v", path, dest, seen[dest], err)
			}
			seen[dest] = true
			if path == dir {
				dest = filepath.Join(dest, "name.txt")
			}
			if got, _ := os.ReadFile(dest); string(got) != parent {
				t.Errorf("%s holds %q, want %q", dest, got, parent)
			}
		}
	}
}

func TestGitGCInTheRepositoryDoesNotMakeItsWorktreesLookActive(t *testing.T) {
	s := newSandbox(t)
	wt := s.worktree("wt")
	s.age(wt, week)
	s.git(s.repo, "gc", "-q")
	if _, item := s.scan(wt); item.Safety != model.SafetySafe {
		t.Errorf("expected safe, got %+v", item)
	}
}

func TestHugeIdleLimitNeverMeansSafe(t *testing.T) {
	s := newSandbox(t)
	s.cfg.WorktreeAutoDays = 200000
	wt := s.worktree("wt")
	s.age(wt, 5*time.Hour)
	if _, item := s.scan(wt); item.Safety != model.SafetyReview {
		t.Errorf("expected review, got %s", item.Safety)
	}
}

func TestExcludedPathInsideSafeItemIsKept(t *testing.T) {
	s := newSandbox(t)
	logs := filepath.Join(platform.HomeDir(), "Library", "Logs")
	kept := filepath.Join(logs, "Mine", "a.log")
	s.write(kept, "a")
	s.cfg.ExcludePaths = []string{filepath.Dir(kept)}
	item := model.CleanupItem{ID: "logs", Path: logs, Safety: model.SafetySafe, Action: model.ActionDeletePath}
	if out := s.clean(model.ScanReport{Categories: []model.CategoryReport{{Items: []model.CleanupItem{item}}}}, true); out.Success || !exists(kept) {
		t.Errorf("deleted a path on the ignored list: %+v", out)
	}
}
