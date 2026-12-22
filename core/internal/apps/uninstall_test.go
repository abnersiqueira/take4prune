package apps

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// fakeMac records what Uninstall asks for and moves files into a folder that plays the Trash.
type fakeMac struct {
	t       *testing.T
	trash   string
	calls   []string // base names, in order; agents are prefixed with "bootout "
	fail    string   // base name that cannot be moved
	cancel  string   // base name whose password is cancelled
	running func() bool
}

func newFakeMac(t *testing.T) *fakeMac {
	return &fakeMac{t: t, trash: t.TempDir(), running: func() bool { return false }}
}

func (f *fakeMac) system() System {
	return System{
		Running: func(string) bool { return f.running() },
		Bootout: func(plist string) error {
			f.calls = append(f.calls, "bootout "+filepath.Base(plist))
			return nil
		},
		Trash: func(path string) (string, error) {
			base := filepath.Base(path)
			f.calls = append(f.calls, base)
			switch base {
			case f.fail:
				return "", errors.New("falhou")
			case f.cancel:
				return "", nil
			}
			dest := filepath.Join(f.trash, base)
			return dest, os.Rename(path, dest)
		},
		EraseAsAdmin: func(path string) error {
			f.calls = append(f.calls, "admin "+filepath.Base(path))
			if f.cancel != "" {
				return errors.New("cancelled")
			}
			return errors.Join(os.Chmod(path, 0o755), os.RemoveAll(path))
		},
	}
}

// orca is an app with exact data in two folders.
type orca struct {
	r               Roots
	app, data, pref string
	plan            Plan
}

func newOrca(t *testing.T) orca {
	t.Helper()
	r := newRoots(t)
	o := orca{r: r, app: addApp(t, r, "Orca", "com.x.orca")}
	put(t, filepath.Join(o.app, "bin"), strings.Repeat("x", 1000))
	o.data = filepath.Join(r.Library, "Application Support/com.x.orca")
	put(t, filepath.Join(o.data, "a.db"), strings.Repeat("x", 500))
	o.pref = put(t, filepath.Join(r.Library, "Preferences/com.x.orca.plist"), "x")
	o.reload(t)
	return o
}

func (o *orca) reload(t *testing.T) {
	t.Helper()
	plan, err := Inspect(o.r, en, o.app)
	if err != nil {
		t.Fatal(err)
	}
	o.plan = plan
}

func ids(items []Item, paths ...string) []string {
	var out []string
	for _, it := range items {
		if len(paths) == 0 && it.Selected || slices.Contains(paths, it.Path) {
			out = append(out, it.ID)
		}
	}
	return out
}

func TestUninstallMovesAppBeforeData(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)

	res, pending, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if err != nil || len(pending) != 0 || res.CleanedCount != 3 || res.FailedCount != 0 {
		t.Fatalf("err=%v pending=%v res=%+v", err, pending, res)
	}
	if want := []string{"Orca.app", "com.x.orca", "com.x.orca.plist"}; !slices.Equal(mac.calls, want) {
		t.Fatalf("order %v, want %v", mac.calls, want)
	}
	if exists(o.app) || exists(o.data) || exists(o.pref) {
		t.Fatal("something stayed behind")
	}
}

func TestUninstallCountsTrashedNotReclaimed(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)

	res, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items, o.app), false)

	if err != nil || len(res.Outcomes) != 1 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	out := res.Outcomes[0]
	if res.ReclaimedBytes != 0 || out.ReclaimedBytes != 0 || out.TrashedBytes < 1000 {
		t.Fatalf("the space is only free after emptying the Trash: %+v", out)
	}
	if out.TrashedTo != filepath.Join(mac.trash, "Orca.app") || out.Action != "uninstall" || !out.Success {
		t.Fatalf("outcome: %+v", out)
	}
}

func TestDirectUninstallFreesTheSpaceAtOnce(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)

	res, pending, err := Uninstall(o.r, direct, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if err != nil || len(pending) != 0 || res.CleanedCount != 3 || exists(o.app) || exists(o.data) || exists(o.pref) {
		t.Fatalf("err=%v pending=%v res=%+v", err, pending, res)
	}
	if len(mac.calls) != 0 {
		t.Fatalf("neither Finder nor the password is needed: %v", mac.calls)
	}
	if out := res.Outcomes[0]; res.ReclaimedBytes < 1500 || out.ReclaimedBytes < 1000 || out.TrashedBytes != 0 || out.TrashedTo != "" {
		t.Fatalf("res=%+v", res)
	}
}

