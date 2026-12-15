package solver

import (
	"strconv"

	"assign.table/internal/history"
)

var recencyWeights = [4]int64{1_000_000, 10_000, 100, 1}

// BuildCostMatrix constructs the m x m integer cost matrix for rooms (rows) and
// task slots (columns) using decaying recency weights over the latest 4 rounds.
func BuildCostMatrix(rooms []int, slots []string, hist *history.History) [][]int64 {
	m := len(rooms)
	cost := make([][]int64, m)
	for i := 0; i < m; i++ {
		cost[i] = make([]int64, m)
	}
	if m == 0 || hist == nil || len(hist.Rounds) == 0 {
		return cost
	}

	n := len(hist.Rounds)
	roomKeys := make([]string, m)
	for i, r := range rooms {
		roomKeys[i] = strconv.Itoa(r)
	}

	for lag := 1; lag <= 4 && lag <= n; lag++ {
		rec := hist.Rounds[n-lag]
		w := recencyWeights[lag-1]
		for i, rk := range roomKeys {
			prevTask, ok := rec.Assignments[rk]
			if !ok {
				continue
			}
			for j, slotTask := range slots {
				if slotTask == prevTask {
					cost[i][j] += w
				}
			}
		}
	}
	return cost
}
