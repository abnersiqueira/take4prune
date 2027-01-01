package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// TestMain points HOME at a temp dir so no test scans the real one.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "take4prune-test-home")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT", "ANDROID_AVD_HOME", "ANDROID_USER_HOME", "ANDROID_EMULATOR_HOME",
		"ANDROID_SDK_HOME", "HOMEBREW_PREFIX", "CODEX_HOME", "COLIMA_HOME", "XDG_CONFIG_HOME", "TAKE4PRUNE_LANG"} {
		os.Unsetenv(name)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func newHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func put(t *testing.T, content string, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// putBig writes a file above every minimum size.
func putBig(t *testing.T, parts ...string) string {
	t.Helper()
	return put(t, string(make([]byte, 11<<20)), parts...)
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// fakeCommand puts a shell script ahead of the real command.
func fakeCommand(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	put(t, "#!/bin/sh\n"+script, dir, name)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func ageTree(t *testing.T, root string, days int) {
	t.Helper()
	when := time.Now().AddDate(0, 0, -days)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(p, when, when)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// offered maps the path of each item to the item, and fails if a review kind is marked safe.
func offered(t *testing.T, items []model.CleanupItem) map[string]model.CleanupItem {
	t.Helper()
	byPath := map[string]model.CleanupItem{}
	for _, it := range items {
		if it.Kind != "" && it.Safety != model.SafetyReview {
			t.Errorf("%s must be review", it.Name)
		}
		byPath[it.Path] = it
	}
	return byPath
}

func want(t *testing.T, got map[string]model.CleanupItem, paths ...string) {
	t.Helper()
	if len(got) != len(paths) {
		t.Errorf("got %d item(s), want %d: %v", len(got), len(paths), got)
	}
	for _, p := range paths {
		if _, ok := got[p]; !ok {
			t.Errorf("missing %s", p)
		}
	}
}
