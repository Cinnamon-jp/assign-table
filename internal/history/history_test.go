package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"assign.table/internal/config"
)

func TestLoadMissingAndValid(t *testing.T) {
	dir := t.TempDir()
	h, err := Load(filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatalf("Load missing failed: %v", err)
	}
	if h.SchemaVersion != 1 || h.WindowSize != 4 || h.NextRound != 1 || len(h.Rounds) != 0 {
		t.Fatalf("unexpected initialized history: %+v", h)
	}

	now := func() time.Time { return time.Date(2026, 12, 15, 9, 0, 0, 0, time.FixedZone("JST", 9*3600)) }
	for i := 0; i < 5; i++ {
		h = h.Append("round", int64(i), map[int]string{101: "フロア", 1001: "自室清掃"}, now)
	}
	if h.NextRound != 6 {
		t.Fatalf("NextRound = %d, want 6", h.NextRound)
	}
	if len(h.Rounds) != 4 {
		t.Fatalf("len(Rounds) = %d, want 4", len(h.Rounds))
	}
	if h.Rounds[0].Round != 2 || h.Rounds[3].Round != 5 {
		t.Fatalf("unexpected retained rounds: %+v", h.Rounds)
	}

	// Append on nil receiver
	var nilHist *History
	appended := nilHist.Append("t1", 99, map[int]string{101: "フロア"}, now)
	if appended.NextRound != 2 || len(appended.Rounds) != 1 {
		t.Fatalf("unexpected Append on nil: %+v", appended)
	}

	// Load on directory fails with read error (non-ErrNotExist)
	if _, err := Load(dir); err == nil {
		t.Fatal("expected error loading directory")
	}
}

