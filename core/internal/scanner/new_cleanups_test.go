package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

func TestAndroidSDK(t *testing.T) {
	setup := func(t *testing.T) (sdk, avd, used, free, emulator string) {
		home := newHome(t)
		sdk = filepath.Join(home, "sdk")
		t.Setenv("ANDROID_HOME", sdk)
		t.Setenv("ANDROID_SDK_ROOT", sdk) // the same folder twice
		image := func(api string) string {
			dir := filepath.Join(sdk, "system-images", api, "google_apis", "arm64-v8a")
			put(t, "", dir, "package.xml")
			putBig(t, dir, "system.img")
			return dir
		}
		used, free = image("android-34"), image("android-35")
		putBig(t, sdk, "system-images", "android-99", "mine", "arm64-v8a", "system.img") // built by the user
		emulator = filepath.Join(sdk, "emulator")
		put(t, "", emulator, "package.xml")
		putBig(t, emulator, "qemu")
		return sdk, filepath.Join(home, ".android", "avd"), used, free, emulator
	}
	config := "image.sysdir.1 = system-images/android-34/google_apis/arm64-v8a/\n"

	t.Run("image in use stays, and so does the emulator", func(t *testing.T) {
		_, avd, _, free, _ := setup(t)
		put(t, config, avd, "Pixel.avd", "config.ini")
		want(t, offered(t, androidItems(model.Settings{})), free)
	})
	t.Run("no device", func(t *testing.T) {
		_, _, used, free, emulator := setup(t)
		want(t, offered(t, androidItems(model.Settings{})), used, free, emulator)
	})
	t.Run("device elsewhere", func(t *testing.T) {
		_, avd, _, free, _ := setup(t)
		device := filepath.Join(t.TempDir(), "Pixel.avd")
		put(t, config, device, "config.ini")
		put(t, "path="+device+"\npath.rel=avd/Pixel.avd\n", avd, "Pixel.ini")
		want(t, offered(t, androidItems(model.Settings{})), free)
	})
	t.Run("ANDROID_AVD_HOME", func(t *testing.T) {
		_, _, _, free, _ := setup(t)
		dir := t.TempDir()
		t.Setenv("ANDROID_AVD_HOME", dir)
		put(t, config, dir, "Pixel.avd", "config.ini")
		want(t, offered(t, androidItems(model.Settings{})), free)
	})
	t.Run("unreadable devices", func(t *testing.T) {
		for name, files := range map[string][2]string{
			"no config":     {"Pixel.avd/userdata.img", ""},
			"no image":      {"Pixel.avd/config.ini", "hw.ramSize=2048\n"},
			"dangling .ini": {"Pixel.ini", "path=/nowhere/Pixel.avd\n"},
		} {
			_, avd, _, _, _ := setup(t)
			put(t, files[1], avd, files[0])
			if got := androidItems(model.Settings{}); len(got) != 0 {
				t.Errorf("%s: offered %v", name, got)
			}
		}
	})
	t.Run("ignored", func(t *testing.T) {
		sdk, _, used, _, emulator := setup(t)
		cfg := model.Settings{ExcludePaths: []string{filepath.Join(sdk, "system-images", "android-35")}}
		want(t, offered(t, androidItems(cfg)), used, emulator)
	})
	t.Run("recheck", func(t *testing.T) {
		_, avd, used, free, _ := setup(t)
		items := offered(t, androidItems(model.Settings{}))
		put(t, config, avd, "Pixel.avd", "config.ini")
		if _, why := ReviewNow(model.Settings{}, items[used]); why == "" {
			t.Error("a device started to use the image, but it can still be removed")
		}
		if _, why := ReviewNow(model.Settings{}, items[free]); why != "" {
			t.Errorf("free image refused: %s", why)
		}
	})
}

