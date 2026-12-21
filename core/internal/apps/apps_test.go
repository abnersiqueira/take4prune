package apps

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDiscoverFindsAppsOneLevelDeep(t *testing.T) {
	r := newRoots(t)
	addApp(t, r, "Beta", "com.x.beta")
	addApp(t, r, "Sub/Alfa", "com.x.alfa")
	addApp(t, r, "A/B/Funda", "com.x.funda")

	got := Discover(r)

	if !slices.Equal(names(got), []string{"Alfa", "Beta"}) {
		t.Fatalf("got %v, want Alfa and Beta in order", names(got))
	}
	if got[0].Path != filepath.Join(r.Apps[0], "Sub", "Alfa.app") || got[0].BundleID != "com.x.alfa" {
		t.Fatalf("wrong path or identifier: %+v", got[0])
	}
	if got[0].NeedsPassword {
		t.Fatal("an app owned by the user should not need a password")
	}
}

func TestDiscoverSkipsSystemSelfAndLinks(t *testing.T) {
	r := newRoots(t)
	addApp(t, r, "Safari", "com.apple.Safari")
	addApp(t, r, "Take4Prune", "com.take4.prune")
	real := addBundle(t, filepath.Join(r.Home, "Fora.app"), "com.x.fora")
	if err := os.Symlink(real, filepath.Join(r.Apps[0], "Link.app")); err != nil {
		t.Fatal(err)
	}

	if got := Discover(r); len(got) != 0 {
		t.Fatalf("got %v, want none", names(got))
	}
}

func TestDiscoverReadsEmbeddedIdentifiers(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Alfa [Beta]", "com.x.alfa")
	addBundle(t, filepath.Join(app, "Contents", "PlugIns", "Share.appex"), "com.x.alfa.Share")

	if got := Discover(r); len(got) != 1 || !slices.Contains(got[0].ids, "com.x.alfa.share") {
		t.Fatalf("embedded identifier missing: %+v", got)
	}
}

func TestDiscoverKeepsAppWithBrokenInfoPlist(t *testing.T) {
	r := newRoots(t)
	put(t, filepath.Join(r.Apps[0], "Zeta.app", "Contents", "Info.plist"), "lixo")

	got := Discover(r)

	if len(got) != 1 || got[0].BundleID != "" || len(got[0].ids) != 0 {
		t.Fatalf("want Zeta without identifiers, got %+v", got)
	}
}

func TestDiscoverFindsCask(t *testing.T) {
	r := newRoots(t)
	app := addApp(t, r, "Alfa", "com.x.alfa")
	addApp(t, r, "Beta", "com.x.beta")
	mkdir(t, filepath.Join(r.Caskroom, "alfa", "1.0"))
	if err := os.Symlink(app, filepath.Join(r.Caskroom, "alfa", "1.0", "Alfa.app")); err != nil {
		t.Fatal(err)
	}

	got := Discover(r)

	if len(got) != 2 || got[0].Cask != "alfa" || got[1].Cask != "" {
		t.Fatalf("want the cask only on Alfa, got %+v", got)
	}
}