// Part of the app belongs to someone else: root deletes all of it or, without the password, none of it.
func TestDirectUninstallAsksForThePasswordBeforeDeletingAnything(t *testing.T) {
	for _, cancel := range []string{"", "yes"} {
		o, mac := newOrca(t), newFakeMac(t)
		mac.cancel = cancel
		if err := os.Chmod(o.app, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(o.app, 0o755) })

		res, _, err := Uninstall(o.r, direct, mac.system(), o.plan, nil, ids(o.plan.Items), false)

		if err != nil || !slices.Equal(mac.calls, []string{"admin Orca.app"}) {
			t.Fatalf("err=%v calls=%v", err, mac.calls)
		}
		if cancel == "" && (res.CleanedCount != 3 || exists(o.data)) {
			t.Errorf("with the password: %+v", res)
		}
		if cancel != "" && (len(res.Outcomes) != 1 || res.ReclaimedBytes != 0 || !exists(filepath.Join(o.app, "bin")) || !exists(o.data)) {
			t.Errorf("without the password: %+v", res)
		}
	}
}

func TestDirectFailureOfDataBecomesPending(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	if err := os.Chmod(o.data, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(o.data, 0o755) })

	res, pending, err := Uninstall(o.r, direct, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if err != nil || len(pending) != 1 || pending[0].Path != o.data || len(mac.calls) != 0 {
		t.Fatalf("err=%v pending=%+v calls=%v", err, pending, mac.calls)
	}
	if out := res.Outcomes[1]; out.Success || out.ReclaimedBytes != 0 || !strings.Contains(out.Error, "Full Disk Access") {
		t.Fatalf("outcome: %+v", out)
	}
}

// The script runs as root, so run its shell part here, as the user, against the paths it must refuse.
func TestAdminScriptStaysInTheAppFolder(t *testing.T) {
	r := newRoots(t)
	script := strings.Replace(adminScript, " with prompt reason with administrator privileges", "", 1)
	if script == adminScript {
		t.Fatal("the script changed")
	}
	odd := addApp(t, r, `É "o" $(x) 'app'`, "com.x.odd")
	keep := addApp(t, r, "Keep", "com.x.keep")
	args, err := adminArgs(en, odd)
	if err != nil {
		t.Fatal(err)
	}
	args[1] = script
	run(t, "/usr/bin/osascript", args...)
	if exists(odd) || !exists(keep) {
		t.Fatal("only the chosen app should be gone")
	}

	sub := filepath.Join(r.Apps[0], "Sub")
	args, err = adminArgs(en, addBundle(t, filepath.Join(sub, "Keep.app"), "com.x.sub"))
	if err != nil {
		t.Fatal(err)
	}
	args[1] = script
	if err := errors.Join(os.Rename(sub, sub+"2"), os.Symlink(r.Apps[0], sub)); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("/usr/bin/osascript", args...).Run(); err == nil || !exists(keep) {
		t.Fatalf("followed a folder swapped for a link: %v", err)
	}
}

func TestAppFailureKeepsData(t *testing.T) {
	for _, how := range []string{"error", "cancelled password"} {
		t.Run(how, func(t *testing.T) {
			o, mac := newOrca(t), newFakeMac(t)
			if how == "error" {
				mac.fail = "Orca.app"
			} else {
				mac.cancel = "Orca.app"
			}

			res, pending, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)

			if err != nil || len(res.Outcomes) != 1 || res.FailedCount != 1 || res.Outcomes[0].Error == "" {
				t.Fatalf("err=%v res=%+v", err, res)
			}
			if len(pending) != 0 || !exists(o.data) || !exists(o.pref) {
				t.Fatal("the data must stay with the app")
			}
		})
	}
}

func TestDataFailureContinuesAndBecomesPending(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	mac.fail = "com.x.orca"

	res, pending, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if err != nil || res.CleanedCount != 2 || res.FailedCount != 1 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if len(pending) != 1 || pending[0].Path != o.data || pending[0].AppPath != o.app {
		t.Fatalf("pending: %+v", pending)
	}
	if exists(o.pref) {
		t.Fatal("the other item should still be moved")
	}

	// The app is gone from the list, so the pending item is the only way back to its data.
	mac.fail = ""
	res, still, err := Uninstall(o.r, en, mac.system(), Plan{}, pending, ids(pending, o.data), false)
	if err != nil || res.CleanedCount != 1 || len(still) != 0 || exists(o.data) {
		t.Fatalf("retry: err=%v res=%+v still=%v", err, res, still)
	}
}

