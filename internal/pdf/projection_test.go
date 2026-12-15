package pdf

import (
	"testing"

	"assign.table/internal/config"
	"assign.table/internal/solver"
)

func TestBuildViewModelColumnsAndSorting(t *testing.T) {
	cases := []struct {
		name     string
		rooms    []int
		wantCols int
	}{
		{"1_room", []int{101}, 1},
		{"10_rooms", makeSeq(101, 110), 1},
		{"30_rooms", makeSeq(101, 130), 1},
		{"31_rooms", makeSeq(101, 131), 2},
		{"49_rooms", makeSeq(101, 149), 2},
		{"60_rooms", makeSeq(101, 160), 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.ValidatedConfig{
				Title: "t",
				Floors: []config.FloorConfig{{
					Floor: 1,
					Rooms: tc.rooms,
					Tasks: []config.TaskQuota{{Name: "掃除", Count: len(tc.rooms)}},
				}},
			}
			rt := make(map[int]string, len(tc.rooms))
			for _, r := range tc.rooms {
				rt[r] = "掃除"
			}
			res := &solver.AssignmentResult{RoomTasks: rt}
			vm, err := BuildViewModel(cfg, res)
			if err != nil {
				t.Fatalf("BuildViewModel failed: %v", err)
			}
			if len(vm.FloorPages) != 1 || len(vm.FloorPages[0].Columns) != tc.wantCols {
				t.Fatalf("cols=%d, want %d", len(vm.FloorPages[0].Columns), tc.wantCols)
			}
		})
	}
}

func TestBuildViewModelOrderOmissionsAndGateB(t *testing.T) {
	cfg := &config.ValidatedConfig{
		Title:         "テスト",
		FacilityRooms: []int{201},
		VacantRooms:   []int{202},
		FixedRoles: []config.FixedRole{
			{Name: "空役職", Rooms: nil},
			{Name: "寮長", Rooms: []int{1001}},
		},
		Floors: []config.FloorConfig{
			{
				Floor: 1,
				Rooms: []int{101, 102, 103},
				Tasks: []config.TaskQuota{
					{Name: "ゼロタスク", Count: 0},
					{Name: "後半タスク", Count: 1},
					{Name: "前半タスク", Count: 2},
				},
			},
			{
				Floor: 2,
				Rooms: []int{201, 202},
				Tasks: []config.TaskQuota{
					{Name: "ゼロのみ", Count: 0},
				},
			},
			{
				Floor: 10,
				Rooms: []int{1001, 1002},
				Tasks: []config.TaskQuota{
					{Name: "高層タスク", Count: 1},
				},
			},
		},
	}
	res := &solver.AssignmentResult{
		RoomTasks: map[int]string{
			101:  "前半タスク",
			102:  "後半タスク",
			103:  "前半タスク",
			1001: "寮長",
			1002: "高層タスク",
		},
	}

	vm, err := BuildViewModel(cfg, res)
	if err != nil {
		t.Fatalf("BuildViewModel failed: %v", err)
	}
	if len(vm.FloorPages) != 3 {
		t.Fatalf("FloorPages=%d, want 3", len(vm.FloorPages))
	}
	if vm.FloorPages[0].Floor != 1 || vm.FloorPages[1].Floor != 2 || vm.FloorPages[2].Floor != 10 {
		t.Fatalf("unexpected floor order: %+v", vm.FloorPages)
	}
	// Floor 2 has only facility/vacant -> omitted from ReverseSections
	if len(vm.ReverseSections) != 2 {
		t.Fatalf("ReverseSections=%d, want 2", len(vm.ReverseSections))
	}
	sec1 := vm.ReverseSections[0]
	if sec1.Floor != 1 || len(sec1.Rows) != 2 {
		t.Fatalf("unexpected sec1: %+v", sec1)
	}
	// YAML order preserved: 後半タスク then 前半タスク (ゼロタスク omitted)
	if sec1.Rows[0].Task != "後半タスク" || sec1.Rows[1].Task != "前半タスク" {
		t.Fatalf("task order not preserved: %+v", sec1.Rows)
	}
	sec10 := vm.ReverseSections[1]
	if sec10.Floor != 10 || len(sec10.Rows) != 2 {
		t.Fatalf("unexpected sec10: %+v", sec10)
	}
	// floor_tasks first, then fixed_roles
	if sec10.Rows[0].Task != "高層タスク" || sec10.Rows[1].Task != "寮長" {
		t.Fatalf("sec10 task order: %+v", sec10.Rows)
	}

	// Gate B tampering tests
	tampered := *vm
	tampered.ReverseSections = append([]ReverseFloorSection(nil), vm.ReverseSections...)
	tampered.ReverseSections[0].Rows = append([]ReverseTaskRow(nil), vm.ReverseSections[0].Rows...)
	tampered.ReverseSections[0].Rows[0].Rooms = []int{102, 102}
	if err := VerifyCrossView(&tampered); err == nil {
		t.Fatal("expected Gate B error for count vs len(Rooms) mismatch")
	}

	tampered.ReverseSections[0].Rows[0].Count = 2
	if err := VerifyCrossView(&tampered); err == nil {
		t.Fatal("expected Gate B error for multiset mismatch")
	}

	// Empty document (all facilities/vacants)
	emptyCfg := &config.ValidatedConfig{
		Title:         "空",
		FacilityRooms: []int{101},
		Floors:        []config.FloorConfig{{Floor: 1, Rooms: []int{101}}},
	}
	emptyVM, err := BuildViewModel(emptyCfg, &solver.AssignmentResult{RoomTasks: map[int]string{}})
	if err != nil {
		t.Fatalf("empty document BuildViewModel failed: %v", err)
	}
	if len(emptyVM.FloorPages) != 1 || len(emptyVM.ReverseSections) != 0 {
		t.Fatalf("unexpected empty document view model: %+v", emptyVM)
	}
}

func makeSeq(start, end int) []int {
	out := make([]int, 0, end-start+1)
	for i := start; i <= end; i++ {
		out = append(out, i)
	}
	return out
}
