package scanner

import (
	"fmt"
	"os"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
)

// ScanTrash measures items currently sitting in the OS Trash / Recycle Bin.
// Always marked Review because emptying the Trash is permanent.
func ScanTrash(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatTrash,
		Title:       "Trash",
		Description: "Files already moved to your system Trash waiting to be permanently freed.",
		Icon:        "trash",
		Order:       12,
		Available:   true,
	}

	trashDir := platform.TrashDir()
	if trashDir == "" {
		return cat
	}
	entries, err := os.ReadDir(trashDir)
	if err != nil {
		if os.IsPermission(err) {
			cat.Note = "Grant Full Disk Access to inspect Trash"
		}
		return cat
	}
	if len(entries) == 0 {
		return cat
	}

	size := DirSizeBounded(trashDir, 3*time.Second)
	if size == 0 {
		return cat
	}

	cat.Items = append(cat.Items, model.CleanupItem{
		ID:         MakeItemID(model.CatTrash, "system:trash"),
		CategoryID: model.CatTrash,
		Name:       "System Trash",
		Subtitle:   fmt.Sprintf("%d item(s) in %s", len(entries), FriendlyPath(trashDir)),
		Path:       trashDir,
		SizeBytes:  size,
		Safety:     model.SafetyReview,
		Action:     model.ActionEmptyTrash,
		Reason:     "Files waiting in your Trash still occupy disk space.",
		Recreation: "Emptying the Trash is permanent and cannot be undone.",
	})

	return cat
}