// Right after an uninstall the saved plan still lists the item that is now pending.
func TestFailedRetryDoesNotDuplicatePending(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	mac.fail = "com.x.orca"
	_, pending, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)
	if err != nil {
		t.Fatal(err)
	}

	_, pending, err = Uninstall(o.r, en, mac.system(), o.plan, pending, ids(pending, o.data), false)

	if err != nil || len(pending) != 1 {
		t.Fatalf("err=%v, want one pending item, got %+v", err, pending)
	}
}

// Finder may finish after we stopped waiting, for example while the password dialog was open.
func TestDataIsPendingWhenTheAppLeavesDespiteAnError(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	sys := mac.system()
	sys.Trash = func(path string) (string, error) { return "", errors.Join(os.RemoveAll(path), errors.New("timeout")) }

	res, pending, err := Uninstall(o.r, en, sys, o.plan, nil, ids(o.plan.Items), false)

	if err != nil || len(res.Outcomes) != 1 || len(pending) != 2 || !exists(o.data) {
		t.Fatalf("err=%v res=%+v pending=%+v", err, res, pending)
	}
	if pending[0].AppPath != o.app {
		t.Fatalf("pending without its app: %+v", pending[0])
	}
}

// A menu bar app has no locale, and there ps escapes accents.
func TestRunningFindsAppsWithAccentsWithoutALocale(t *testing.T) {
	r := newRoots(t)
	for _, name := range []string{"LANG", "LC_ALL", "LC_CTYPE"} {
		t.Setenv(name, "")
	}
	app := addApp(t, r, "Café Ação", "com.x.cafe")
	exe := filepath.Join(app, "Contents", "MacOS", "x")
	mkdir(t, filepath.Dir(exe))
	run(t, "cp", "/bin/sleep", exe)
	run(t, "codesign", "--force", "--sign", "-", exe)
	running := MacSystem(en).Running
	if running(app) {
		t.Fatal("nothing is open yet")
	}
	cmd := exec.Command(exe, "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	if !running(app) {
		t.Fatal("the open app was not found")
	}
}

func TestDataFailureWithTheAppInstalledIsNotPending(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	mac.fail = "com.x.orca"

	_, pending, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items, o.data), false)

	if err != nil || len(pending) != 0 {
		t.Fatalf("err=%v pending=%v", err, pending)
	}
}

func TestRunningAppBlocksEverything(t *testing.T) {
	for _, what := range []string{"app and data", "only data"} {
		t.Run(what, func(t *testing.T) {
			o, mac := newOrca(t), newFakeMac(t)
			mac.running = func() bool { return true }
			selected := ids(o.plan.Items)
			if what == "only data" {
				selected = ids(o.plan.Items, o.data)
			}

			_, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, selected, false)

			if err == nil || err.Error() != "Orca is still open. Quit it and try again." || len(mac.calls) != 0 {
				t.Fatalf("err=%v calls=%v", err, mac.calls)
			}
		})
	}
}

func TestWaitsForHelperProcessesToExit(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	checks := 0
	mac.running = func() bool { checks++; return checks < 3 }

	res, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if err != nil || res.CleanedCount != 3 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
}

func TestAgentIsUnloadedBeforeMoving(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	agent := put(t, filepath.Join(o.r.Library, "LaunchAgents/com.x.orca.plist"), plist(key("Program", o.app+"/x")))
	o.reload(t)
	// The agent keeps the app's process alive until it is unloaded.
	mac.running = func() bool { return !slices.Contains(mac.calls, "bootout com.x.orca.plist") }

	res, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items, o.app, agent), false)

	if err != nil || res.CleanedCount != 2 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if mac.calls[0] != "bootout com.x.orca.plist" || slices.Index(mac.calls, "com.x.orca.plist") < 1 {
		t.Fatalf("calls: %v", mac.calls)
	}
}

