package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/take4/take4prune/internal/model"
	"github.com/take4/take4prune/internal/platform"
)

// ScanXcode inspects macOS Xcode caches, DerivedData, Simulator caches, Archives, and unavailable simulators.
func ScanXcode(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatXcode,
		Title:       "Xcode",
		Description: "DerivedData, Simulator caches, iOS DeviceSupport, and old Archives.",
		Icon:        "swift",
		Order:       8,
		Available:   runtime.GOOS == "darwin",
	}

	if runtime.GOOS != "darwin" {
		cat.Note = "macOS only"
		return cat
	}

	home := platform.HomeDir()
	targets := []struct {
		name       string
		subtitle   string
		path       string
		safety     model.SafetyLevel
		action     model.CleanActionType
		reason     string
		recreation string
	}{
		{
			name:       "DerivedData",
			subtitle:   "~/Library/Developer/Xcode/DerivedData",
			path:       filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData"),
			safety:     model.SafetySafe,
			action:     model.ActionDeletePath,
			reason:     "Intermediate build products and Xcode indexes.",
			recreation: "Xcode recreates DerivedData on the next build.",
		},
		{
			name:       "Simulator caches",
			subtitle:   "~/Library/Developer/CoreSimulator/Caches",
			path:       filepath.Join(home, "Library", "Developer", "CoreSimulator", "Caches"),
			safety:     model.SafetySafe,
			action:     model.ActionDeletePath,
			reason:     "Cached dyld shared caches for iOS/watchOS simulators.",
			recreation: "The simulator recreates caches on launch.",
		},
		{
			name:       "iOS DeviceSupport",
			subtitle:   "~/Library/Developer/Xcode/iOS DeviceSupport",
			path:       filepath.Join(home, "Library", "Developer", "Xcode", "iOS DeviceSupport"),
			safety:     model.SafetySafe,
			action:     model.ActionDeletePath,
			reason:     "Debug symbols copied from previously connected iOS devices.",
			recreation: "Xcode recreates symbols automatically when you connect the device.",
		},
		{
			name:       "Xcode Archives",
			subtitle:   "~/Library/Developer/Xcode/Archives",
			path:       filepath.Join(home, "Library", "Developer", "Xcode", "Archives"),
			safety:     model.SafetyReview,
			action:     model.ActionTrashPath,
			reason:     "App Store / distribution archives containing dSYM crash symbols.",
			recreation: "Stays in Trash until emptied; without them old crashes cannot be symbolicated.",
		},
	}

	for _, t := range targets {
		if IsExcluded(t.path, cfg.ExcludePaths) {
			continue
		}
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		size := DirSizeBounded(t.path, 3*time.Second)
		if size < MinReportSizeBytes {
			continue
		}
		cat.Items = append(cat.Items, model.CleanupItem{
			ID:         MakeItemID(model.CatXcode, t.path),
			CategoryID: model.CatXcode,
			Name:       t.name,
			Subtitle:   t.subtitle,
			Path:       t.path,
			SizeBytes:  size,
			Safety:     t.safety,
			Action:     t.action,
			Reason:     t.reason,
			Recreation: t.recreation,
			OSOnly:     "darwin",
		})
	}

	// Check unavailable simulators via xcrun simctl
	if CommandExists("xcrun") {
		if out, err := RunCommand(3*time.Second, "", "xcrun", "simctl", "list", "devices", "unavailable", "--json"); err == nil {
			var parsed struct {
				Devices map[string][]struct {
					UDID string `json:"udid"`
				} `json:"devices"`
			}
			if json.Unmarshal([]byte(out), &parsed) == nil {
				count := 0
				for _, list := range parsed.Devices {
					count += len(list)
				}
				if count > 0 {
					// Estimate size from CoreSimulator/Devices/<udid>
					var total int64
					devicesDir := filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices")
					for _, list := range parsed.Devices {
						for _, dev := range list {
							total += DirSizeBounded(filepath.Join(devicesDir, dev.UDID), 1*time.Second)
						}
					}
					if total == 0 {
						total = int64(count) * 50 * 1024 * 1024 // conservative estimate
					}
					cat.Items = append(cat.Items, model.CleanupItem{
						ID:         MakeItemID(model.CatXcode, "xcode:simunavailable"),
						CategoryID: model.CatXcode,
						Name:       "Unavailable simulators",
						Subtitle:   fmt.Sprintf("%d simulators for iOS versions no longer installed", count),
						SizeBytes:  total,
						Safety:     model.SafetySafe,
						Action:     model.ActionCommand,
						Command:    []string{"xcrun", "simctl", "delete", "unavailable"},
						Reason:     "Simulators whose iOS runtime is no longer installed.",
						Recreation: "You can create fresh simulators anytime in Xcode.",
						OSOnly:     "darwin",
					})
				}
			}
		}
	}

	return cat
}
