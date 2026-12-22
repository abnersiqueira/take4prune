package scanner

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// ScanTMSnapshots inspects macOS Time Machine local APFS snapshots that silently hold System Data space.
func ScanTMSnapshots(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatTMSnapshots,
		Title:       "Time Machine snapshots",
		Description: "Local APFS snapshots holding hidden System Data space on macOS.",
		Icon:        "clock.badge.checkmark",
		Order:       12,
		Available:   runtime.GOOS == "darwin" && CommandExists("tmutil"),
	}

	if runtime.GOOS != "darwin" {
		cat.Note = "macOS only"
		return cat
	}
	if !cat.Available {
		return cat
	}

	out, err := RunCommand(4*time.Second, "", "tmutil", "listlocalsnapshots", "/")
	if err != nil {
		return cat
	}

	var snapshots []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "com.apple.TimeMachine.") {
			snapshots = append(snapshots, line)
		}
	}
	if len(snapshots) == 0 {
		return cat
	}

	// Each local APFS snapshot cannot be measured precisely without root/diskutil APFS delta,
	// so we present a conservative visual estimate (500 MB per snapshot) and thin up to 20 GB safely via tmutil.
	estimated := int64(len(snapshots)) * 500 * 1024 * 1024
	cat.Items = append(cat.Items, model.CleanupItem{
		ID:         MakeItemID(model.CatTMSnapshots, "tm:local_snapshots"),
		CategoryID: model.CatTMSnapshots,
		Name:       fmt.Sprintf("%d local Time Machine snapshot(s)", len(snapshots)),
		Subtitle:   fmt.Sprintf("Oldest: %s", strings.TrimPrefix(snapshots[0], "com.apple.TimeMachine.")),
		SizeBytes:  estimated,
		Safety:     model.SafetyReview,
		Action:     model.ActionCommand,
		Command:    []string{"tmutil", "thinlocalsnapshots", "/", "20000000000", "4"},
		Reason:     "Local APFS snapshots retain deleted blocks inside macOS System Data.",
		Recreation: "Uses Apple's tmutil to safely thin local snapshots; external Time Machine backups stay untouched.",
		OSOnly:     "darwin",
	})

	return cat
}