func TestStaleSelectionRemovesNothing(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)

	_, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, append(ids(o.plan.Items), "app_desconhecido"), false)

	if !errors.Is(err, ErrStalePlan) || len(mac.calls) != 0 {
		t.Fatalf("err=%v calls=%v", err, mac.calls)
	}
}

func TestReplacedAppIsRefused(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	addApp(t, o.r, "Orca", "com.outro.app")

	_, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), false)

	if !errors.Is(err, ErrStalePlan) || len(mac.calls) != 0 {
		t.Fatalf("err=%v calls=%v", err, mac.calls)
	}
}

// Whatever changed after the plan was shown keeps the item in place.
func TestChangesAfterInspectAreRefused(t *testing.T) {
	cases := map[string]func(t *testing.T, o orca, cfg *model.Settings){
		"git":      func(t *testing.T, o orca, _ *model.Settings) { mkdir(t, filepath.Join(o.data, "ws", ".git")) },
		"excluded": func(_ *testing.T, o orca, cfg *model.Settings) { cfg.ExcludePaths = []string{o.data} },
		"link": func(t *testing.T, o orca, _ *model.Settings) {
			if err := os.Rename(o.data, o.data+"2"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(o.data+"2", o.data); err != nil {
				t.Fatal(err)
			}
		},
		// Finder deletes for good, instead of trashing, inside folders the user cannot write to.
		"read-only parent": func(t *testing.T, o orca, _ *model.Settings) {
			dir := filepath.Dir(o.data)
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			o, mac, cfg := newOrca(t), newFakeMac(t), en
			change(t, o, &cfg)

			res, _, err := Uninstall(o.r, cfg, mac.system(), o.plan, nil, ids(o.plan.Items, o.data), false)

			if err != nil || res.FailedCount != 1 || res.Outcomes[0].Error == "" || len(mac.calls) != 0 {
				t.Fatalf("err=%v res=%+v calls=%v", err, res, mac.calls)
			}
		})
	}
}

func TestVanishedItemCountsAsRemoved(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	if err := os.RemoveAll(o.data); err != nil {
		t.Fatal(err)
	}

	res, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items, o.data), false)

	if err != nil || res.CleanedCount != 1 || res.Outcomes[0].TrashedBytes != 0 || len(mac.calls) != 0 {
		t.Fatalf("err=%v res=%+v calls=%v", err, res, mac.calls)
	}
}

func TestItemThatVanishesWithoutReachingTheTrashIsAFailure(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)
	sys := mac.system()
	sys.Trash = func(path string) (string, error) { return "", os.RemoveAll(path) }

	res, _, err := Uninstall(o.r, en, sys, o.plan, nil, ids(o.plan.Items, o.data), false)

	if err != nil || res.FailedCount != 1 || res.Outcomes[0].Error != "It is gone, but not in the Trash." {
		t.Fatalf("err=%v res=%+v", err, res)
	}
}

func TestDryRunMovesNothing(t *testing.T) {
	o, mac := newOrca(t), newFakeMac(t)

	res, _, err := Uninstall(o.r, en, mac.system(), o.plan, nil, ids(o.plan.Items), true)

	if err != nil || !res.DryRun || res.CleanedCount != 3 || len(mac.calls) != 0 || !exists(o.app) {
		t.Fatalf("err=%v res=%+v calls=%v", err, res, mac.calls)
	}
}

func TestValidateRefusesPathsOutsideTheRules(t *testing.T) {
	r := newRoots(t)
	lib, app := r.Library, r.Apps[0]
	refused := []Item{
		{Path: app, Match: MatchApp},
		{Path: app + "/x.txt", Match: MatchApp},
		{Path: app + "/A/B/C.app", Match: MatchApp},
		{Path: app + "/A.app/B.app", Match: MatchApp},
		{Path: app + "/../home/Library/Caches/x", Match: MatchExact},
		{Path: lib, Match: MatchExact},
		{Path: lib + "/Application Support", Match: MatchExact},
		{Path: lib + "/Mail/x", Match: MatchExact},
		{Path: lib + "/Caches/a/b", Match: MatchName},
		{Path: lib + "/Application Support/Google/Chrome", Match: MatchExact},
		{Path: r.Home + "/orca", Match: MatchInfo},
		{Path: lib + "/Caches/com.x.orca", Match: MatchInfo},
		{Path: r.SysLibrary + "/LaunchDaemons/x.plist", Match: MatchService},
		{Path: r.SysLibrary + "/LaunchDaemons/x.plist", Match: MatchExact},
		{Path: "", Match: MatchExact},
	}
	for _, it := range refused {
		if validate(r, it) == nil {
			t.Errorf("%s (%s): should be refused", it.Path, it.Match)
		}
	}
	accepted := []Item{
		{Path: app + "/Sub/B.app", Match: MatchApp},
		{Path: lib + "/Caches/com.x.orca", Match: MatchExact},
		{Path: lib + "/Application Support/Google/Chrome", Match: MatchName},
		{Path: lib + "/Containers/com.x", Match: MatchLeftover},
	}
	for _, it := range accepted {
		mkdir(t, filepath.Dir(it.Path))
		if err := validate(r, it); err != nil {
			t.Errorf("%s (%s): %v", it.Path, it.Match, err)
		}
	}
}

