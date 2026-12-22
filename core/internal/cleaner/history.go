package cleaner

import (
	"bufio"
	"encoding/json"
	"os"

	"github.com/abnersiqueira/take4prune/core/internal/config"
	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// ReadHistory aggregates past clean runs from history.jsonl (newest first, up to maxRecent).
func ReadHistory(maxRecent int) model.HistorySummary {
	summary := model.HistorySummary{
		RecentRuns: []model.CleanResult{},
	}
	if maxRecent <= 0 {
		maxRecent = 30
	}

	f, err := os.Open(config.HistoryPath())
	if err != nil {
		return summary
	}
	defer f.Close()

	var all []model.CleanResult
	sc := bufio.NewScanner(f)
	// Allow large JSON lines
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var run model.CleanResult
		if err := json.Unmarshal(line, &run); err != nil {
			continue
		}
		if run.DryRun {
			continue
		}
		summary.RunsCount++
		summary.TotalReclaimedBytes += run.ReclaimedBytes
		summary.TotalCleanedItems += run.CleanedCount
		for _, o := range run.Outcomes {
			if o.PatchPath != "" {
				summary.PatchCount++
			}
		}
		if run.Outcomes == nil {
			run.Outcomes = []model.CleanItemOutcome{}
		}
		all = append(all, run)
	}

	// Reverse so newest run comes first
	for i := len(all) - 1; i >= 0 && len(summary.RecentRuns) < maxRecent; i-- {
		summary.RecentRuns = append(summary.RecentRuns, all[i])
	}
	return summary
}
