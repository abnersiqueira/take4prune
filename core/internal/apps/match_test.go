package apps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

var (
	en     = model.Settings{Language: "en", UseTrash: true}
	direct = model.Settings{Language: "en"} // the default: delete for good
)

func inspect(t *testing.T, r Roots, cfg model.Settings, app string) map[string]Item {
	t.Helper()
	plan, err := Inspect(r, cfg, app)
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]Item{}
	for _, it := range plan.Items {
		rel := it.Path
		for _, root := range []string{r.Library, r.SysLibrary, r.Home} {
			if after, ok := strings.CutPrefix(rel, root+"/"); ok {
				rel = after
				break
			}
		}
		items[rel] = it
	}
	return items
}

func wantItem(t *testing.T, items map[string]Item, path string, match Match, selected bool) {
	t.Helper()
	it, ok := items[path]
	if !ok {
		t.Errorf("%s: missing", path)
	} else if it.Match != match || it.Selected != selected {
		t.Errorf("%s: got %s selected=%v, want %s selected=%v", path, it.Match, it.Selected, match, selected)
	}
}

func wantAbsent(t *testing.T, items map[string]Item, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if it, ok := items[p]; ok {
			t.Errorf("%s: should not be offered, got %s", p, it.Match)
		}
	}
}

func TestInspectSelectsOnlyExactMatches(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.Orca")
	addBundle(t, filepath.Join(app, "Contents", "PlugIns", "Share.appex"), "com.x.orca.share")
	lib := func(p string) { put(t, filepath.Join(r.Library, p), "dados") }
	lib("Application Support/com.x.Orca/a.db")
	lib("Preferences/com.x.orca.plist")
	lib("HTTPStorages/com.x.orca.binarycookies")
	lib("Containers/com.x.orca.share/a")
	lib("Application Support/orca/a.db")
	lib("Application Support/me.y.orca/a.db")
	lib("Preferences/com.x.orca.canary.plist")
	lib("Preferences/com.apple.orca.plist")

	items := inspect(t, r, en, app)

	wantItem(t, items, app, MatchApp, true)
	wantItem(t, items, "Application Support/com.x.Orca", MatchExact, true)
	wantItem(t, items, "Preferences/com.x.orca.plist", MatchExact, true)
	wantItem(t, items, "HTTPStorages/com.x.orca.binarycookies", MatchExact, true)
	wantItem(t, items, "Containers/com.x.orca.share", MatchExact, true)
	wantItem(t, items, "Application Support/orca", MatchName, false)
	wantItem(t, items, "Application Support/me.y.orca", MatchName, false)
	wantAbsent(t, items, "Preferences/com.x.orca.canary.plist", "Preferences/com.apple.orca.plist")
	if w := items["Application Support/orca"].Warning; w != "Matched by name only. Check it first." {
		t.Errorf("name match warning: %q", w)
	}
}

func TestInspectNeverOffersAnotherAppsDataByName(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.app")
	addApp(t, r, "Outro", "com.y.orca")
	put(t, filepath.Join(r.Library, "Application Support/com.y.orca/a"), "dados")

	wantAbsent(t, inspect(t, r, en, app), "Application Support/com.y.orca")
}

func TestInspectMatchesVendorFolder(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Google Chrome", "com.google.Chrome")
	put(t, filepath.Join(r.Library, "Application Support/Google/Chrome/a"), "dados")
	put(t, filepath.Join(r.Library, "Application Support/Google/DriveFS/a"), "dados")

	items := inspect(t, r, en, app)

	wantItem(t, items, "Application Support/Google/Chrome", MatchName, false)
	wantAbsent(t, items, "Application Support/Google", "Application Support/Google/DriveFS")
}

const groups = "<plist version=\"1.0\"><dict><key>com.apple.security.application-groups</key><array><string>%s</string></array></dict></plist>"

// signApp gives an app the entitlement that declares a group container.
func signApp(t *testing.T, app, group string) {
	t.Helper()
	exe := filepath.Join(app, "Contents", "MacOS", "x")
	mkdir(t, filepath.Dir(exe))
	data, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	info := filepath.Join(app, "Contents", "Info.plist")
	raw, _ := os.ReadFile(info)
	put(t, info, strings.Replace(string(raw), "<dict>", "<dict>"+key("CFBundleExecutable", "x"), 1))
	ent := put(t, filepath.Join(t.TempDir(), "e.plist"), strings.Replace(groups, "%s", group, 1))
	run(t, "codesign", "--force", "--sign", "-", "--entitlements", ent, app)
}

func TestInspectOffersDeclaredGroup(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	signApp(t, app, "TEAM.dev.orca")
	put(t, filepath.Join(r.Library, "Group Containers/TEAM.dev.orca/a"), "dados")

	wantItem(t, inspect(t, r, en, app), "Group Containers/TEAM.dev.orca", MatchExact, true)
}