func TestValidateRefusesLinkedParent(t *testing.T) {
	r := newRoots(t)
	outside := t.TempDir()
	mkdir(t, filepath.Join(r.Library, "Application Support"))
	if err := os.Symlink(outside, filepath.Join(r.Library, "Application Support", "Google")); err != nil {
		t.Fatal(err)
	}
	if validate(r, Item{Path: filepath.Join(r.Library, "Application Support/Google/Chrome"), Match: MatchName}) == nil {
		t.Fatal("a linked vendor folder leads outside the Library")
	}
}

func TestFinderCommandPassesPathAsArgument(t *testing.T) {
	path := `/a/T3 "Ação" (Beta).app`
	args := finderArgs(path)
	if args[len(args)-1] != path {
		t.Fatalf("last argument: %q", args[len(args)-1])
	}
	for _, a := range args[:len(args)-1] {
		if strings.Contains(a, "T3") {
			t.Fatalf("the path must not be part of the script: %q", a)
		}
	}
}

// Finder answers -5000 for other apps' containers. With Full Disk Access this process can move them.
func TestTrashWithoutFinderPermission(t *testing.T) {
	path := put(t, filepath.Join(t.TempDir(), "dados"), "x")
	denied := func(string) (string, error) {
		return finderResult(en, "", errors.New("exit status 1: execution error: Finder got an error (-5000)"))
	}
	moved := func(string) (string, error) { return "/trash/dados", nil }
	refused := func(string) (string, error) { return "", errors.New("operation not permitted") }

	if dest, err := trash(en, path, denied, moved); dest != "/trash/dados" || err != nil {
		t.Errorf("with access: %q %v", dest, err)
	}
	if _, err := trash(en, path, denied, refused); err == nil || !strings.Contains(err.Error(), "Full Disk Access") {
		t.Errorf("without access: %v", err)
	}
	direct := func(string) (string, error) { t.Error("only for a refusal by Finder"); return "", nil }
	if dest, err := trash(en, path, func(string) (string, error) { return "", nil }, direct); dest != "" || err != nil {
		t.Errorf("cancelled password: %q %v", dest, err)
	}
}

func TestFinderResult(t *testing.T) {
	noise := "sandbox_extension_issue_file failed for /x: 1 (Operation not permitted)\n"
	if dest, err := finderResult(en, "/Users/a/.Trash/X.app/\n", nil); dest != "/Users/a/.Trash/X.app" || err != nil {
		t.Errorf("success: %q %v", dest, err)
	}
	// What a cancelled password looks like: Finder answers nothing.
	if dest, err := finderResult(en, "", errors.New("exit status 1: "+noise+"execution error: moved (-2753)")); dest != "" || err != nil {
		t.Errorf("cancelled: %q %v", dest, err)
	}
	if _, err := finderResult(en, "", errors.New("exit status 1: execution error: (-1743)")); err == nil || !strings.Contains(err.Error(), "Automation") {
		t.Errorf("not allowed: %v", err)
	}
	if _, err := finderResult(en, "", errors.New("exit status 1: "+noise+"85:132: execution error: The file is locked. (-45)")); err == nil || err.Error() != "The file is locked. (-45)" {
		t.Errorf("other: %v", err)
	}
	if _, err := finderResult(en, "", errors.New("signal: killed: ")); err == nil || err.Error() != "signal: killed:" {
		t.Errorf("without an AppleScript error: %v", err)
	}
}
