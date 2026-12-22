package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/apps"
	"github.com/abnersiqueira/take4prune/core/internal/cleaner"
	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
)

func requireMac(command string) {
	if runtime.GOOS != "darwin" {
		fail(fmt.Errorf("%s: only available on macOS", command))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func cmdApps(args []string) {
	fs := flag.NewFlagSet("apps", flag.ExitOnError)
	app := fs.String("app", "", "Show what belongs to the app at this path")
	data := fs.Bool("data", false, "With --app, show what its data is made of")
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)
	requireMac("apps")
	cfg := config.Load()

	if *data {
		if *app == "" {
			fail(errors.New("--data needs --app"))
		}
		view, err := apps.InspectData(apps.DefaultRoots(), cfg, *app, time.Now())
		if err != nil {
			fail(err)
		}
		showData(view, *asJSON)
		return
	}

	if *app != "" {
		plan, err := apps.Inspect(apps.DefaultRoots(), cfg, *app)
		if err != nil {
			fail(err)
		}
		showPlan(plan, *asJSON)
		return
	}

	list, pending := apps.List(apps.DefaultRoots(), cfg), apps.LoadPending(cfg)
	if *asJSON {
		printJSON(map[string]any{"apps": list, "pending": pending})
		return
	}
	for _, a := range list {
		fmt.Printf("  %10s  %s\n", formatBytes(a.SizeBytes), a.Path)
	}
	if len(pending) > 0 {
		fmt.Println("\nStill waiting to be removed:")
		printItems(pending)
	}
}

func cmdLeftovers(args []string) {
	fs := flag.NewFlagSet("leftovers", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)
	requireMac("leftovers")
	showPlan(apps.Leftovers(apps.DefaultRoots(), config.Load(), time.Now()), *asJSON)
}

func showPlan(plan apps.Plan, asJSON bool) {
	if err := apps.SavePlan(plan); err != nil {
		fail(err)
	}
	if asJSON {
		printJSON(plan)
		return
	}
	printItems(plan.Items)
}

func showData(view apps.DataView, asJSON bool) {
	if err := apps.SaveData(view); err != nil {
		fail(err)
	}
	if asJSON {
		printJSON(view)
		return
	}
	for _, row := range view.Rows {
		size := formatBytes(row.SizeBytes)
		if row.Unreadable {
			size = "no access"
		}
		note := row.Warning
		if row.ByName {
			note = "(matched by name) " + note
		}
		fmt.Printf("  %-20s %-8s %10s  %s  %s\n", row.ID, row.Kind, size, row.Name, note)
	}
	fmt.Printf("  %-20s %-8s %10s\n", "", "other", formatBytes(view.OtherBytes))
}

func printItems(items []apps.Item) {
	for _, it := range items {
		mark := " "
		if it.Selected {
			mark = "x"
		}
		fmt.Printf("  [%s] %-20s %-8s %10s  %s  %s\n", mark, it.ID, it.Match, formatBytes(it.SizeBytes), it.Path, it.Warning)
	}
}

func cmdUninstall(args []string) {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	idsFlag := fs.String("ids", "", "Comma-separated item IDs from the last apps --app or leftovers")
	dryRun := fs.Bool("dry-run", false, "Preview without removing anything")
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)
	requireMac("uninstall")

	ids := strings.FieldsFunc(*idsFlag, func(c rune) bool { return c == ',' || c == ' ' })
	if len(ids) == 0 {
		fail(errors.New("Error: pass --ids <id1,id2>"))
	}
	cfg := config.Load()
	plan, pending := apps.LoadPlan(), apps.LoadPending(cfg)

	if !*dryRun && plan.App != nil {
		// If this process dies after the app is gone, its data can still be found.
		// While the app is installed, LoadPending skips these.
		waiting := slices.Clone(pending)
		for _, it := range plan.Items {
			if it.Match != apps.MatchApp && slices.Contains(ids, it.ID) {
				it.AppPath = plan.App.Path
				waiting = append(waiting, it)
			}
		}
		if err := apps.SavePending(waiting); err != nil {
			fail(err)
		}
	}
	res, waiting, err := apps.Uninstall(apps.DefaultRoots(), cfg, apps.MacSystem(cfg), plan, pending, ids, *dryRun)
	if !*dryRun {
		if saveErr := apps.SavePending(waiting); saveErr != nil {
			fmt.Fprintln(os.Stderr, saveErr)
		}
	}
	report(cfg, res, err, *asJSON)
}

func cmdData(args []string) {
	fs := flag.NewFlagSet("data", flag.ExitOnError)
	ids := fs.String("ids", "", "Comma-separated row IDs from the last apps --app --data. id@90 only takes media older than 90 days")
	seen := fs.String("seen", "", "taken_at of the rows on screen. Refuses when they were listed again since")
	dryRun := fs.Bool("dry-run", false, "Preview without removing anything")
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)
	requireMac("data")

	picks, err := apps.ParsePicks(*ids)
	if err != nil {
		fail(err)
	}
	cfg, view := config.Load(), apps.LoadData()
	// Another window or the CLI may have replaced what this screen shows with newer files.
	if *seen != "" && *seen != view.TakenAt.Format(time.RFC3339Nano) {
		report(cfg, model.CleanResult{}, apps.ErrStalePlan, *asJSON)
	}
	res, err := apps.RemoveData(apps.DefaultRoots(), cfg, apps.MacSystem(cfg), view, picks, time.Now(), *dryRun)
	report(cfg, res, err, *asJSON)
}

// report ends a removal: it writes the history and tells the user what happened.
func report(cfg model.Settings, res model.CleanResult, err error, asJSON bool) {
	if errors.Is(err, apps.ErrStalePlan) {
		err = errors.New(cfg.Tr("A lista mudou. Abra o app de novo.", "The list changed. Open the app again."))
	}
	if err != nil {
		fail(err)
	}
	if !res.DryRun && len(res.Outcomes) > 0 {
		cleaner.AppendAuditLog(res)
	}

	if asJSON {
		printJSON(res)
		return
	}
	for _, o := range res.Outcomes {
		status := "OK"
		if !o.Success {
			status = "ERR: " + o.Error
		}
		fmt.Printf("  - %-36s %10s  %s\n", o.Name, formatBytes(o.TrashedBytes+o.ReclaimedBytes), status)
	}
	if cfg.UseTrash && !res.DryRun && res.CleanedCount > 0 {
		fmt.Println(cfg.Tr("Esvazie a Lixeira para liberar o espaço.", "Empty the Trash to free the space."))
	}
}
