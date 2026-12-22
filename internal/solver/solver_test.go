package solver

import (
	"math"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"assign.table/internal/config"
	"assign.table/internal/history"
)

func exhaustiveMinCost(cost [][]int64) int64 {
	m := len(cost)
	if m == 0 {
		return 0
	}
	perm := make([]int, m)
	for i := range perm {
		perm[i] = i
	}
	best := int64(math.MaxInt64)
	var rec func(int, int64)
	rec = func(row int, acc int64) {
		if row == m {
			if acc < best {
				best = acc
			}
			return
		}
		for i := row; i < m; i++ {
			perm[row], perm[i] = perm[i], perm[row]
			rec(row+1, acc+cost[row][perm[row]])
			perm[row], perm[i] = perm[i], perm[row]
		}
	}
	rec(0, 0)
	return best
}

func TestHungarianDifferentialExhaustive(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261215, 1))
	for trial := 0; trial < 1000; trial++ {
		m := 1 + rng.IntN(7)
		cost := make([][]int64, m)
		for i := 0; i < m; i++ {
			cost[i] = make([]int64, m)
			for j := 0; j < m; j++ {
				cost[i][j] = int64(rng.IntN(1_000_000))
			}
		}
		match, u, v, total := Hungarian(cost)
		if err := VerifyOptimality(cost, match, u, v, total); err != nil {
			t.Fatalf("trial %d VerifyOptimality failed: %v", trial, err)
		}
		want := exhaustiveMinCost(cost)
		if total != want {
			t.Fatalf("trial %d (m=%d): total=%d, exhaustive=%d", trial, m, total, want)
		}
	}
}

func TestHungarianPropertyLargeAndPermutationInvariance(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261215, 2))
	for trial := 0; trial < 500; trial++ {
		m := 1 + rng.IntN(60)
		cost := make([][]int64, m)
		for i := 0; i < m; i++ {
			cost[i] = make([]int64, m)
			for j := 0; j < m; j++ {
				cost[i][j] = int64(rng.IntN(2_000_000))
			}
		}
		match, u, v, total := Hungarian(cost)
		if err := VerifyOptimality(cost, match, u, v, total); err != nil {
			t.Fatalf("trial %d VerifyOptimality failed: %v", trial, err)
		}

		// Permute rows and columns and verify optimal totalCost is invariant.
		rp := rng.Perm(m)
		cp := rng.Perm(m)
		pCost := make([][]int64, m)
		for i := 0; i < m; i++ {
			pCost[i] = make([]int64, m)
			for j := 0; j < m; j++ {
				pCost[i][j] = cost[rp[i]][cp[j]]
			}
		}
		pm, pu, pv, pTotal := Hungarian(pCost)
		if err := VerifyOptimality(pCost, pm, pu, pv, pTotal); err != nil {
			t.Fatalf("trial %d permuted VerifyOptimality failed: %v", trial, err)
		}
		if pTotal != total {
			t.Fatalf("trial %d (m=%d): permuted total=%d != original=%d", trial, m, pTotal, total)
		}
	}
}

