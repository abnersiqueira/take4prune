package scanner

import (
	"fmt"
	"os"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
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
	entries, err := platform.ReadTrash()
	if err != nil {
		if os.IsPermission(err) {
			cat.Note = "Grant Full Disk Access to inspect Trash"
		} else if !os.IsNotExist(err) {
			cat.Note = "Trash could not be read: " + err.Error()
		}
		return cat
	}
	count := 0
	for _, e := range entries {
		if e.Name() != ".DS_Store" { // Finder keeps it even in an empty Trash
			count++
		}
	}
	if count == 0 {
		return cat
	}

	size := DirSizeBounded(trashDir, 3*time.Second)

	cat.Items = append(cat.Items, model.CleanupItem{
		ID:         MakeItemID(model.CatTrash, "system:trash"),
		CategoryID: model.CatTrash,
		Name:       "System Trash",
		Subtitle:   fmt.Sprintf("%d item(s) in %s", count, FriendlyPath(trashDir)),
		Path:       trashDir,
		SizeBytes:  size,
		Safety:     model.SafetyReview,
		Action:     model.ActionEmptyTrash,
		Reason:     "Files waiting in your Trash still occupy disk space.",
		Recreation: "Emptying the Trash is permanent and cannot be undone.",
	})

	return cat
}
