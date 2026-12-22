// Package apps lists installed macOS apps, finds what belongs to each one and removes it.
package apps

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/platform"
	"github.com/abnersiqueira/take4prune/core/internal/scanner"
)

type Match string

const (
	MatchApp      Match = "app"
	MatchExact    Match = "exact"    // named after an identifier the app declares
	MatchName     Match = "name"     // named after the app: a guess, never preselected
	MatchService  Match = "service"  // in /Library: only shown, never removed
	MatchInfo     Match = "info"     // in the home folder: only shown, never removed
	MatchLeftover Match = "leftover" // no installed app claims it
)

// App is an installed app the user can remove.
type App struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	BundleID      string `json:"bundle_id"`
	SizeBytes     int64  `json:"size_bytes"`        // the app plus its data, guesses included
	ByName        bool   `json:"by_name,omitempty"` // SizeBytes includes data that only matches the app's name
	NeedsPassword bool   `json:"needs_password"`
	Cask          string `json:"cask,omitempty"`

	names, ids, groups, helpers []string
}

// Item is one file or folder related to an app.
type Item struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Folder        string `json:"folder"`
	Match         Match  `json:"match"`
	SizeBytes     int64  `json:"size_bytes"`
	Unreadable    bool   `json:"unreadable,omitempty"`
	Selected      bool   `json:"selected"`
	NeedsPassword bool   `json:"needs_password,omitempty"`
	Warning       string `json:"warning,omitempty"`
	AppPath       string `json:"app_path,omitempty"` // only for pending items: the app they came from
}

// Plan is what the user sees before removing. App is nil for leftovers.
type Plan struct {
	App   *App   `json:"app,omitempty"`
	Items []Item `json:"items"`
}

// Roots says where to look, so tests can point at a fake Mac.
type Roots struct {
	Apps       []string
	SystemApps []string
	Home       string
	Library    string
	SysLibrary string
	Caskroom   string
}

const ownBundleID = "com.take4.prune"

func DefaultRoots() Roots {
	home := platform.HomeDir()
	r := Roots{
		Apps:       []string{"/Applications", filepath.Join(home, "Applications")},
		SystemApps: []string{"/System/Applications", "/System/Applications/Utilities", "/System/Library/CoreServices"},
		Home:       home,
		Library:    filepath.Join(home, "Library"),
		SysLibrary: "/Library",
		Caskroom:   "/opt/homebrew/Caskroom",
	}
	if _, err := os.Stat(r.Caskroom); err != nil {
		r.Caskroom = "/usr/local/Caskroom"
	}
	return r
}

// Discover lists the apps the user can remove, by name and without sizes.
func Discover(r Roots) []App {
	var paths []string
	for _, root := range r.Apps {
		for _, pattern := range []string{"*.app", "*/*.app"} {
			found, _ := filepath.Glob(filepath.Join(root, pattern))
			for _, p := range found {
				if info, err := os.Lstat(p); err == nil && info.IsDir() && !strings.HasSuffix(filepath.Dir(p), ".app") {
					paths = append(paths, p)
				}
			}
		}
	}
	casks := caskTokens(r)
	all := make([]App, len(paths))
	parallel(len(paths), func(i int) {
		all[i] = readApp(paths[i])
		all[i].Cask = casks[paths[i]]
	})
	all = slices.DeleteFunc(all, func(a App) bool {
		return strings.HasPrefix(a.BundleID, "com.apple.") || a.BundleID == ownBundleID
	})
	slices.SortFunc(all, func(a, b App) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Path, b.Path))
	})
	return all
}

func readApp(path string) App {
	a := App{
		Name:          strings.TrimSuffix(filepath.Base(path), ".app"),
		Path:          path,
		BundleID:      bundleID(path),
		NeedsPassword: !platform.OwnedByUser(path),
	}
	a.names = []string{a.Name}
	info := filepath.Join(path, "Contents", "Info.plist")
	if n := plistValue(info, "CFBundleName"); n != "" {
		a.names = append(a.names, n)
	}
	if a.BundleID != "" {
		a.ids = append(a.ids, strings.ToLower(a.BundleID))
	}
	for _, sub := range []string{"PlugIns", "XPCServices", "Library/LoginItems", "Frameworks"} {
		dir := filepath.Join(path, "Contents", sub)
		entries, _ := os.ReadDir(dir) // not Glob: an app's name may contain brackets
		for _, e := range entries {
			if !slices.Contains([]string{".appex", ".xpc", ".app"}, filepath.Ext(e.Name())) {
				continue
			}
			if id := bundleID(filepath.Join(dir, e.Name())); id != "" {
				a.ids = append(a.ids, strings.ToLower(id))
			}
		}
	}
	a.helpers = strings.Fields(plistValue(info, "SMPrivilegedExecutables"))
	a.groups = appGroups(path)
	return a
}

func bundleID(bundle string) string {
	return plistValue(filepath.Join(bundle, "Contents", "Info.plist"), "CFBundleIdentifier")
}

// plistValue returns "" when the file or the key is missing or unreadable. For a dictionary it returns the keys.
func plistValue(file, key string) string {
	if _, err := os.Stat(file); err != nil {
		return ""
	}
	out, err := scanner.RunCommand(10*time.Second, "", "plutil", "-extract", key, "raw", "-o", "-", file)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

var (
	groupArray  = regexp.MustCompile(`(?s)<key>com\.apple\.security\.application-groups</key>\s*<array>(.*?)</array>`)
	plistString = regexp.MustCompile(`<string>([^<]+)</string>`)
)

func appGroups(app string) []string {
	out, err := scanner.RunCommand(10*time.Second, "", "codesign", "-d", "--entitlements", "-", "--xml", app)
	if err != nil {
		return nil
	}
	var groups []string
	if m := groupArray.FindStringSubmatch(out); m != nil {
		for _, s := range plistString.FindAllStringSubmatch(m[1], -1) {
			groups = append(groups, strings.ToLower(s[1]))
		}
	}
	return groups
}

// caskTokens maps an app's path to the Homebrew cask that installed it.
func caskTokens(r Roots) map[string]string {
	tokens := map[string]string{}
	links, _ := filepath.Glob(filepath.Join(r.Caskroom, "*", "*", "*.app"))
	for _, link := range links {
		if target, err := os.Readlink(link); err == nil {
			tokens[target] = filepath.Base(filepath.Dir(filepath.Dir(link)))
		}
	}
	return tokens
}

// parallel runs f(0..n-1) with one worker per CPU.
func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for i := range n {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			f(i)
			<-slots
		}()
	}
	wg.Wait()
}

func itemID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return "app_" + hex.EncodeToString(sum[:8])
}
