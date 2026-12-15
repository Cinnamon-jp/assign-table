package pdf

import (
	"fmt"

	"assign.table/internal/config"
	"assign.table/internal/solver"
)

const maxRowsPerCol = 30

// DocumentViewModel holds the complete projected layout data for floor and reverse pages.
type DocumentViewModel struct {
	Title           string
	FloorPages      []FloorPage
	ReverseSections []ReverseFloorSection
}

// FloorPage represents one floor's room-to-task assignment sheet.
type FloorPage struct {
	Floor   int
	Title   string
	Columns []Column
}

// Column represents one vertical table column on a FloorPage.
type Column struct {
	Rows []FloorRow
}

// FloorRow represents a single room row (Task is empty for facilities and vacant rooms).
type FloorRow struct {
	Room int
	Task string
}

// ReverseFloorSection represents all non-zero task assignments on one floor.
type ReverseFloorSection struct {
	Floor int
	Rows  []ReverseTaskRow
}

// ReverseTaskRow represents one task and its ascending list of assigned rooms.
type ReverseTaskRow struct {
	Task  string
	Count int
	Rooms []int
}

// BuildViewModel projects ValidatedConfig and AssignmentResult into DocumentViewModel
// and verifies Gate B cross-view multiset equality.
func BuildViewModel(cfg *config.ValidatedConfig, res *solver.AssignmentResult) (*DocumentViewModel, error) {
	if cfg == nil || res == nil {
		return nil, fmt.Errorf("Gate B: cfg または result が nil です")
	}

	vm := &DocumentViewModel{
		Title:           cfg.Title,
		FloorPages:      make([]FloorPage, 0, len(cfg.Floors)),
		ReverseSections: make([]ReverseFloorSection, 0, len(cfg.Floors)),
	}

	for _, fc := range cfg.Floors {
		rows := make([]FloorRow, 0, len(fc.Rooms))
		byTask := make(map[string][]int)
		for _, r := range fc.Rooms {
			task := res.RoomTasks[r]
			rows = append(rows, FloorRow{Room: r, Task: task})
			if task != "" {
				byTask[task] = append(byTask[task], r)
			}
		}

		var cols []Column
		if len(rows) <= maxRowsPerCol {
			cols = []Column{{Rows: rows}}
		} else {
			cols = []Column{
				{Rows: rows[:maxRowsPerCol]},
				{Rows: rows[maxRowsPerCol:]},
			}
		}
		vm.FloorPages = append(vm.FloorPages, FloorPage{
			Floor:   fc.Floor,
			Title:   cfg.Title,
			Columns: cols,
		})

		secRows := make([]ReverseTaskRow, 0, len(fc.Tasks)+len(cfg.FixedRoles))
		for _, tq := range fc.Tasks {
			if rooms := byTask[tq.Name]; len(rooms) > 0 {
				secRows = append(secRows, ReverseTaskRow{
					Task:  tq.Name,
					Count: len(rooms),
					Rooms: rooms,
				})
			}
		}
		for _, role := range cfg.FixedRoles {
			if rooms := byTask[role.Name]; len(rooms) > 0 {
				secRows = append(secRows, ReverseTaskRow{
					Task:  role.Name,
					Count: len(rooms),
					Rooms: rooms,
				})
			}
		}
		if len(secRows) > 0 {
			vm.ReverseSections = append(vm.ReverseSections, ReverseFloorSection{
				Floor: fc.Floor,
				Rows:  secRows,
			})
		}
	}

	if err := VerifyCrossView(vm); err != nil {
		return nil, err
	}
	return vm, nil
}

// VerifyCrossView enforces Runtime Gate B: the multiset of (room, task) pairs across
// all floor pages (excluding blank facility/vacant rows) equals that of reverse lookup sheets.
func VerifyCrossView(vm *DocumentViewModel) error {
	if vm == nil {
		return fmt.Errorf("Gate B: DocumentViewModel が nil です")
	}

	type pair struct {
		room int
		task string
	}
	floorSet := make(map[pair]int)
	revSet := make(map[pair]int)

	for _, fp := range vm.FloorPages {
		for _, col := range fp.Columns {
			for _, row := range col.Rows {
				if row.Task == "" {
					continue
				}
				floorSet[pair{room: row.Room, task: row.Task}]++
			}
		}
	}

	for _, sec := range vm.ReverseSections {
		for _, row := range sec.Rows {
			if row.Count != len(row.Rooms) {
				return fmt.Errorf("Gate B: %d階 %q の人数表示 (%d) と部屋数 (%d) が一致しません", sec.Floor, row.Task, row.Count, len(row.Rooms))
			}
			for _, r := range row.Rooms {
				revSet[pair{room: r, task: row.Task}]++
			}
		}
	}

	if len(floorSet) != len(revSet) {
		return fmt.Errorf("Gate B: 各階ページ (%d件) と逆引きシート (%d件) の割り当て集合が一致しません", len(floorSet), len(revSet))
	}
	for k, fc := range floorSet {
		if revSet[k] != fc {
			return fmt.Errorf("Gate B: 部屋 %d タスク %q の件数が一致しません（各階=%d, 逆引き=%d）", k.room, k.task, fc, revSet[k])
		}
	}
	return nil
}
