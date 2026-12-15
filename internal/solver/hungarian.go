package solver

import (
	"fmt"
	"math"
)

// Hungarian solves the minimum-cost linear assignment problem on a square m x m int64
// cost matrix in O(m^3) time and returns the 0-indexed column match per row, dual
// potentials (u, v), and total cost.
func Hungarian(cost [][]int64) (match []int, u, v []int64, totalCost int64) {
	m := len(cost)
	if m == 0 {
		return []int{}, []int64{}, []int64{}, 0
	}
	for i := 0; i < m; i++ {
		if len(cost[i]) != m {
			panic(fmt.Sprintf("solver.Hungarian: non-square matrix: row %d has len %d, want %d", i, len(cost[i]), m))
		}
	}

	u1 := make([]int64, m+1)
	v1 := make([]int64, m+1)
	p := make([]int, m+1)
	way := make([]int, m+1)

	for i := 1; i <= m; i++ {
		p[0] = i
		j0 := 0
		minv := make([]int64, m+1)
		for j := 1; j <= m; j++ {
			minv[j] = math.MaxInt64
		}
		used := make([]bool, m+1)

		for {
			used[j0] = true
			i0 := p[j0]
			delta := int64(math.MaxInt64)
			j1 := 0
			for j := 1; j <= m; j++ {
				if !used[j] {
					cur := cost[i0-1][j-1] - u1[i0] - v1[j]
					if cur < minv[j] {
						minv[j] = cur
						way[j] = j0
					}
					if minv[j] < delta {
						delta = minv[j]
						j1 = j
					}
				}
			}
			for j := 0; j <= m; j++ {
				if used[j] {
					u1[p[j]] += delta
					v1[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}

		for {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
			if j0 == 0 {
				break
			}
		}
	}

	match = make([]int, m)
	for j := 1; j <= m; j++ {
		match[p[j]-1] = j - 1
	}

	u = make([]int64, m)
	v = make([]int64, m)
	copy(u, u1[1:])
	copy(v, v1[1:])

	for i := 0; i < m; i++ {
		totalCost += cost[i][match[i]]
	}
	return match, u, v, totalCost
}

// VerifyOptimality enforces Gate A matrix conditions 1-5 in O(m^2) time.
func VerifyOptimality(cost [][]int64, match []int, u, v []int64, totalCost int64) error {
	m := len(cost)
	if len(match) != m || len(u) != m || len(v) != m {
		return fmt.Errorf("Gate A: 次元不一致 (m=%d, match=%d, u=%d, v=%d)", m, len(match), len(u), len(v))
	}
	if m == 0 {
		if totalCost != 0 {
			return fmt.Errorf("Gate A: m=0 に対して totalCost=%d != 0", totalCost)
		}
		return nil
	}

	seenCol := make([]bool, m)
	var sum int64
	for i := 0; i < m; i++ {
		if len(cost[i]) != m {
			return fmt.Errorf("Gate A: 正方行列ではありません (row %d len=%d, m=%d)", i, len(cost[i]), m)
		}
		col := match[i]
		if col < 0 || col >= m {
			return fmt.Errorf("Gate A: 範囲外の割当インデックス match[%d]=%d", i, col)
		}
		if seenCol[col] {
			return fmt.Errorf("Gate A: 列 %d が重複割り当てされています", col)
		}
		seenCol[col] = true

		for j := 0; j < m; j++ {
			if u[i]+v[j] > cost[i][j] {
				return fmt.Errorf("Gate A: 双対実行可能性違反 u[%d]+v[%d]=%d > cost=%d", i, j, u[i]+v[j], cost[i][j])
			}
		}
		if u[i]+v[col] != cost[i][col] {
			return fmt.Errorf("Gate A: 相補スラック条件違反 u[%d]+v[%d]=%d != cost=%d", i, col, u[i]+v[col], cost[i][col])
		}
		sum += cost[i][col]
	}
	if sum != totalCost {
		return fmt.Errorf("Gate A: 目的関数値不一致 sum=%d != totalCost=%d", sum, totalCost)
	}
	return nil
}
