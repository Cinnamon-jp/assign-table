package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestLoadValidFixtures(t *testing.T) {
	for _, rel := range []string{
		filepath.Join("..", "..", "testdata", "input.valid.yaml"),
		filepath.Join("..", "..", "input.yaml.example"),
	} {
		cfg, err := LoadFile(rel)
		if err != nil {
			t.Fatalf("LoadFile(%q) unexpected error: %v", rel, err)
		}
		if len(cfg.Floors) != 9 {
			t.Fatalf("%s: got %d floors, want 9", rel, len(cfg.Floors))
		}
		if len(cfg.FacilityRooms) != 46 {
			t.Fatalf("%s: got %d facility rooms, want 46", rel, len(cfg.FacilityRooms))
		}
		if len(cfg.VacantRooms) != 3 {
			t.Fatalf("%s: got %d vacant rooms, want 3", rel, len(cfg.VacantRooms))
		}
		if len(cfg.FixedRoles) != 6 {
			t.Fatalf("%s: got %d fixed roles, want 6", rel, len(cfg.FixedRoles))
		}
		all := cfg.AllRooms()
		if len(all) != 9*49 {
			t.Fatalf("%s: got %d total rooms, want %d", rel, len(all), 9*49)
		}
		wantPools := map[int]int{1: 16, 2: 35, 3: 35, 4: 36, 5: 37, 6: 35, 7: 36, 8: 34, 9: 33}
		wantAuto := map[int]int{1: 3, 2: 12, 3: 12, 4: 15, 5: 16, 6: 13, 7: 15, 8: 13, 9: 12}
		for _, fc := range cfg.Floors {
			pool := cfg.PoolRooms(fc.Floor)
			if len(pool) != wantPools[fc.Floor] {
				t.Fatalf("%s floor %d pool=%d, want %d", rel, fc.Floor, len(pool), wantPools[fc.Floor])
			}
			lastTask := fc.Tasks[len(fc.Tasks)-1]
			if !lastTask.IsAuto || lastTask.Count != wantAuto[fc.Floor] {
				t.Fatalf("%s floor %d auto=%+v, want count=%d", rel, fc.Floor, lastTask, wantAuto[fc.Floor])
			}
		}
	}
}

func TestLoadFileMissingAndTooLarge(t *testing.T) {
	_, err := LoadFile(filepath.Join(t.TempDir(), "missing.yaml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file error = %v, want os.ErrNotExist", err)
	}

	p := filepath.Join(t.TempDir(), "huge.yaml")
	data := append([]byte("title: \"test\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    task: 1\n# "), make([]byte, MaxConfigBytes)...)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(p); err == nil {
		t.Fatal("expected error for >1 MiB file")
	}
}

