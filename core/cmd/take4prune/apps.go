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

	"github.com/take4/take4prune/internal/apps"
	"github.com/take4/take4prune/internal/cleaner"
	"github.com/take4/take4prune/internal/config"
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
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)
	requireMac("apps")
	cfg := config.Load()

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
	if errors.Is(err, apps.ErrStalePlan) {
		err = errors.New(cfg.Tr("A lista mudou. Abra o app de novo.", "The list changed. Open the app again."))
	}
	if err != nil {
		fail(err)
	}
	if !*dryRun && len(res.Outcomes) > 0 {
		cleaner.AppendAuditLog(res)
	}

	if *asJSON {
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
	if cfg.UseTrash && !*dryRun && res.CleanedCount > 0 {
		fmt.Println(cfg.Tr("Esvazie a Lixeira para liberar o espaço.", "Empty the Trash to free the space."))
	}
}