func TestAgentCLIs(t *testing.T) {
	if _, ok := openFiles(); !ok {
		t.Skip("lsof is not available")
	}
	binary := "\xcf\xfa\xed\xfe" + string(make([]byte, 6<<20))

	t.Run("codex", func(t *testing.T) {
		home := newHome(t)
		pkg := filepath.Join(home, ".codex", "packages", "standalone")
		for _, v := range []string{"0.99.0-x", "0.100.0-x", "0.101.0-x"} {
			put(t, binary, pkg, "releases", v, "codex")
		}
		put(t, binary, home, ".codex", "packages", "other", "releases", "0.1.0-x", "codex") // no `current`
		link(t, filepath.Join(pkg, "releases", "0.100.0-x"), filepath.Join(pkg, "current"))
		want(t, offered(t, agentCLIItems(model.Settings{})), filepath.Join(pkg, "releases", "0.99.0-x"))
	})

	t.Run("claude", func(t *testing.T) {
		home := newHome(t)
		versions := filepath.Join(home, ".local", "share", "claude", "versions")
		bundle := filepath.Join(versions, "bundles", "2.1.8@abc.def")
		exe := put(t, binary, bundle, "claude.app", "claude")
		link(t, exe, filepath.Join(versions, "2.1.8"))
		file := put(t, binary, versions, "2.1.9")
		put(t, binary, versions, "2.1.10")
		put(t, binary, versions, "2.1.11") // downloaded, not in use yet
		bin := filepath.Join(home, ".local", "bin", "claude")

		if got := agentCLIItems(model.Settings{}); len(got) != 0 {
			t.Fatalf("offered without knowing the current version: %v", got)
		}
		link(t, filepath.Join(versions, "2.1.10"), bin)
		got := offered(t, agentCLIItems(model.Settings{}))
		want(t, got, bundle, file)
		if it := got[bundle]; len(it.Paths) != 2 || it.Action != model.ActionTrashPaths {
			t.Errorf("the link must go with its bundle: %+v", it)
		}

		running, err := os.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		defer running.Close()
		want(t, offered(t, agentCLIItems(model.Settings{})), file)
		if _, why := ReviewNow(model.Settings{}, got[bundle]); why == "" {
			t.Error("a version in use can still be removed")
		}
	})

	t.Run("backups", func(t *testing.T) {
		home := newHome(t)
		bin := filepath.Join(home, ".local", "bin")
		put(t, binary, bin, "tool")
		old := put(t, binary, bin, "tool.old")
		put(t, binary, bin, "gone.bak") // no current one
		put(t, "#!/bin/sh\n", bin, "script")
		put(t, "#!/bin/sh\n"+strings.Repeat("#", 6<<20), bin, "script.bak")
		want(t, offered(t, agentCLIItems(model.Settings{})), old)
	})
}

func TestCompareVersions(t *testing.T) {
	ordered := []string{"1.2.3-alpha.2", "1.2.3-beta.2", "1.2.3-beta.10", "1.2.3-rc2", "1.2.3-rc10", "1.2.3", "1.2.10", "1.10.0", "v2.0.0"}
	for i := range ordered[1:] {
		if compareVersions(ordered[i], ordered[i+1]) >= 0 || compareVersions(ordered[i+1], ordered[i]) <= 0 {
			t.Errorf("%s must come before %s", ordered[i], ordered[i+1])
		}
	}
	for _, other := range []string{"latest", "1.2.3-custom", ""} {
		if compareVersions(other, "1.2.3") != 0 {
			t.Errorf("%q must not be older or newer", other)
		}
	}
}