func TestLoadPositiveEdgeCases(t *testing.T) {
	t.Run("4digit_rooms_BOM_CRLF_docstart", func(t *testing.T) {
		yamlText := "\xef\xbb\xbf---\r\n" +
			"title: \"　4桁テスト　\"\r\n" +
			"floors:\r\n" +
			"  10: [\"1001..1005\", 1010]\r\n" +
			"  2: [201, 202]\r\n" +
			"facilities: null\r\n" +
			"vacant_rooms: []\r\n" +
			"fixed_roles:\r\n" +
			"  寮長: []\r\n" +
			"  役員: [1010]\r\n" +
			"floor_tasks:\r\n" +
			"  10:\r\n" +
			"    清掃A: 0\r\n" +
			"    清掃B: 5\r\n" +
			"    自室清掃: auto\r\n" +
			"  2:\r\n" +
			"    掃除: 2\r\n"
		cfg, err := LoadBytes([]byte(yamlText))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Title != "4桁テスト" {
			t.Fatalf("Title = %q, want trimmed", cfg.Title)
		}
		if len(cfg.Floors) != 2 || cfg.Floors[0].Floor != 2 || cfg.Floors[1].Floor != 10 {
			t.Fatalf("floors not sorted numerically: %+v", cfg.Floors)
		}
		if len(cfg.Floors[1].Rooms) != 6 {
			t.Fatalf("floor 10 rooms = %v", cfg.Floors[1].Rooms)
		}
		autoTask := cfg.Floors[1].Tasks[2]
		if !autoTask.IsAuto || autoTask.Count != 0 {
			t.Fatalf("expected auto=0, got %+v", autoTask)
		}
		if cfg.PoolRooms(99) != nil {
			t.Fatalf("expected nil for missing floor")
		}
	})

	t.Run("all_pools_empty_omitted_floor_tasks", func(t *testing.T) {
		yamlText := `
title: "空プール"
floors:
  1: [101, 102]
  2: [201]
facilities: [101]
vacant_rooms: [102]
fixed_roles:
  寮長: [201]
`
		cfg, err := LoadBytes([]byte(yamlText))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(cfg.PoolRooms(1)) != 0 || len(cfg.PoolRooms(2)) != 0 {
			t.Fatalf("expected empty pools")
		}
	})

	t.Run("empty_pool_floor_with_null_and_empty_floor_tasks", func(t *testing.T) {
		yamlText := `
title: "一部空プール"
floors:
  1: [101]
  2: [201]
  3: [301]
facilities: [101, 201]
fixed_roles:
  寮長: [301]
floor_tasks:
  1: null
  2: {}
`
		if _, err := LoadBytes([]byte(yamlText)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestLoadNegativeCases(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{
			name: "over_1MiB",
			raw:  make([]byte, MaxConfigBytes+1),
			want: "1 MiB",
		},
		{
			name: "utf16_le",
			raw:  []byte{0xFF, 0xFE, 't', 0x00},
			want: "UTF-16",
		},
		{
			name: "utf16_be",
			raw:  []byte{0xFE, 0xFF, 0x00, 't'},
			want: "UTF-16",
		},
		{
			name: "invalid_utf8",
			raw:  []byte{0xff, 0xfe & 0xfd, 0x80},
			want: "UTF-8",
		},
		{
			name: "empty",
			raw:  []byte("   \n\t "),
			want: "空です",
		},
		{
			name: "comment_only",
			raw:  []byte("# just a comment\n"),
			want: "有効な設定内容",
		},
		{
			name: "tab_indent",
			raw:  []byte("title: \"a\"\nfloors:\n\t1: [101]\n"),
			want: "タブ文字",
		},
		{
			name: "fullwidth_space_indent",
			raw:  []byte("title: \"a\"\nfloors:\n　1: [101]\n"),
			want: "全角スペース",
		},
		{
			name: "multi_doc",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n---\ntitle: \"b\"\n"),
			want: "複数の YAML",
		},
		{
			name: "yaml_syntax_error",
			raw:  []byte("title: [\nfloors:\n  1: [101]\n"),
			want: "構文エラー",
		},
		{
			name: "unreferenced_anchor",
			raw:  []byte("title: &t \"a\"\nfloors:\n  1: [101]\n"),
			want: "アンカー",
		},
		{
			name: "alias_and_anchor",
			raw:  []byte("title: &t \"a\"\nfloors:\n  1: [*t]\n"),
			want: "エイリアス",
		},
		{
			name: "unknown_alias",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [*missing]\n"),
			want: "構文エラー",
		},
		{
			name: "merge_key",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfixed_roles:\n  <<: {}\n"),
			want: "マージキー",
		},
		{
			name: "custom_tag",
			raw:  []byte("title: !custom \"a\"\nfloors:\n  1: [101]\n"),
			want: "カスタムタグ",
		},
		{
			name: "depth_over_16",
			raw:  []byte("title: \"a\"\nfloors: [[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]\n"),
			want: "階層が深すぎます",
		},
		{
			name: "root_not_mapping",
			raw:  []byte("- 101\n"),
			want: "マッピング",
		},
		{
			name: "unknown_top_key",
			raw:  []byte("title: \"a\"\nunknown: 1\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "未定義のキー",
		},
		{
			name: "duplicate_top_key",
			raw:  []byte("title: \"a\"\ntitle: \"b\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "重複",
		},
		{
			name: "missing_title_and_floors",
			raw:  []byte("facilities: []\n"),
			want: "title",
		},
		{
			name: "non_str_title_int",
			raw:  []byte("title: 2026\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "文字列",
		},
		{
			name: "non_str_title_bool",
			raw:  []byte("title: true\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "文字列",
		},
		{
			name: "control_char_in_title",
			raw:  []byte("title: \"a\\nb\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "制御文字",
		},
		{
			name: "empty_trimmed_title",
			raw:  []byte("title: \"   　 \"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "空文字",
		},
		{
			name: "trimmed_duplicate_task_names",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\nfloor_tasks:\n  1:\n    \"フロア\": 1\n    \"フロア \": 1\n"),
			want: "重複",
		},
		{
			name: "trimmed_duplicate_role_names",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfixed_roles:\n  \"寮長\": [101]\n  \" 寮長\": []\n"),
			want: "重複",
		},
		{
			name: "quoted_floor_key",
			raw:  []byte("title: \"a\"\nfloors:\n  \"1\": [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "階キー",
		},
		{
			name: "quoted_room_int",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [\"101\"]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "書式が不正",
		},
		{
			name: "leading_zero_room_int",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [0101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "書式が不正",
		},
		{
			name: "signed_room_int",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [+101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "書式が不正",
		},
		{
			name: "underscore_room_int",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [1_01]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "書式が不正",
		},
		{
			name: "hex_room_int",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [0x65]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "書式が不正",
		},
		{
			name: "quoted_task_count",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: \"1\"\n"),
			want: "引用符なしの整数",
		},
		{
			name: "negative_task_count",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: -1\n"),
			want: "不正",
		},
		{
			name: "map_on_list_field",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfacilities: {}\nvacant_rooms: {}\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "配列",
		},
		{
			name: "list_on_map_field",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfixed_roles: []\nfloor_tasks: []\n"),
			want: "マッピング",
		},
		{
			name: "cross_floor_range",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [\"101..205\"]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "同じ階",
		},
		{
			name: "inverted_range",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [\"110..101\"]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "開始番号",
		},
		{
			name: "out_of_range_room_100",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [100]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "範囲外",
		},
		{
			name: "wrong_floor_room",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [201]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "1 階に配置できません",
		},
		{
			name: "over_60_rooms",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [\"101..161\"]\nfloor_tasks:\n  1:\n    t: auto\n"),
			want: "1ページ上限",
		},
		{
			name: "overlap_fac_vacant_fixed",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102, 103]\nfacilities: [101]\nvacant_rooms: [101]\nfixed_roles:\n  r1: [101, 102]\n  r2: [102]\nfloor_tasks:\n  1:\n    t: auto\n"),
			want: "両方に",
		},
		{
			name: "role_task_name_collision",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\nfixed_roles:\n  寮長: [101]\nfloor_tasks:\n  1:\n    寮長: 1\n"),
			want: "重複しています",
		},
		{
			name: "orphan_rooms_missing_floor_tasks",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\n"),
			want: "101, 102",
		},
		{
			name: "multiple_auto",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\nfloor_tasks:\n  1:\n    t1: auto\n    t2: auto\n"),
			want: "auto が複数",
		},
		{
			name: "quota_overflow_with_auto",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\nfloor_tasks:\n  1:\n    t1: 3\n    t2: auto\n"),
			want: "超えています",
		},
		{
			name: "quota_mismatch_without_auto",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 102]\nfloor_tasks:\n  1:\n    t1: 1\n"),
			want: "一致しません",
		},
		{
			name: "unknown_floor_in_floor_tasks",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t1: 1\n  2:\n    t2: 1\n"),
			want: "存在しない階",
		},
		{
			name: "duplicate_floor_key_and_empty_floor",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\n  1: [102]\n  2: []\n  3: 301\nfloor_tasks:\n  1:\n    t1: 1\n  1:\n    t2: 1\n"),
			want: "重複",
		},
		{
			name: "empty_floors_map_and_non_map",
			raw:  []byte("title: \"a\"\nfloors: {}\n"),
			want: "少なくとも1つの階",
		},
		{
			name: "floors_not_map",
			raw:  []byte("title: \"a\"\nfloors: [101]\n"),
			want: "マッピング",
		},
		{
			name: "non_string_top_key",
			raw:  []byte("123: \"a\"\ntitle: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: 1\n"),
			want: "最上位キー",
		},
		{
			name: "duplicate_rooms_in_sections",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101, 101, 102]\nfacilities: [101, 101, 199]\nvacant_rooms: [102, 102, 198]\nfixed_roles:\n  r1: [101, 101, 102, 197]\n  r2: 101\nfloor_tasks:\n  1:\n    t1: [1]\n    t2: true\n"),
			want: "重複",
		},
		{
			name: "non_map_floor_tasks_entry",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1: [1]\n"),
			want: "マッピング形式",
		},
		{
			name: "non_string_task_key_and_role_key",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfixed_roles:\n  10: [101]\nfloor_tasks:\n  1:\n    10: 1\n"),
			want: "文字列",
		},
		{
			name: "non_string_auto_word",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  1:\n    t: manual\n"),
			want: "auto",
		},
		{
			name: "quoted_auto_is_valid_but_bad_floor_key_in_tasks",
			raw:  []byte("title: \"a\"\nfloors:\n  1: [101]\nfloor_tasks:\n  \"1\":\n    t: 1\n"),
			want: "階キー",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadBytes(tc.raw)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestValidationErrorFormatting(t *testing.T) {
	cases := []ValidationError{
		{Path: "p", Line: 1, Col: 2, Message: "m"},
		{Path: "p", Line: 1, Message: "m"},
		{Path: "p", Message: "m"},
		{Line: 1, Col: 2, Message: "m"},
		{Line: 1, Message: "m"},
		{Message: "m"},
	}
	for _, e := range cases {
		if e.Error() == "" {
			t.Fatal("empty Error()")
		}
	}
	if (ValidationErrors(nil)).Error() != "" {
		t.Fatal("empty ValidationErrors should return empty string")
	}
}

func TestParseRoomSpecDirect(t *testing.T) {
	if _, errs := ParseRoomSpec(nil, "p"); len(errs) == 0 {
		t.Fatal("expected error for nil node")
	}
	if _, errs := ParseRoomSpec(&yaml.Node{Kind: yaml.SequenceNode}, "p"); len(errs) == 0 {
		t.Fatal("expected error for sequence node")
	}
	if _, errs := ParseRoomSpec(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}, "p"); len(errs) == 0 {
		t.Fatal("expected error for bool node")
	}
	if _, errs := ParseRoomSpec(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "100..105"}, "p"); len(errs) == 0 {
		t.Fatal("expected error for 100..105")
	}
}