func TestInspectIgnoresSharedIdentifiersAndGroups(t *testing.T) {
	r := newRoots(t)
	apps := []string{addApp(t, r, "Orca", "com.x.orca"), addApp(t, r, "Lince", "com.x.lince")}
	for _, app := range apps {
		signApp(t, app, "TEAM.comum") // before the unsigned bundle, which codesign would refuse
		addBundle(t, filepath.Join(app, "Contents", "XPCServices", "Updater.xpc"), "org.sparkle.Updater")
	}
	put(t, filepath.Join(r.Library, "Caches/org.sparkle.Updater/a"), "dados")
	put(t, filepath.Join(r.Library, "Group Containers/TEAM.comum/a"), "dados")

	for _, app := range apps {
		wantAbsent(t, inspect(t, r, en, app), "Caches/org.sparkle.Updater", "Group Containers/TEAM.comum")
	}
}

func TestInspectMatchesAgentByProgram(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	args := func(p string) string {
		return plist("<key>ProgramArguments</key><array><string>" + p + "</string></array>")
	}
	put(t, filepath.Join(r.Library, "LaunchAgents/qualquer.plist"), args(app+"/Contents/MacOS/x"))
	put(t, filepath.Join(r.Library, "LaunchAgents/alheio.plist"), args("/usr/bin/true"))

	items := inspect(t, r, en, app)

	wantItem(t, items, "LaunchAgents/qualquer.plist", MatchExact, true)
	wantAbsent(t, items, "LaunchAgents/alheio.plist")
}

func TestInspectShowsServicesWithoutSelecting(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca",
		"<key>SMPrivilegedExecutables</key><dict>"+key("com.x.helper", "anchor")+"</dict>")
	put(t, filepath.Join(r.SysLibrary, "LaunchDaemons/a.plist"), plist(key("Program", app+"/Contents/MacOS/x")))
	put(t, filepath.Join(r.SysLibrary, "PrivilegedHelperTools/com.x.helper"), "bin")
	put(t, filepath.Join(r.SysLibrary, "LaunchDaemons/outro.plist"), plist(key("Program", "/Applications/Outro.app/x")))

	items := inspect(t, r, en, app)

	wantItem(t, items, "LaunchDaemons/a.plist", MatchService, false)
	wantItem(t, items, "PrivilegedHelperTools/com.x.helper", MatchService, false)
	wantAbsent(t, items, "LaunchDaemons/outro.plist")
	if items["LaunchDaemons/a.plist"].Warning == "" {
		t.Error("a service must explain why it stays")
	}
}

func TestInspectNeverSelectsGitRepositories(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	mkdir(t, filepath.Join(r.Library, "Application Support/com.x.orca/ws/.git"))

	items := inspect(t, r, en, app)

	wantItem(t, items, "Application Support/com.x.orca", MatchExact, false)
	if w := items["Application Support/com.x.orca"].Warning; w != "Contains a git repository." {
		t.Errorf("warning: %q", w)
	}
}

func TestUnfinishedGitSearchCountsAsRisk(t *testing.T) {
	if found, finished := hasGit(t.TempDir(), 0); found || finished {
		t.Fatalf("found=%v finished=%v, want an unfinished search", found, finished)
	}
}

func TestInspectHomeFoldersAreInfoOnly(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	mkdir(t, filepath.Join(r.Home, "orca", "ws", ".git"))
	mkdir(t, filepath.Join(r.Home, ".orca"))

	items := inspect(t, r, en, app)

	wantItem(t, items, "orca", MatchInfo, false)
	wantItem(t, items, ".orca", MatchInfo, false)
}

func TestInspectSkipsExcludedAndLinkedData(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Orca", "com.x.orca")
	ignored := filepath.Join(r.Library, "Caches/com.x.orca")
	mkdir(t, ignored)
	outside := t.TempDir()
	mkdir(t, filepath.Join(r.Library, "Application Support"))
	if err := os.Symlink(outside, filepath.Join(r.Library, "Application Support/com.x.orca")); err != nil {
		t.Fatal(err)
	}
	cfg := en
	cfg.ExcludePaths = []string{ignored}

	wantAbsent(t, inspect(t, r, cfg, app), "Caches/com.x.orca", "Application Support/com.x.orca")
}

