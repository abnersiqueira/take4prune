package apps

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
)

func planPath() string    { return filepath.Join(config.ConfigDir(), "uninstall_plan.json") }
func pendingPath() string { return filepath.Join(config.ConfigDir(), "uninstall_pending.json") }

// SavePlan keeps what the user was shown, so Uninstall only accepts items from it.
func SavePlan(p Plan) error { return save(planPath(), p) }

func LoadPlan() Plan {
	var p Plan
	load(planPath(), &p)
	return p
}

// SavePending keeps the data that stayed behind after its app was removed.
func SavePending(items []Item) error { return save(pendingPath(), items) }

// LoadPending skips what is gone or ignored, and the data of an app that is installed again.
func LoadPending(cfg model.Settings) []Item {
	var all []Item
	load(pendingPath(), &all)
	items := []Item{}
	for _, it := range all {
		if exists(it.Path) && !exists(it.AppPath) && !ignored(cfg, it.Path) {
			items = append(items, it)
		}
	}
	return items
}

func dataPath() string { return filepath.Join(config.ConfigDir(), "app_data.json") }

// SaveData keeps the rows the user was shown, so RemoveData only accepts those.
func SaveData(v DataView) error { return save(dataPath(), v) }

func LoadData() DataView {
	var v DataView
	load(dataPath(), &v)
	return v
}

func save(path string, v any) error {
	if err := os.MkdirAll(config.ConfigDir(), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func load(path string, v any) {
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, v)
	}
}