func TestLoadValidationErrorsAndBOM(t *testing.T) {
	dir := t.TempDir()

	bomValid := "\xef\xbb\xbf" + `{
  "schema_version": 1,
  "window_size": 4,
  "next_round": 2,
  "rounds": [
    {
      "round": 1,
      "generated_at": "2026-12-15T09:00:00+09:00",
      "title": "t",
      "seed": 1,
      "assignments": {"101": "フロア", "1099": "自室清掃"}
    }
  ]
}`
	bomPath := filepath.Join(dir, "bom.json")
	if err := os.WriteFile(bomPath, []byte(bomValid), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := Load(bomPath)
	if err != nil {
		t.Fatalf("Load BOM valid failed: %v", err)
	}
	if len(h.Rounds) != 1 {
		t.Fatalf("got %d rounds, want 1", len(h.Rounds))
	}

	hugePath := filepath.Join(dir, "huge.json")
	if err := os.WriteFile(hugePath, make([]byte, MaxHistoryBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(hugePath); err == nil {
		t.Fatal("expected error for > 1 MiB history.json")
	}

	cases := []struct {
		name string
		body string
	}{
		{"zero_byte", ""},
		{"whitespace_only", "   \n "},
		{"bad_json", "{bad"},
		{"legacy_format", `{"103": {"フロア": 2}}`},
		{"bad_schema_version", `{"schema_version":2,"window_size":4,"next_round":1,"rounds":[]}`},
		{"bad_window_size", `{"schema_version":1,"window_size":3,"next_round":1,"rounds":[]}`},
		{"bad_next_round", `{"schema_version":1,"window_size":4,"next_round":0,"rounds":[]}`},
		{"nil_rounds", `{"schema_version":1,"window_size":4,"next_round":1}`},
		{"too_many_rounds", `{"schema_version":1,"window_size":4,"next_round":6,"rounds":[{"round":1,"assignments":{}},{"round":2,"assignments":{}},{"round":3,"assignments":{}},{"round":4,"assignments":{}},{"round":5,"assignments":{}}]}`},
		{"round_lt_1", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":0,"assignments":{}}]}`},
		{"non_monotonic_round", `{"schema_version":1,"window_size":4,"next_round":5,"rounds":[{"round":2,"assignments":{}},{"round":2,"assignments":{}}]}`},
		{"round_ge_next_round", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":2,"assignments":{}}]}`},
		{"nil_assignments", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1}]}`},
		{"leading_zero_room", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"0103":"a"}}]}`},
		{"plus_room", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"+103":"a"}}]}`},
		{"room_200", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"200":"a"}}]}`},
		{"room_100", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"100":"a"}}]}`},
		{"room_short", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"12":"a"}}]}`},
		{"room_long", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"10101":"a"}}]}`},
		{"room_alpha", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"10a":"a"}}]}`},
		{"empty_task", `{"schema_version":1,"window_size":4,"next_round":2,"rounds":[{"round":1,"assignments":{"101":"  "}}]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name+".json")
			if err := os.WriteFile(p, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(p); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			} else if !strings.Contains(err.Error(), "history.json") {
				t.Fatalf("error %q should mention history.json", err.Error())
			}
		})
	}
}

func TestDetectDrift(t *testing.T) {
	cfg, err := config.LoadBytes([]byte(`
title: "新しいタイトル"
floors:
  1: [101, 102, 103, 104]
facilities: [104]
fixed_roles:
  寮長: [101]
  新役職: [103]
floor_tasks:
  1:
    フロア: 1
`))
	if err != nil {
		t.Fatal(err)
	}

	if got := DetectDrift(cfg, nil); len(got) != 0 {
		t.Fatalf("nil history drift = %v, want empty", got)
	}
	if got := DetectDrift(cfg, &History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}); len(got) != 0 {
		t.Fatalf("empty rounds drift = %v, want empty", got)
	}

	// Identical except title -> 0 warnings
	noDriftHist := &History{
		SchemaVersion: 1,
		WindowSize:    4,
		NextRound:     2,
		Rounds: []RoundRecord{{
			Round: 1,
			Title: "古いタイトル",
			Assignments: map[string]string{
				"101": "寮長",
				"102": "フロア",
				"103": "新役職",
			},
		}},
	}
	if got := DetectDrift(cfg, noDriftHist); len(got) != 0 {
		t.Fatalf("title-only change produced warnings: %v", got)
	}

	// Drift scenarios:
	// - 103 is newly active fixed_role (was not in latest.Assignments) -> Rule 1 added, NO duplicate Rule 3!
	// - 104 was assigned "旧タスク" -> Rule 1 removed, Rule 2 missing task
	// - 101 was "フロア" now fixed_role "寮長" -> Rule 3 fixed role changed
	// - 102 was "寮長" now pool -> Rule 3 moved from fixed role to pool
	driftHist := &History{
		SchemaVersion: 1,
		WindowSize:    4,
		NextRound:     2,
		Rounds: []RoundRecord{{
			Round: 1,
			Title: "t",
			Assignments: map[string]string{
				"101": "フロア",
				"102": "寮長",
				"104": "旧タスク",
			},
		}},
	}
	got := DetectDrift(cfg, driftHist)
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "103") || !strings.Contains(joined, "104") || !strings.Contains(joined, "旧タスク") {
		t.Fatalf("missing expected drift details in:\n%s", joined)
	}
	// Count warnings: added(103), removed(104), missing task(旧タスク), 101 role change, 102 role removal = 5
	if len(got) != 5 {
		t.Fatalf("got %d warnings, want 5:\n%s", len(got), joined)
	}

	// Multi-floor missing tasks sorting
	cfg2, err := config.LoadBytes([]byte(`
title: "t"
floors:
  1: [101, 102]
  2: [201, 202]
floor_tasks:
  1:
    A: 2
  2:
    B: 2
`))
	if err != nil {
		t.Fatal(err)
	}
	multiMissing := &History{
		SchemaVersion: 1,
		WindowSize:    4,
		NextRound:     2,
		Rounds: []RoundRecord{{
			Round: 1,
			Assignments: map[string]string{
				"101": "X2",
				"102": "X1",
				"201": "Y1",
				"202": "Y2",
			},
		}},
	}
	if w := DetectDrift(cfg2, multiMissing); len(w) != 4 {
		t.Fatalf("got %d warnings, want 4: %v", len(w), w)
	}
}

func TestDetectDriftAndAppendWithExcludedRooms(t *testing.T) {
	t.Run("zero_room_overridden_role_no_false_missing_or_role_change", func(t *testing.T) {
		// Round 1 had 101 as sole 寮長 and 102 as 掃除.
		prevHist := &History{
			SchemaVersion: 1,
			WindowSize:    4,
			NextRound:     2,
			Rounds: []RoundRecord{{
				Round: 1,
				Assignments: map[string]string{
					"101": "寮長",
					"102": "掃除",
					"103": "掃除",
				},
			}},
		}
		// Now exclude 101 (寮長 reduced to 0 effective rooms) and 102 (regular).
		cfg, err := config.LoadBytes([]byte(`
title: "除外開始"
floors:
  1: [101, 102, 103]
excluded_rooms: [101, 102]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    掃除: 1
`))
		if err != nil {
			t.Fatal(err)
		}
		got := DetectDrift(cfg, prevHist)
		// Only Rule 1 removal for 101, 102; no false Rule 2 (missing 寮長) or Rule 3 (role change).
		if len(got) != 1 || !strings.Contains(got[0], "101, 102") || !strings.Contains(got[0], "外れました") {
			t.Fatalf("unexpected drift warnings on exclusion start: %v", got)
		}

		// Carry-over round with identical active room set -> 0 drift warnings.
		carryHist := &History{
			SchemaVersion: 1,
			WindowSize:    4,
			NextRound:     3,
			Rounds: []RoundRecord{
				prevHist.Rounds[0],
				{
					Round:       2,
					Assignments: map[string]string{"103": "掃除"},
				},
			},
		}
		if w := DetectDrift(cfg, carryHist); len(w) != 0 {
			t.Fatalf("expected 0 drift warnings on unchanged carry-over, got: %v", w)
		}

		// Return round: remove excluded_rooms -> Rule 1 addition for 101, 102; no Rule 3.
		cfgReturn, err := config.LoadBytes([]byte(`
title: "復帰"
floors:
  1: [101, 102, 103]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    掃除: 2
`))
		if err != nil {
			t.Fatal(err)
		}
		retWarnings := DetectDrift(cfgReturn, carryHist)
		if len(retWarnings) != 1 || !strings.Contains(retWarnings[0], "101, 102") || !strings.Contains(retWarnings[0], "追加されました") {
			t.Fatalf("unexpected drift warnings on return: %v", retWarnings)
		}
	})

	t.Run("history_append_retains_omitted_room_until_window_expires", func(t *testing.T) {
		now := func() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) }
		h := &History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}
		// Round 1 includes room 101.
		h = h.Append("r1", 1, map[int]string{101: "フロア", 102: "トイレ"}, now)
		// Round 2 omits room 101 (excluded). At lag d=2 from round 3, room 101 is still retained.
		h = h.Append("r2", 2, map[int]string{102: "フロア"}, now)
		if len(h.Rounds) != 2 || h.Rounds[0].Assignments["101"] != "フロア" {
			t.Fatalf("expected room 101 retained in round 1 for lag d=2, got: %+v", h.Rounds)
		}
		// Rounds 3, 4, 5 omit room 101 -> still 3 more rounds after round 2 (total 4 rounds after r1).
		h = h.Append("r3", 3, map[int]string{102: "トイレ"}, now)
		h = h.Append("r4", 4, map[int]string{102: "フロア"}, now)
		if h.Rounds[0].Round != 1 || h.Rounds[0].Assignments["101"] != "フロア" {
			t.Fatalf("expected round 1 retained at window size 4, got: %+v", h.Rounds)
		}
		// Round 5 evicts round 1; room 101 has aged out.
		h = h.Append("r5", 5, map[int]string{102: "トイレ"}, now)
		for _, rec := range h.Rounds {
			if _, ok := rec.Assignments["101"]; ok {
				t.Fatalf("expected room 101 aged out after 4 subsequent rounds, still in round %d", rec.Round)
			}
		}
	})
}
