package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestMain points HOME at a temp dir so no test can reach the real Library or ~/.take4prune.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "take4prune-test-home")
	if err != nil {
		panic(err)
	}
	exitTimeout = 100 * time.Millisecond
	bigRow, topRow = 1000, 100
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// newRoots builds an empty fake Mac. The tests read plists with plutil, so they only run on macOS.
func newRoots(t *testing.T) Roots {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("needs plutil and codesign")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := Roots{
		Apps:       []string{filepath.Join(base, "Applications"), filepath.Join(base, "home", "Applications")},
		SystemApps: []string{filepath.Join(base, "System", "Applications")},
		Home:       filepath.Join(base, "home"),
		Library:    filepath.Join(base, "home", "Library"),
		SysLibrary: filepath.Join(base, "Library"),
		Caskroom:   filepath.Join(base, "Caskroom"),
	}
	for _, dir := range append([]string{r.Library, r.SysLibrary, r.SystemApps[0]}, r.Apps...) {
		mkdir(t, dir)
	}
	return r
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, content string) string {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func plist(body ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` + strings.Join(body, "") + `</dict></plist>`
}

func key(name, value string) string {
	return "<key>" + name + "</key><string>" + value + "</string>"
}

// addBundle writes a bundle's Info.plist and returns the bundle's path.
func addBundle(t *testing.T, path, bundleID string, extra ...string) string {
	t.Helper()
	put(t, filepath.Join(path, "Contents", "Info.plist"), plist(append(extra, key("CFBundleIdentifier", bundleID))...))
	return path
}

// addApp creates <Apps[0]>/<name>.app.
func addApp(t *testing.T, r Roots, name, bundleID string, extra ...string) string {
	t.Helper()
	return addBundle(t, filepath.Join(r.Apps[0], name+".app"), bundleID, extra...)
}

func names(list []App) []string {
	out := []string{}
	for _, a := range list {
		out = append(out, a.Name)
	}
	return out
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}