func TestGateANegativeAndEmptyMatrix(t *testing.T) {
	// m == 0
	m0, u0, v0, c0 := Hungarian(nil)
	if len(m0) != 0 || len(u0) != 0 || len(v0) != 0 || c0 != 0 {
		t.Fatalf("unexpected m=0 output")
	}
	if err := VerifyOptimality(nil, m0, u0, v0, 0); err != nil {
		t.Fatalf("VerifyOptimality m=0 error: %v", err)
	}
	if err := VerifyOptimality(nil, m0, u0, v0, 1); err == nil {
		t.Fatal("expected error for m=0 with totalCost != 0")
	}

	cost := [][]int64{{1, 2}, {3, 4}}
	match, u, v, total := Hungarian(cost)
	if err := VerifyOptimality(cost, match, u, v, total); err != nil {
		t.Fatal(err)
	}

	// Non-bijective match
	if err := VerifyOptimality(cost, []int{0, 0}, u, v, total); err == nil {
		t.Fatal("expected error for duplicate column match")
	}
	// Out-of-range match
	if err := VerifyOptimality(cost, []int{0, 2}, u, v, total); err == nil {
		t.Fatal("expected error for out-of-range match")
	}
	// Violated dual bound
	badU := []int64{u[0] + 100, u[1]}
	if err := VerifyOptimality(cost, match, badU, v, total); err == nil {
		t.Fatal("expected error for violated dual bound")
	}
	// Mismatched totalCost
	if err := VerifyOptimality(cost, match, u, v, total+1); err == nil {
		t.Fatal("expected error for mismatched totalCost")
	}
	// Dimension mismatch
	if err := VerifyOptimality(cost, []int{0}, u, v, total); err == nil {
		t.Fatal("expected error for dimension mismatch")
	}

	// Tampered AssignmentResult checks
	cfg, err := config.LoadBytes([]byte(`
title: "t"
floors:
  1: [101, 102, 103, 104]
facilities: [103]
vacant_rooms: [104]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    フロア: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	res, err := Solve(cfg, nil, 42)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := Solve(cfg, nil, 42)
	if err != nil {
		t.Fatal(err)
	}
	if res.RoomTasks[102] != res2.RoomTasks[102] {
		t.Fatal("Solve is not deterministic for same seed")
	}

	// Facility assigned
	badRes := &AssignmentResult{RoomTasks: map[int]string{101: "寮長", 102: "フロア", 103: "フロア"}}
	if err := VerifyAssignment(cfg, badRes); err == nil {
		t.Fatal("expected error when facility is assigned")
	}
	// Fixed role wrong task
	badRes = &AssignmentResult{RoomTasks: map[int]string{101: "フロア", 102: "フロア"}}
	if err := VerifyAssignment(cfg, badRes); err == nil {
		t.Fatal("expected error when fixed role has wrong task")
	}
	// Pool room wrong quota
	badRes = &AssignmentResult{RoomTasks: map[int]string{101: "寮長", 102: "別タスク"}}
	if err := VerifyAssignment(cfg, badRes); err == nil {
		t.Fatal("expected error for wrong quota")
	}
	// Extra unassigned room
	badRes = &AssignmentResult{RoomTasks: map[int]string{101: "寮長", 102: "フロア", 199: "フロア"}}
	if err := VerifyAssignment(cfg, badRes); err == nil {
		t.Fatal("expected error for extra room")
	}

	// Excluded room assigned (Gate A)
	exclCfg, err := config.LoadBytes([]byte(`
title: "t"
floors:
  1: [101, 102, 103, 104]
excluded_rooms: [103, 104]
fixed_roles:
  寮長: [101, 104]
floor_tasks:
  1:
    フロア: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	resExcl, err := Solve(exclCfg, nil, 7)
	if err != nil {
		t.Fatalf("Solve with excluded_rooms failed: %v", err)
	}
	if _, ok := resExcl.RoomTasks[103]; ok {
		t.Fatalf("excluded regular room 103 should not be assigned: %+v", resExcl.RoomTasks)
	}
	if _, ok := resExcl.RoomTasks[104]; ok {
		t.Fatalf("excluded fixed-role room 104 should not be assigned: %+v", resExcl.RoomTasks)
	}
	if resExcl.RoomTasks[101] != "寮長" || resExcl.RoomTasks[102] != "フロア" {
		t.Fatalf("unexpected assignments: %+v", resExcl.RoomTasks)
	}
	badExclRes := &AssignmentResult{RoomTasks: map[int]string{101: "寮長", 102: "フロア", 103: "フロア"}}
	if err := VerifyAssignment(exclCfg, badExclRes); err == nil || !strings.Contains(err.Error(), "一時除外") {
		t.Fatalf("expected Gate A error mentioning 一時除外, got %v", err)
	}
}

func TestBuildCostMatrixReturningExcludedRoomLag2(t *testing.T) {
	hist := &history.History{
		SchemaVersion: 1,
		WindowSize:    4,
		NextRound:     3,
		Rounds: []history.RoundRecord{
			{Round: 1, Assignments: map[string]string{"101": "フロア", "102": "トイレ"}},
			{Round: 2, Assignments: map[string]string{"102": "フロア"}}, // 101 temporarily excluded
		},
	}
	cost := BuildCostMatrix([]int{101, 102}, []string{"フロア", "トイレ"}, hist)
	if cost[0][0] != 10_000 {
		t.Fatalf("cost for returning room 101 task フロア = %d, want 10000 (W(2))", cost[0][0])
	}
	if cost[0][1] != 0 {
		t.Fatalf("cost for returning room 101 task トイレ = %d, want 0", cost[0][1])
	}
}

func TestDefaultSeed(t *testing.T) {
	seed, err := DefaultSeed()
	if err != nil {
		t.Fatalf("DefaultSeed failed: %v", err)
	}
	if seed < 0 {
		t.Fatalf("DefaultSeed returned negative seed: %d", seed)
	}
}

func TestHundredRoundSimulationAndMidRunDrift(t *testing.T) {
	cfg, err := config.LoadFile(filepath.Join("..", "..", "testdata", "input.valid.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	hist := &history.History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}
	now := func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }

	prevQuotas := make(map[int]map[string]int)
	var prevAssign map[int]string

	for round := 0; round < 100; round++ {
		if round == 50 {
			// Mid-simulation config change: add 10 rooms on floor 1 (or move vacant/add rooms & change task name)
			cfg, err = config.LoadBytes([]byte(`
title: "変更後"
floors:
  1: ["101..120"]
  2: ["201..210"]
facilities: [101]
vacant_rooms: [120]
fixed_roles:
  寮長: [102]
floor_tasks:
  1:
    フロア改: 4
    トイレ: 5
    自室清掃: auto
  2:
    フロア: 4
    自室清掃: auto
`))
			if err != nil {
				t.Fatal(err)
			}
			// Recompute prevQuotas counts matching new floors against prevAssign for bound check
			prevQuotas = make(map[int]map[string]int)
			for _, fc := range cfg.Floors {
				pq := make(map[string]int)
				for _, r := range cfg.PoolRooms(fc.Floor) {
					if tName, ok := prevAssign[r]; ok {
						pq[tName]++
					}
				}
				prevQuotas[fc.Floor] = pq
			}
		}

		res, err := Solve(cfg, hist, int64(1000+round))
		if err != nil {
			t.Fatalf("round %d Solve failed: %v", round, err)
		}

		if round > 0 && round != 50 {
			for _, fc := range cfg.Floors {
				pool := cfg.PoolRooms(fc.Floor)
				m := len(pool)
				repeatsByTask := make(map[string]int)
				for _, r := range pool {
					curTask := res.RoomTasks[r]
					if prevAssign[r] == curTask {
						repeatsByTask[curTask]++
					}
				}
				for _, tq := range fc.Tasks {
					qPrev := prevQuotas[fc.Floor][tq.Name]
					bound := 0
					if tq.Count+qPrev-m > 0 {
						bound = tq.Count + qPrev - m
					}
					if 2*tq.Count <= m && tq.Count == qPrev && repeatsByTask[tq.Name] != 0 {
						t.Fatalf("round %d floor %d task %q had %d d=1 repeats, want 0 (quota=%d, m=%d)",
							round, fc.Floor, tq.Name, repeatsByTask[tq.Name], tq.Count, m)
					}
					if repeatsByTask[tq.Name] > bound {
						t.Fatalf("round %d floor %d task %q repeats=%d > theoretical lower bound %d",
							round, fc.Floor, tq.Name, repeatsByTask[tq.Name], bound)
					}
				}
			}
		}

		// Record current round quotas and assignments
		curQuotas := make(map[int]map[string]int)
		for _, fc := range cfg.Floors {
			pq := make(map[string]int)
			for _, tq := range fc.Tasks {
				pq[tq.Name] = tq.Count
			}
			curQuotas[fc.Floor] = pq
		}
		prevQuotas = curQuotas
		prevAssign = res.RoomTasks
		hist = hist.Append(cfg.Title+"-"+strconv.Itoa(round), res.Seed, res.RoomTasks, now)
	}
}