func TestInspectMarksUnreadableFolder(t *testing.T) {
	// Without Full Disk Access macOS lists a container but not the Data folder inside it.
	for _, locked := range []string{"", "Data"} {
		t.Run("locked "+locked, func(t *testing.T) {
			r := newRoots(t)
			app := addApp(t, r, "Orca", "com.x.orca")
			dir := filepath.Join(r.Library, "Containers/com.x.orca", locked)
			mkdir(t, dir)
			if err := os.Chmod(dir, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

			it := inspect(t, r, en, app)["Containers/com.x.orca"]

			if !it.Unreadable || it.Selected || it.Warning != "Could not check for git repositories." {
				t.Fatalf("want unreadable and not selected, got %+v", it)
			}
		})
	}
}

func TestInspectWithoutIdentifierOffersOnlyTheApp(t *testing.T) {
	r := newRoots(t)
	app := filepath.Join(r.Apps[0], "Zeta.app")
	put(t, filepath.Join(app, "Contents", "Info.plist"), "lixo")
	put(t, filepath.Join(r.Library, "Preferences/.plist"), "x")
	put(t, filepath.Join(r.Library, "Application Support/com.x.outro/a"), "x")

	items := inspect(t, r, en, app)

	if len(items) != 1 {
		t.Fatalf("want only the app, got %v", items)
	}
	wantItem(t, items, app, MatchApp, true)
}

func TestInspectRefusesUnknownApp(t *testing.T) {
	r := newRoots(t)
	if _, err := Inspect(r, en, filepath.Join(r.Apps[0], "Nada.app")); err == nil {
		t.Fatal("want an error")
	}
}

func TestListAddsDataAndSortsBySize(t *testing.T) {
	r := newRoots(t)
	addApp(t, r, "Alfa", "com.x.alfa")
	addApp(t, r, "Orca", "com.x.orca")
	put(t, filepath.Join(r.Library, "Caches/com.x.orca/a"), strings.Repeat("x", 5000))
	put(t, filepath.Join(r.Library, "Caches/orca/a"), strings.Repeat("x", 100_000))

	got := List(r, en)

	if len(got) != 2 || got[0].Name != "Orca" || got[0].SizeBytes < 105_000 {
		t.Fatalf("want Orca first with all of its data, got %+v", got)
	}
}

func TestLeftoversRules(t *testing.T) {
	r := newRoots(t)
	addApp(t, r, "Orca", "com.x.orca")
	now := time.Now()
	old := func(p string, days int) {
		path := put(t, filepath.Join(r.Library, p), "dados")
		when := now.AddDate(0, 0, -days)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{
		"Preferences/com.sumiu.app.plist", "Preferences/com.x.velho.plist",
		"Preferences/com.x.orca.plist", "Preferences/com.x.orca.helper.plist", "Preferences/me.y.orca.plist",
		"Preferences/group.com.apple.mail.plist", "LaunchAgents/com.sumiu.agente.plist", "Caches/nod",
	} {
		old(p, 40)
	}
	old("Caches/com.novo.app", 29)
	// Writing deep inside a folder does not change the folder's own date.
	old("Caches/com.usado.app/db/data.sqlite", 1)
	when := now.AddDate(0, 0, -90)
	for _, dir := range []string{"Caches/com.usado.app/db", "Caches/com.usado.app"} {
		if err := os.Chtimes(filepath.Join(r.Library, dir), when, when); err != nil {
			t.Fatal(err)
		}
	}

	plan := Leftovers(r, en, now)

	got := map[string]Item{}
	for _, it := range plan.Items {
		got[it.Name] = it
		if it.Match != MatchLeftover || it.Selected {
			t.Errorf("%s: leftovers are never preselected: %+v", it.Name, it)
		}
	}
	if len(got) != 2 {
		t.Fatalf("want 2 leftovers, got %v", got)
	}
	if it, ok := got["com.sumiu.app.plist"]; !ok || it.Warning != "" {
		t.Errorf("com.sumiu.app: %+v", it)
	}
	if it := got["com.x.velho.plist"]; it.Warning != "May be shared with Orca." {
		t.Errorf("com.x.velho: %+v", it)
	}
	if plan.App != nil {
		t.Error("leftovers have no app")
	}
}

func TestListCountsWhatOnlyMatchesByName(t *testing.T) {
	r := newRoots(t)
	chrome := addApp(t, r, "Google Chrome", "com.google.Chrome")
	put(t, filepath.Join(r.Library, "Application Support/Google/Chrome/x"), strings.Repeat("x", 1000))
	orca := addApp(t, r, "Orca", "com.x.orca")
	put(t, filepath.Join(r.Library, "Caches/com.x.orca/x"), strings.Repeat("x", 1000))
	// Acme/Pro is inside Acme, and both match this app.
	acme := addApp(t, r, "Acme Pro", "com.y.pro", key("CFBundleName", "Acme"))
	put(t, filepath.Join(r.Library, "Application Support/Acme/Pro/x"), strings.Repeat("x", 100_000))

	list := map[string]App{}
	for _, a := range List(r, en) {
		list[a.Path] = a
	}
	if a := list[chrome]; a.SizeBytes < 1000 || !a.ByName {
		t.Errorf("chrome: %+v", a)
	}
	if a := list[orca]; a.SizeBytes < 1000 || a.ByName {
		t.Errorf("orca has only exact data: %+v", a)
	}
	if a := list[acme]; a.SizeBytes > 150_000 {
		t.Errorf("a folder was counted twice: %+v", a)
	}

	plan, err := Inspect(r, en, chrome)
	if err != nil || plan.App.SizeBytes != list[chrome].SizeBytes {
		t.Fatalf("err=%v detail=%d list=%d", err, plan.App.SizeBytes, list[chrome].SizeBytes)
	}
	for _, it := range plan.Items {
		if it.Match == MatchName && it.Selected {
			t.Errorf("a guess was preselected: %+v", it)
		}
	}
}
