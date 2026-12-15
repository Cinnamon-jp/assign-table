package pdf

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"assign.table/internal/config"
	"assign.table/internal/solver"
)

func assertA4MediaBox(t *testing.T, mb mediaBox, pageIdx int) {
	t.Helper()
	if math.Abs(mb.w-595.28) > 0.1 || math.Abs(mb.h-841.89) > 0.1 {
		t.Fatalf("page %d MediaBox = %.2f x %.2f pt, want 595.28 x 841.89 pt", pageIdx+1, mb.w, mb.h)
	}
}

func TestRenderFixtureAndVerifyExtractedText(t *testing.T) {
	cfg, err := config.LoadFile(filepath.Join("..", "..", "testdata", "input.valid.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := solver.Solve(cfg, nil, 12345)
	if err != nil {
		t.Fatal(err)
	}
	vm, err := BuildViewModel(cfg, res)
	if err != nil {
		t.Fatal(err)
	}
	pdfBytes, err := Render(vm)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if len(pdfBytes) >= 500*1024 {
		t.Fatalf("PDF size = %d bytes, want < 500 KB", len(pdfBytes))
	}

	parsed, err := parsePDFForTest(pdfBytes)
	if err != nil {
		t.Fatalf("parsePDFForTest failed: %v", err)
	}
	if parsed.PageCount <= 9 {
		t.Fatalf("expected > 9 pages (9 floor pages + reverse lookup), got %d", parsed.PageCount)
	}
	if len(parsed.MediaBoxes) != parsed.PageCount {
		t.Fatalf("MediaBoxes=%d != PageCount=%d", len(parsed.MediaBoxes), parsed.PageCount)
	}
	for i, mb := range parsed.MediaBoxes {
		assertA4MediaBox(t, mb, i)
	}

	// Verify floor pages 1..9 contain title, floor label, rooms, and assigned tasks, and no subtitle/timestamp.
	for fIdx, fc := range cfg.Floors {
		txt := parsed.PageTexts[fIdx]
		if !strings.Contains(txt, "清掃割り振り表") {
			t.Fatalf("floor page %d missing title: %q", fIdx+1, txt)
		}
		if !strings.Contains(txt, fmt.Sprintf("%d階", fc.Floor)) {
			t.Fatalf("floor page %d missing floor label", fIdx+1)
		}
		if strings.Contains(txt, "Generated") || strings.Contains(txt, "生成日時") {
			t.Fatalf("floor page %d contains forbidden timestamp", fIdx+1)
		}
		for _, r := range fc.Rooms {
			if !strings.Contains(txt, fmt.Sprintf("%d", r)) {
				t.Fatalf("floor page %d missing room %d", fIdx+1, r)
			}
		}
	}

	// Verify reverse lookup pages contain headers and assigned tasks.
	revAll := strings.Join(parsed.PageTexts[9:], "\n")
	for _, want := range []string{"逆引きシート", "担当箇所", "人数", "部屋番号", "自室清掃", "寮長", "724"} {
		if !strings.Contains(revAll, want) {
			t.Fatalf("reverse lookup missing %q", want)
		}
	}
}

func TestRenderEdgeCases(t *testing.T) {
	t.Run("floor10_60rooms_longTitle_longTask_25roomWrap_emptyFloorOmitted", func(t *testing.T) {
		rooms10 := makeSeq(1001, 1060)
		longTitle := strings.Repeat("清掃割り振り表テスト長期予定確認用文字列あいうえおかきくけこ", 5)
		longTask := strings.Repeat("とても長いタスク名確認用文字列", 5)
		cfg := &config.ValidatedConfig{
			Title:         longTitle,
			FacilityRooms: []int{201},
			VacantRooms:   []int{202},
			Floors: []config.FloorConfig{
				{
					Floor: 2,
					Rooms: []int{201, 202},
				},
				{
					Floor: 10,
					Rooms: rooms10,
					Tasks: []config.TaskQuota{
						{Name: longTask, Count: 5},
						{Name: "自室清掃", Count: 55},
					},
				},
			},
		}
		rt := make(map[int]string, 60)
		for i, r := range rooms10 {
			if i < 5 {
				rt[r] = longTask
			} else {
				rt[r] = "自室清掃"
			}
		}
		vm, err := BuildViewModel(cfg, &solver.AssignmentResult{RoomTasks: rt})
		if err != nil {
			t.Fatal(err)
		}
		pdfBytes, err := Render(vm)
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		parsed, err := parsePDFForTest(pdfBytes)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.PageCount != 3 {
			t.Fatalf("PageCount=%d, want 3 (2 floor pages + 1 reverse page)", parsed.PageCount)
		}
		if !strings.Contains(parsed.PageTexts[1], "10階") || !strings.Contains(parsed.PageTexts[1], "1060") {
			t.Fatalf("floor 10 page missing expected room/label: %q", parsed.PageTexts[1])
		}
		// Floor 2 (empty pool) should be omitted from reverse lookup page
		if strings.Contains(parsed.PageTexts[2], "2階") {
			t.Fatalf("empty floor 2 should be omitted from reverse lookup: %q", parsed.PageTexts[2])
		}
		if !strings.Contains(parsed.PageTexts[2], "10階") || !strings.Contains(parsed.PageTexts[2], "1060") {
			t.Fatalf("reverse lookup missing floor 10 details")
		}
	})

	t.Run("keep_with_next_and_continuation_heading", func(t *testing.T) {
		// Create 2 floors, where floor 1 has 50 distinct tasks forcing continuation across reverse pages,
		// and floor 2 tests keep-with-next boundary.
		rooms1 := makeSeq(101, 150)
		tasks1 := make([]config.TaskQuota, 50)
		rt := make(map[int]string, 55)
		for i, r := range rooms1 {
			name := fmt.Sprintf("担当場所%02d", i+1)
			tasks1[i] = config.TaskQuota{Name: name, Count: 1}
			rt[r] = name
		}
		rooms2 := makeSeq(201, 205)
		tasks2 := make([]config.TaskQuota, 5)
		for i, r := range rooms2 {
			name := fmt.Sprintf("二階場所%02d", i+1)
			tasks2[i] = config.TaskQuota{Name: name, Count: 1}
			rt[r] = name
		}
		cfg := &config.ValidatedConfig{
			Title: "改ページ境界テスト",
			Floors: []config.FloorConfig{
				{Floor: 1, Rooms: rooms1, Tasks: tasks1},
				{Floor: 2, Rooms: rooms2, Tasks: tasks2},
			},
		}
		vm, err := BuildViewModel(cfg, &solver.AssignmentResult{RoomTasks: rt})
		if err != nil {
			t.Fatal(err)
		}
		pdfBytes, err := Render(vm)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parsePDFForTest(pdfBytes)
		if err != nil {
			t.Fatal(err)
		}
		revText := strings.Join(parsed.PageTexts[2:], "\n")
		if !strings.Contains(revText, "1階（続き）") {
			t.Fatalf("expected continuation heading 1階（続き） in reverse pages:\n%s", revText)
		}
		if !strings.Contains(revText, "2階") {
			t.Fatalf("expected 2階 section in reverse pages")
		}
	})

	t.Run("keep_with_next_boundary_break", func(t *testing.T) {
		// Floor 1 has 28 tasks (28*8 + 14 + 34 = 272mm), leaving 13mm < 3 + 7 + 7 + 8 = 25mm,
		// so Floor 2 must move cleanly to the next reverse page without a continuation heading.
		rooms1 := makeSeq(101, 128)
		tasks1 := make([]config.TaskQuota, 28)
		rt := make(map[int]string, 30)
		for i, r := range rooms1 {
			name := fmt.Sprintf("境界確認タスク%02d", i+1)
			tasks1[i] = config.TaskQuota{Name: name, Count: 1}
			rt[r] = name
		}
		rooms2 := []int{201, 202}
		tasks2 := []config.TaskQuota{{Name: "二階掃除", Count: 2}}
		rt[201] = "二階掃除"
		rt[202] = "二階掃除"

		cfg := &config.ValidatedConfig{
			Title: "境界テスト",
			Floors: []config.FloorConfig{
				{Floor: 1, Rooms: rooms1, Tasks: tasks1},
				{Floor: 2, Rooms: rooms2, Tasks: tasks2},
			},
		}
		vm, err := BuildViewModel(cfg, &solver.AssignmentResult{RoomTasks: rt})
		if err != nil {
			t.Fatal(err)
		}
		pdfBytes, err := Render(vm)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parsePDFForTest(pdfBytes)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.PageCount != 4 {
			t.Fatalf("PageCount=%d, want 4", parsed.PageCount)
		}
		if strings.Contains(parsed.PageTexts[3], "2階（続き）") {
			t.Fatalf("unexpected continuation heading when keep-with-next broke cleanly")
		}
		if !strings.Contains(parsed.PageTexts[3], "2階") || !strings.Contains(parsed.PageTexts[3], "二階掃除") {
			t.Fatalf("page 4 missing floor 2 section: %q", parsed.PageTexts[3])
		}
	})

	t.Run("all_zero_assignment_document_omits_reverse_pages", func(t *testing.T) {
		cfg := &config.ValidatedConfig{
			Title:         "全室空室",
			FacilityRooms: []int{101},
			VacantRooms:   []int{102},
			Floors:        []config.FloorConfig{{Floor: 1, Rooms: []int{101, 102}}},
		}
		vm, err := BuildViewModel(cfg, &solver.AssignmentResult{RoomTasks: map[int]string{}})
		if err != nil {
			t.Fatal(err)
		}
		pdfBytes, err := Render(vm)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parsePDFForTest(pdfBytes)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.PageCount != 1 {
			t.Fatalf("PageCount=%d, want 1 (no reverse pages)", parsed.PageCount)
		}
	})

	t.Run("render_rejects_nil_and_gateB_violation", func(t *testing.T) {
		if _, err := Render(nil); err == nil {
			t.Fatal("expected error for nil vm")
		}
		badVM := &DocumentViewModel{
			Title: "bad",
			FloorPages: []FloorPage{{
				Floor:   1,
				Title:   "bad",
				Columns: []Column{{Rows: []FloorRow{{Room: 101, Task: "A"}}}},
			}},
		}
		if _, err := Render(badVM); err == nil {
			t.Fatal("expected Gate B error in Render")
		}
	})
}
