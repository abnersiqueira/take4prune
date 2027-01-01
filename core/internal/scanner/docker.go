package scanner

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

type dockerDFEntry struct {
	Type        string `json:"Type"`
	TotalCount  string `json:"TotalCount"`
	Active      string `json:"Active"`
	Size        string `json:"Size"`
	Reclaimable string `json:"Reclaimable"`
}

// ScanDocker inspects Docker build cache, unused images, stopped containers, and unused volumes.
func ScanDocker(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:    model.CatDocker,
		Title: "Docker",
		Description: cfg.Tr(
			"Cache de build, imagens sem uso, containers parados, volumes soltos e VMs paradas do Colima.",
			"Build cache, unused images, stopped containers, dangling volumes, and stopped Colima VMs."),
		Icon:      "shippingbox",
		Order:     5,
		Available: CommandExists("docker"),
	}

	cat.Items = colimaItems(cfg)
	if !cat.Available {
		cat.Note = "Docker CLI not found"
		return cat
	}

	// Docker may take more than 10 seconds to measure everything the first time.
	out, err := RunCommand(30*time.Second, "", "docker", "system", "df", "--format", "{{json .}}")
	if err != nil {
		cat.Note = "Docker daemon is not running"
		return cat
	}

	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry dockerDFEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		reclaimable := ParseHumanSize(entry.Reclaimable)
		if reclaimable < MinReportSizeBytes {
			continue
		}

		switch strings.ToLower(entry.Type) {
		case "build cache":
			keepArg := fmt.Sprintf("--keep-storage=%dgb", cfg.BuildxKeepGB)
			cmd := []string{"docker", "builder", "prune", "-af"}
			recreation := "The next Docker build recreates cached layers."
			if cfg.BuildxKeepGB > 0 {
				cmd = []string{"docker", "builder", "prune", "-af", keepArg}
				recreation = fmt.Sprintf("The next Docker build recreates layers (keeps up to %d GB of recent cache).", cfg.BuildxKeepGB)
			}
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatDocker, "docker:buildcache"),
				CategoryID: model.CatDocker,
				Name:       "Docker build cache",
				Subtitle:   fmt.Sprintf("%s total · %s active", entry.TotalCount, entry.Active),
				SizeBytes:  reclaimable,
				Safety:     model.SafetySafe,
				Action:     model.ActionCommand,
				Command:    cmd,
				Reason:     "Unused BuildKit / buildx layer cache.",
				Recreation: recreation,
			})
		case "images":
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatDocker, "docker:images"),
				CategoryID: model.CatDocker,
				Name:       "Unused Docker images",
				Subtitle:   fmt.Sprintf("%s total · %s active", entry.TotalCount, entry.Active),
				SizeBytes:  reclaimable,
				Safety:     model.SafetyReview,
				Action:     model.ActionCommand,
				Command:    []string{"docker", "image", "prune", "-af"},
				Reason:     "Images not referenced by any container.",
				Recreation: "Images are pulled or rebuilt again when needed.",
			})
		case "containers":
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatDocker, "docker:containers"),
				CategoryID: model.CatDocker,
				Name:       "Stopped Docker containers",
				Subtitle:   fmt.Sprintf("%s total · %s running", entry.TotalCount, entry.Active),
				SizeBytes:  reclaimable,
				Safety:     model.SafetyReview,
				Action:     model.ActionCommand,
				Command:    []string{"docker", "container", "prune", "-f"},
				Reason:     "Stopped container writable layers.",
				Recreation: cfg.Tr(
					"Arquivos criados dentro de um container parado são apagados de vez; confira antes.",
					"Files created inside a stopped container are deleted for good; check them first."),
			})
		case "local volumes":
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:         MakeItemID(model.CatDocker, "docker:volumes"),
				CategoryID: model.CatDocker,
				Name:       "Unused Docker volumes",
				Subtitle:   fmt.Sprintf("%s total · %s active", entry.TotalCount, entry.Active),
				SizeBytes:  reclaimable,
				Safety:     model.SafetyReview,
				Action:     model.ActionCommand,
				Command:    []string{"docker", "volume", "prune", "-f"},
				Reason:     "Volumes not attached to any container — may hold database state.",
				Recreation: "Deleted volumes cannot be restored; verify no needed DB data lives here.",
			})
		}
	}

	return cat
}
