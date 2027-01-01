package scanner

import (
	"slices"

	"github.com/abnersiqueira/take4prune/core/internal/model"
)

// Covers reports whether removing outer also removes everything inner would.
func Covers(outer, inner model.CleanupItem) bool {
	targets := inner.Targets()
	if len(targets) == 0 || outer.Action == model.ActionGitGC {
		return false
	}
	for _, p := range targets {
		if !IsExcluded(p, outer.Targets()) {
			return false
		}
	}
	return true
}

// dropCovered removes the safe items that another safe item already includes.
func dropCovered(reports []model.CategoryReport) []model.CategoryReport {
	var safe []model.CleanupItem
	for _, r := range reports {
		for _, it := range r.Items {
			if it.Safety == model.SafetySafe {
				safe = append(safe, it)
			}
		}
	}
	for i := range reports {
		kept := slices.DeleteFunc(slices.Clone(reports[i].Items), func(it model.CleanupItem) bool {
			return it.Safety == model.SafetySafe && slices.ContainsFunc(safe, func(o model.CleanupItem) bool {
				return Covers(o, it) && !Covers(it, o)
			})
		})
		if len(kept) != len(reports[i].Items) {
			reports[i].Items = kept
			reports[i] = FinalizeCategory(reports[i])
		}
	}
	return reports
}

// totalsOnce adds up every item, counting only once the space that one item shares with another that
// contains it, such as the node_modules of a worktree that is also offered.
func totalsOnce(reports []model.CategoryReport) (safe, review int64) {
	var items []model.CleanupItem
	for _, r := range reports {
		items = append(items, r.Items...)
	}
	// Safe first: of two items for the same path, the first one counts.
	slices.SortStableFunc(items, func(a, b model.CleanupItem) int {
		return safetyOrder(a) - safetyOrder(b)
	})
	covered := func(i int, by func(model.CleanupItem) bool) bool {
		for j, o := range items {
			if i != j && by(o) && Covers(o, items[i]) && (j < i || !Covers(items[i], o)) {
				return true
			}
		}
		return false
	}
	isSafe := func(it model.CleanupItem) bool { return it.Safety == model.SafetySafe }
	for i, it := range items {
		switch {
		case isSafe(it):
			if !covered(i, isSafe) {
				safe += it.SizeBytes
			}
		case !covered(i, func(model.CleanupItem) bool { return true }):
			size := it.SizeBytes
			for j, in := range items {
				if isSafe(in) && Covers(it, in) && !covered(j, isSafe) {
					size -= in.SizeBytes // already in the safe total
				}
			}
			review += max(size, 0)
		}
	}
	return safe, review
}

func safetyOrder(it model.CleanupItem) int {
	if it.Safety == model.SafetySafe {
		return 0
	}
	return 1
}