func TestColima(t *testing.T) {
	home := newHome(t)
	lima := filepath.Join(home, ".colima", "_lima")
	vm := func(name string) string {
		put(t, "additionalDisks:\n    - name: "+name+"\n", lima, name, "lima.yaml")
		putBig(t, lima, "_disks", name, "datadisk")
		return filepath.Join(lima, name)
	}
	vm("colima")
	put(t, "", lima, "_disks", "colima", "in_use_by")
	stopped := vm("colima-stopped")
	vm("colima-locked")
	put(t, "", lima, "_disks", "colima-locked", "in_use_by")
	orphan := filepath.Dir(putBig(t, lima, "_disks", "colima-gone", "datadisk"))
	putBig(t, lima, "_disks", "colima-used", "datadisk")
	put(t, "", lima, "_disks", "colima-used", "in_use_by")
	putBig(t, lima, "_disks", "shared", "datadisk")
	put(t, "additionalDisks:\n    - name: shared\n", lima, "colima", "lima.yaml")

	list := put(t, `{"name":"default","status":"Running"}
{"name":"stopped","status":"Stopped"}
{"name":"locked","status":"Stopped"}
{"name":"--all","status":"Stopped"}
`, home, "list.json")
	fakeCommand(t, "colima", `cat "$HOME/list.json"`)

	got := offered(t, colimaItems(model.Settings{}))
	want(t, got, stopped, orphan)
	if cmd := strings.Join(got[stopped].Command, " "); cmd != "colima delete --force --data --profile stopped" {
		t.Errorf("command: %s", cmd)
	}

	want(t, offered(t, colimaItems(model.Settings{ExcludePaths: []string{filepath.Join(lima, "_disks", "colima-stopped")}})), orphan)

	if err := os.WriteFile(list, []byte(`{"name":"stopped","status":"Running"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, why := ReviewNow(model.Settings{}, got[stopped]); why == "" {
		t.Error("a running VM can be deleted")
	}

	fakeCommand(t, "colima", "exit 1")
	if got := colimaItems(model.Settings{}); len(got) != 0 {
		t.Errorf("offered without an answer from colima: %v", got)
	}
}

func TestOldBuilderVersions(t *testing.T) {
	setup := func(t *testing.T) (model.Settings, string) {
		home := newHome(t)
		app := filepath.Join(home, "src", "app")
		put(t, "{}", app, "package.json")
		put(t, "out/\n", app, ".gitignore")
		gitRun(t, app, "init", "-q")
		out := filepath.Join(app, "out")
		put(t, "", out, builderMarker)
		return model.Settings{ScanRoots: []string{filepath.Join(home, "src")}}, out
	}

	t.Run("only versions below the newest", func(t *testing.T) {
		cfg, out := setup(t)
		dmg := putBig(t, out, "My App-1.9.0-arm64.dmg")
		sum := put(t, "x", out, "My App-1.9.0-arm64.dmg.blockmap")
		exe := putBig(t, out, "My App Setup 1.9.0.exe")
		putBig(t, out, "My App-1.10.0-arm64.dmg")
		putBig(t, out, "other-tool-0.1.0.zip") // another product, in its newest version
		put(t, "version: 1.10.0\nfiles:\n  - url: My App-1.10.0-arm64.dmg\n", out, "latest-mac.yml")
		winManifest := put(t, "version: 1.9.0\nfiles:\n  - url: My-App-Setup-1.9.0.exe\npath: My-App-Setup-1.9.0.exe\n", out, "latest.yml")

		items := oldBuilderVersions(cfg)
		if len(items) != 1 || items[0].Name != "app 1.9.0" || items[0].Safety != model.SafetyReview || items[0].Action != model.ActionTrashPaths {
			t.Fatalf("got %+v", items)
		}
		if got := strings.Join(items[0].Paths, "|"); got != strings.Join([]string{exe, dmg, sum, winManifest}, "|") {
			t.Errorf("paths: %s", got)
		}
		if !strings.Contains(items[0].Recreation, "latest.yml") {
			t.Errorf("no warning about the manifest: %s", items[0].Recreation)
		}
		if _, why := ReviewNow(cfg, items[0]); why != "" {
			t.Errorf("refused: %s", why)
		}
		putBig(t, out, "My App-1.9.0-x64.dmg")
		if _, why := ReviewNow(cfg, items[0]); why == "" {
			t.Error("a file nobody saw would be removed")
		}
	})
	t.Run("manifest that also lists a newer file", func(t *testing.T) {
		cfg, out := setup(t)
		putBig(t, out, "app-1.0.0.dmg")
		putBig(t, out, "app-2.0.0.dmg")
		put(t, "version: 2.0.0\nfiles:\n  - url: app-2.0.0.dmg\n  - url: app-1.0.0.dmg\n", out, "latest-mac.yml")
		if got := oldBuilderVersions(cfg); len(got) != 0 {
			t.Errorf("offered %v", got)
		}
	})
	t.Run("not ignored by git or not electron-builder", func(t *testing.T) {
		cfg, out := setup(t)
		putBig(t, out, "app-1.0.0.dmg")
		putBig(t, out, "app-2.0.0.dmg")
		ignore := put(t, "", filepath.Dir(out), ".gitignore")
		if got := oldBuilderVersions(cfg); len(got) != 0 {
			t.Errorf("offered files git sees: %v", got)
		}
		put(t, "out/\n", ignore)
		os.Remove(filepath.Join(out, builderMarker))
		if got := oldBuilderVersions(cfg); len(got) != 0 {
			t.Errorf("offered without the marker: %v", got)
		}
	})
	t.Run("dist with installers is not safe", func(t *testing.T) {
		cfg, out := setup(t)
		dist := filepath.Join(filepath.Dir(out), "dist")
		put(t, "dist/\n", filepath.Dir(out), ".gitignore")
		putBig(t, dist, "bundle.js")
		if why := userFilesIn(cfg, dist); why != "" {
			t.Fatalf("plain dist: %s", why)
		}
		put(t, "", dist, "electron", builderMarker)
		if why := userFilesIn(cfg, dist); why == "" {
			t.Error("dist with installers is safe")
		}
	})
}

func TestElectronCachesByStructure(t *testing.T) {
	if _, ok := openFiles(); !ok {
		t.Skip("lsof is not available")
	}
	newHome(t)
	base := chromiumBases()[0]
	app := filepath.Join(base, "Some App")
	put(t, "", app, "Local State")
	for _, keep := range []string{"IndexedDB", "Local Storage", "Cookies"} {
		putBig(t, app, keep, "data")
	}
	httpCache := filepath.Dir(putBig(t, app, "Cache", "Cache_Data", "f_000001"))
	put(t, "mine", app, "Cache", "drafts.json")
	partition := filepath.Join(app, "Partitions", "main", "Code Cache")
	putBig(t, partition, "js", "x")
	putBig(t, app, "GPUCache", "my-own-file") // not what Chromium writes

	browser := filepath.Join(base, "Vendor", "Browser")
	put(t, "", browser, "Local State")
	put(t, "{}", browser, "Profile 1", "Preferences")
	worker := filepath.Join(browser, "Profile 1", "Service Worker", "CacheStorage")
	putBig(t, worker, "x")

	putBig(t, base, "Not Chromium", "Cache", "Cache_Data", "x")

	scan := func() map[string]model.CleanupItem { return offered(t, ScanElectronCaches(model.Settings{}).Items) }
	got := scan()
	want(t, got, httpCache, partition, worker)
	for _, it := range got {
		if it.Safety != model.SafetySafe {
			t.Errorf("%s: %s with the app closed", it.Name, it.Safety)
		}
		if why := NotSafeNow(model.Settings{}, it); why != "" {
			t.Errorf("%s: %s", it.Name, why)
		}
	}

	// The app opens, and it uses a file outside the cache.
	f, err := os.Open(filepath.Join(app, "Local Storage", "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if NotSafeNow(model.Settings{}, got[partition]) == "" {
		t.Error("the cache of an open app is still safe")
	}
	if why := NotSafeNow(model.Settings{}, got[worker]); why != "" {
		t.Errorf("another app was affected: %s", why)
	}
	got = scan()
	if got[httpCache].Safety != model.SafetyReview || got[partition].Safety != model.SafetyReview || got[worker].Safety != model.SafetySafe {
		t.Errorf("wrong classification with one app open: %+v", got)
	}
	if _, why := ReviewNow(model.Settings{}, got[partition]); why == "" {
		t.Error("an open app's cache can be removed from Review")
	}
}

func TestDependenciesInAgentFolders(t *testing.T) {
	home := newHome(t)
	repo := filepath.Join(home, "elsewhere", "repo")
	put(t, "{}", repo, "package.json")
	put(t, "node_modules\n", repo, ".gitignore")
	gitRun(t, home, "init", "-q", repo)
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "init")
	deps := func(name string) string {
		wt := filepath.Join(home, "orca", "workspaces", "repo", name)
		gitRun(t, repo, "worktree", "add", "-q", "-b", name, wt)
		putBig(t, wt, "apps", "web", "node_modules", "x.js")
		ageTree(t, wt, 30)
		return filepath.Join(wt, "apps", "web", "node_modules")
	}
	idle, _ := deps("idle"), deps("active") // git just wrote the metadata of both
	ageTree(t, filepath.Join(repo, ".git", "worktrees", "idle"), 30)
	project := filepath.Join(home, ".t3", "projects", "demo")
	putBig(t, project, "node_modules", "x.js")
	ageTree(t, project, 30)

	cfg := model.Settings{}
	got := offered(t, ScanNodeModules(cfg).Items)
	want(t, got, idle, filepath.Join(project, "node_modules"))
	if why := NotSafeNow(cfg, got[idle]); why != "" {
		t.Errorf("idle: %s", why)
	}
	put(t, "x", filepath.Dir(idle), "..", "..", "new.txt") // the agent is back, in another folder
	if NotSafeNow(cfg, got[idle]) == "" {
		t.Error("still safe after the agent came back")
	}

	paths := offered(t, ScanWorktrees(cfg).Items)
	for _, name := range []string{"idle", "active"} {
		if _, ok := paths[filepath.Join(home, "orca", "workspaces", "repo", name)]; !ok {
			t.Errorf("Orca worktree %s not found", name)
		}
	}
}

func TestTotalsCountSharedSpaceOnce(t *testing.T) {
	item := func(path string, size int64, safety model.SafetyLevel) model.CleanupItem {
		return model.CleanupItem{ID: path, Path: path, SizeBytes: size, Safety: safety, Action: model.ActionTrashPath}
	}
	const safe, review = model.SafetySafe, model.SafetyReview
	report := func(items ...model.CleanupItem) model.CategoryReport {
		return FinalizeCategory(model.CategoryReport{Items: items})
	}
	reports := dropCovered([]model.CategoryReport{
		report(item("/w/dirty", 100, review), item("/w/clean", 50, safe)),
		report(item("/w/dirty/node_modules", 70, safe), item("/w/clean/node_modules", 30, safe), item("/w/dirty-2/node_modules", 5, safe)),
		report(item("/d/a.dmg", 9, review)),
		report(item("/d/a.dmg", 9, review)),
		report(model.CleanupItem{ID: "docker", SizeBytes: 1, Safety: review}),
	})
	if reports[1].ItemCount != 2 || reports[1].SafeBytes != 75 {
		t.Errorf("the clean worktree already takes its node_modules: %+v", reports[1])
	}
	gotSafe, gotReview := totalsOnce(reports)
	if gotSafe != 50+70+5 || gotReview != 30+9+1 {
		t.Errorf("safe %d, review %d", gotSafe, gotReview)
	}
}
