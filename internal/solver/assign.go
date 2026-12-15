package solver

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"fmt"
	mathrand "math/rand/v2"

	"assign.table/internal/config"
	"assign.table/internal/history"
)

// AssignmentResult stores the verified room-to-task assignments and per-floor metadata.
type AssignmentResult struct {
	Seed       int64
	RoomTasks  map[int]string
	FloorPools map[int][]int
	TotalCosts map[int]int64
}

// DefaultSeed generates a non-negative 63-bit integer seed from crypto/rand.
func DefaultSeed() (int64, error) {
	var b [8]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("シード値の生成に失敗しました: %w", err)
	}
	u := binary.LittleEndian.Uint64(b[:]) & ((uint64(1) << 63) - 1)
	return int64(u), nil
}

// Solve computes fixed-role assignments and per-floor optimal task assignments,
// enforcing Gate A optimality and coverage/quota invariants before returning.
func Solve(cfg *config.ValidatedConfig, hist *history.History, seed int64) (*AssignmentResult, error) {
	if cfg == nil {
		return nil, fmt.Errorf("設定が nil です")
	}

	res := &AssignmentResult{
		Seed:       seed,
		RoomTasks:  make(map[int]string),
		FloorPools: make(map[int][]int, len(cfg.Floors)),
		TotalCosts: make(map[int]int64, len(cfg.Floors)),
	}

	for _, role := range cfg.FixedRoles {
		for _, r := range role.Rooms {
			res.RoomTasks[r] = role.Name
		}
	}

	for _, fc := range cfg.Floors {
		pool := cfg.PoolRooms(fc.Floor)
		res.FloorPools[fc.Floor] = pool
		m := len(pool)
		if m == 0 {
			res.TotalCosts[fc.Floor] = 0
			continue
		}

		slots := make([]string, 0, m)
		for _, tq := range fc.Tasks {
			for c := 0; c < tq.Count; c++ {
				slots = append(slots, tq.Name)
			}
		}
		if len(slots) != m {
			return nil, fmt.Errorf("Gate A: %d階のスロット数 (%d) がプール部屋数 (%d) と一致しません", fc.Floor, len(slots), m)
		}

		rng := mathrand.New(mathrand.NewPCG(uint64(seed), uint64(fc.Floor)^0x9e3779b97f4a7c15))
		rowPerm := rng.Perm(m)
		colPerm := rng.Perm(m)

		permRooms := make([]int, m)
		for i, p := range rowPerm {
			permRooms[i] = pool[p]
		}
		permSlots := make([]string, m)
		for j, p := range colPerm {
			permSlots[j] = slots[p]
		}

		cost := BuildCostMatrix(permRooms, permSlots, hist)
		match, u, v, totalCost := Hungarian(cost)
		if err := VerifyOptimality(cost, match, u, v, totalCost); err != nil {
			return nil, fmt.Errorf("%d階 %w", fc.Floor, err)
		}

		for i, j := range match {
			room := permRooms[i]
			task := permSlots[j]
			res.RoomTasks[room] = task
		}
		res.TotalCosts[fc.Floor] = totalCost
	}

	if err := VerifyAssignment(cfg, res); err != nil {
		return nil, err
	}
	return res, nil
}

// VerifyAssignment enforces Gate A post-unpermutation coverage and quota invariants.
func VerifyAssignment(cfg *config.ValidatedConfig, res *AssignmentResult) error {
	if cfg == nil || res == nil {
		return fmt.Errorf("Gate A: cfg または result が nil です")
	}

	excluded := make(map[int]bool, len(cfg.FacilityRooms)+len(cfg.VacantRooms))
	for _, r := range cfg.FacilityRooms {
		excluded[r] = true
	}
	for _, r := range cfg.VacantRooms {
		excluded[r] = true
	}
	for r := range excluded {
		if task, ok := res.RoomTasks[r]; ok {
			return fmt.Errorf("Gate A: 施設・空室 %d にタスク %q が割り当てられています", r, task)
		}
	}

	expectedFixed := make(map[int]string)
	for _, role := range cfg.FixedRoles {
		for _, r := range role.Rooms {
			expectedFixed[r] = role.Name
			got, ok := res.RoomTasks[r]
			if !ok {
				return fmt.Errorf("Gate A: 固定役職の部屋 %d が未割り当てです", r)
			}
			if got != role.Name {
				return fmt.Errorf("Gate A: 部屋 %d の固定役職が不正です（got=%q, want=%q）", r, got, role.Name)
			}
		}
	}

	expectedTotal := len(expectedFixed)
	for _, fc := range cfg.Floors {
		pool := cfg.PoolRooms(fc.Floor)
		expectedTotal += len(pool)

		counts := make(map[string]int, len(fc.Tasks))
		for _, r := range pool {
			task, ok := res.RoomTasks[r]
			if !ok || task == "" {
				return fmt.Errorf("Gate A: %d階の部屋 %d が未割り当てです", fc.Floor, r)
			}
			counts[task]++
		}
		for _, tq := range fc.Tasks {
			if counts[tq.Name] != tq.Count {
				return fmt.Errorf("Gate A: %d階のタスク %q の割り当て人数が不正です（got=%d, want=%d）", fc.Floor, tq.Name, counts[tq.Name], tq.Count)
			}
			delete(counts, tq.Name)
		}
		if len(counts) > 0 {
			return fmt.Errorf("Gate A: %d階に想定外のタスクが割り当てられています: %v", fc.Floor, counts)
		}
	}

	if len(res.RoomTasks) != expectedTotal {
		return fmt.Errorf("Gate A: 割り当て総部屋数が一致しません（got=%d, want=%d）", len(res.RoomTasks), expectedTotal)
	}
	return nil
}
