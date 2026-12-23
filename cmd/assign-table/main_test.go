package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"assign.table/internal/history"
)

func copyFixtureInput(t *testing.T, dir string) {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "input.valid.yaml")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "input.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func withTempCWD(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(orig)
	})
}

func TestCLISubcommandExitMatrix(t *testing.T) {
	dir := t.TempDir()
	copyFixtureInput(t, dir)
	withTempCWD(t, dir)

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{"no_args", nil, 2, "", `.\assign-table.exe validate`},
		{"help_short", []string{"-h"}, 0, `.\assign-table.exe generate`, ""},
		{"help_long", []string{"--help"}, 0, `.\assign-table.exe validate`, ""},
		{"unknown_cmd_help", []string{"help"}, 2, "", "不明なコマンド"},
		{"unknown_cmd", []string{"unknown"}, 2, "", "不明なコマンド"},
		{"version", []string{"version"}, 0, "dev", ""},
		{"version_help", []string{"version", "-h"}, 0, "使い方:", ""},
		{"version_extra", []string{"version", "extra"}, 2, "", "余分な引数"},
		{"version_bad_flag", []string{"version", "--bad"}, 2, "", "不正なオプション"},
		{"license", []string{"license"}, 0, "SIL OPEN FONT LICENSE", ""},
		{"license_help", []string{"license", "-h"}, 0, "使い方:", ""},
		{"license_extra", []string{"license", "extra"}, 2, "", "余分な引数"},
		{"validate_help", []string{"validate", "-h"}, 0, "使い方:", ""},
		{"validate_extra", []string{"validate", "extra"}, 2, "", "余分な引数"},
		{"validate_bad_flag", []string{"validate", "--bad"}, 2, "", "不正なオプション"},
		{"validate_ok", []string{"validate"}, 0, "検証に成功しました", ""},
		{"generate_help", []string{"generate", "-h"}, 0, "使い方:", ""},
		{"generate_bad_seed", []string{"generate", "--seed", "abc"}, 2, "", "オプション指定が不正"},
		{"generate_extra", []string{"generate", "extra"}, 2, "", "余分な引数"},
		{"generate_seed_zero", []string{"generate", "--seed", "0"}, 0, "シード: 0", ""},
		{"generate_no_seed", []string{"generate"}, 0, "割り当て表の生成が完了しました", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("code=%d, want %d\nstdout=%s\nstderr=%s", code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantOut != "" && !strings.Contains(stdout.String(), tc.wantOut) {
				t.Fatalf("stdout=%q, want %q", stdout.String(), tc.wantOut)
			}
			if tc.wantErr != "" && !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("stderr=%q, want %q", stderr.String(), tc.wantErr)
			}
		})
	}
}

func TestE2EMissingInputAndHints(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "input.yaml.txt"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := RunValidate(dir, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("code=%d, want 1", code)
	}
	msg := stderr.String()
	absExpected, _ := filepath.Abs(filepath.Join(dir, "input.yaml"))
	if !strings.Contains(msg, absExpected) || !strings.Contains(msg, "config.yaml") || !strings.Contains(msg, "input.yaml.txt") {
		t.Fatalf("missing expected path/hints in stderr:\n%s", msg)
	}
}

func TestE2EFirstRunFiveRoundsTrimAndBackup(t *testing.T) {
	dir := t.TempDir()
	copyFixtureInput(t, dir)
	now := func() time.Time { return time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC) }

	// First validate without history.json
	var valOut, valErr bytes.Buffer
	if code := RunValidate(dir, &valOut, &valErr); code != 0 {
		t.Fatalf("validate code=%d, stderr=%s", code, valErr.String())
	}
	if !strings.Contains(valOut.String(), "初回実行") {
		t.Fatalf("expected first-run notice in validate stdout:\n%s", valOut.String())
	}

	// 5 sequential runs
	var prevHistBytes []byte
	for i := 0; i < 5; i++ {
		var stdout, stderr bytes.Buffer
		seed := int64(i)
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("round %d RunGenerate failed: code=%d, stderr=%s", i+1, code, stderr.String())
		}
		if i > 0 {
			bakBytes, err := os.ReadFile(filepath.Join(dir, "history.json.bak"))
			if err != nil {
				t.Fatalf("round %d missing .bak: %v", i+1, err)
			}
			if string(bakBytes) != string(prevHistBytes) {
				t.Fatalf("round %d .bak mismatch", i+1)
			}
		}
		var err error
		prevHistBytes, err = os.ReadFile(filepath.Join(dir, "history.json"))
		if err != nil {
			t.Fatal(err)
		}
	}

	h, err := history.Load(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Rounds) != 4 || h.Rounds[0].Round != 2 || h.Rounds[3].Round != 5 || h.NextRound != 6 {
		t.Fatalf("unexpected history after 5 runs: %+v", h)
	}
	if h.Rounds[0].Seed != 1 {
		t.Fatalf("unexpected seed on round 2: %d", h.Rounds[0].Seed)
	}
	if _, err := os.Stat(filepath.Join(dir, "output.pdf")); err != nil {
		t.Fatalf("output.pdf missing: %v", err)
	}
}

func TestE2EDriftCorruptHistoryAndLockedOutput(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC) }

	t.Run("drift_warning_exits_0_and_auto_zero_notice", func(t *testing.T) {
		dir := t.TempDir()
		yaml1 := `
title: "第1回"
floors:
  1: [101, 102, 103]
floor_tasks:
  1:
    掃除A: 2
    自室清掃: auto
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yaml1), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		seed := int64(1)
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("run 1 failed: %s", stderr.String())
		}

		// Update config: move 103 to vacant_rooms -> auto becomes 0, drift warning on 103
		yaml2 := `
title: "第2回"
floors:
  1: [101, 102, 103]
vacant_rooms: [103]
floor_tasks:
  1:
    掃除A: 2
    自室清掃: auto
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yaml2), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("run 2 failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "警告:") || !strings.Contains(stderr.String(), "103") {
			t.Fatalf("expected drift warning in stderr:\n%s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "auto = 0 人") {
			t.Fatalf("expected auto=0 notice in stdout:\n%s", stdout.String())
		}
	})

	t.Run("corrupt_legacy_history_rejected_without_overwrite", func(t *testing.T) {
		dir := t.TempDir()
		copyFixtureInput(t, dir)
		legacy := []byte(`{"103": {"フロア": 5}}`)
		histPath := filepath.Join(dir, "history.json")
		if err := os.WriteFile(histPath, legacy, 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunGenerate(dir, nil, now, &stdout, &stderr); code != 1 {
			t.Fatalf("code=%d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "history.json") {
			t.Fatalf("expected history.json error in stderr: %s", stderr.String())
		}
		after, _ := os.ReadFile(histPath)
		if string(after) != string(legacy) {
			t.Fatal("legacy history.json was overwritten")
		}
	})

	t.Run("non_writable_output_pdf_leaves_history_untouched", func(t *testing.T) {
		dir := t.TempDir()
		copyFixtureInput(t, dir)
		histPath := filepath.Join(dir, "history.json")
		origHist := []byte(`{"schema_version":1,"window_size":4,"next_round":1,"rounds":[]}`)
		if err := os.WriteFile(histPath, origHist, 0o644); err != nil {
			t.Fatal(err)
		}
		// Directory at output.pdf forces open failure
		if err := os.Mkdir(filepath.Join(dir, "output.pdf"), 0o755); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunGenerate(dir, nil, now, &stdout, &stderr); code != 1 {
			t.Fatalf("code=%d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "output.pdf") {
			t.Fatalf("expected output.pdf error in stderr: %s", stderr.String())
		}
		after, _ := os.ReadFile(histPath)
		if string(after) != string(origHist) {
			t.Fatal("history.json was modified despite output.pdf failure")
		}
	})
}

func TestE2EExcludedRoomsWarningsAndSummaries(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) }

	t.Run("active_exclusion_zero_overrides_no_history", func(t *testing.T) {
		dir := t.TempDir()
		yamlText := `
title: "除外0上書き"
floors:
  1: [101, 102, 103]
excluded_rooms: [103]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    掃除: 1
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunValidate(dir, &stdout, &stderr); code != 0 {
			t.Fatalf("validate code=%d stderr=%s", code, stderr.String())
		}
		errOut := stderr.String()
		if !strings.Contains(errOut, "警告: excluded_rooms（一時的な除外用）に 1 室が設定されています: 103") {
			t.Fatalf("missing active-exclusion warning:\n%s", errOut)
		}
		if !strings.Contains(errOut, "excluded_rooms を空に戻してください") {
			t.Fatalf("missing clear reminder:\n%s", errOut)
		}
		if strings.Contains(errOut, "上書きされています") {
			t.Fatalf("unexpected override sub-list:\n%s", errOut)
		}
		if !strings.Contains(stdout.String(), "階数: 1 階 / 総部屋数: 3 室 / 施設: 0 室 / 空室: 0 室 / 一時除外: 1 室 / 固定役職: 1 室（1 役職） / 通常割当対象: 1 室") {
			t.Fatalf("unexpected reconciled validate stdout:\n%s", stdout.String())
		}
	})

	t.Run("partial_and_zero_remaining_overrides_declaration_order_and_summary", func(t *testing.T) {
		dir := t.TempDir()
		yamlText := `
title: "役職上書き"
floors:
  1: ["101..106"]
facilities: [106]
excluded_rooms: [102, 103, 104, 105]
fixed_roles:
  役職B: [103, 101]
  役職A: [102]
floor_tasks:
  1:
    掃除: 0
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		seed := int64(5)
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("generate code=%d stderr=%s", code, stderr.String())
		}
		wantErr := "警告: excluded_rooms（一時的な除外用）に 4 室が設定されています: 102, 103, 104, 105\n" +
			"  ※ 一時期間（学級閉鎖など）が終わったら excluded_rooms を空に戻してください。\n" +
			"  ※ 以下の固定役職（fixed_roles）の部屋が一時除外で上書きされています:\n" +
			"    - 役職B: 103（有効 1 室）\n" +
			"    - 役職A: 102（有効 0 室・逆引きシート省略）\n"
		if stderr.String() != wantErr {
			t.Fatalf("stderr mismatch:\ngot:\n%q\nwant:\n%q", stderr.String(), wantErr)
		}
		if !strings.Contains(stdout.String(), "階数: 1 階 / 総部屋数: 6 室 / 施設: 1 室 / 空室: 0 室 / 一時除外: 4 室 / 固定役職: 1 室（2 役職、うち有効 0 室: 1 役職） / 通常割当対象: 0 室") {
			t.Fatalf("unexpected generate reconciled stdout:\n%s", stdout.String())
		}
	})

	t.Run("separator_with_drift_and_carry_over_round", func(t *testing.T) {
		dir := t.TempDir()
		yaml1 := `
title: "第1回"
floors:
  1: [101, 102, 103]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    掃除: 2
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yaml1), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		seed := int64(1)
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("run 1 failed: %s", stderr.String())
		}
		// 6-key generate stdout must not contain 一時除外.
		if strings.Contains(stdout.String(), "一時除外") {
			t.Fatalf("6-key generate stdout unexpectedly contains 一時除外:\n%s", stdout.String())
		}
		// 6-key validate stdout contains 一時除外: 0 室 and 通常割当対象.
		stdout.Reset()
		stderr.Reset()
		if code := RunValidate(dir, &stdout, &stderr); code != 0 {
			t.Fatalf("6-key validate failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "一時除外: 0 室") || !strings.Contains(stdout.String(), "通常割当対象: 2 室") {
			t.Fatalf("6-key validate stdout missing reconciled fields:\n%s", stdout.String())
		}

		// Round 2: exclude 101 (寮長) and 103 -> both active-exclusion and DetectDrift fire.
		yaml2 := `
title: "第2回"
floors:
  1: [101, 102, 103]
excluded_rooms: [101, 103]
fixed_roles:
  寮長: [101]
floor_tasks:
  1:
    掃除: 1
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yaml2), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("run 2 failed: %s", stderr.String())
		}
		if !strings.Contains(stderr.String(), "\n\n警告: 前回の履歴") {
			t.Fatalf("expected blank line separator before drift warning, got:\n%q", stderr.String())
		}
		if !strings.Contains(stderr.String(), "寮長: 101（有効 0 室・逆引きシート省略）") {
			t.Fatalf("missing zero-remaining override line:\n%s", stderr.String())
		}

		// Round 3: unchanged carry-over -> 0 drift warnings, active-exclusion warning still printed.
		stdout.Reset()
		stderr.Reset()
		if code := RunGenerate(dir, &seed, now, &stdout, &stderr); code != 0 {
			t.Fatalf("run 3 failed: %s", stderr.String())
		}
		if strings.Contains(stderr.String(), "警告: 前回の履歴") {
			t.Fatalf("unexpected drift warning on carry-over:\n%s", stderr.String())
		}
		if !strings.Contains(stderr.String(), "警告: excluded_rooms（一時的な除外用）に 2 室が設定されています: 101, 103") {
			t.Fatalf("expected active-exclusion warning on carry-over:\n%s", stderr.String())
		}
	})

	t.Run("warnings_suppressed_on_stage1_or_history_error", func(t *testing.T) {
		dir := t.TempDir()
		badYAML := `
title: "不足"
floors:
  1: [101, 102]
excluded_rooms: [101]
floor_tasks:
  1:
    掃除: 2
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(badYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunValidate(dir, &stdout, &stderr); code != 1 {
			t.Fatalf("stage 1 error code=%d, want 1", code)
		}
		if strings.Contains(stderr.String(), "警告: excluded_rooms") {
			t.Fatalf("active-exclusion warning must be skipped on stage 1 error:\n%s", stderr.String())
		}

		// Valid config with excluded_rooms, corrupt history.json -> exit 1, no active-exclusion warning.
		goodYAML := `
title: "ok"
floors:
  1: [101, 102]
excluded_rooms: [101]
floor_tasks:
  1:
    掃除: 1
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(goodYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte("{bad"), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunGenerate(dir, nil, now, &stdout, &stderr); code != 1 {
			t.Fatalf("corrupt history error code=%d, want 1", code)
		}
		if strings.Contains(stderr.String(), "警告: excluded_rooms") {
			t.Fatalf("active-exclusion warning must be skipped on history load error:\n%s", stderr.String())
		}
	})
}

func TestE2EAllFloorsSummaryNormalAndError(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) }

	t.Run("normal_exit_shows_all_floors", func(t *testing.T) {
		dir := t.TempDir()
		yamlText := `
title: "全階表示正常"
floors:
  1: [101, 102, 103]
  2: [201, 202]
  3: [301, 302]
  4: [401]
facilities: [401]
floor_tasks:
  1:
    掃除A: 1
    自室清掃: auto
  2:
    掃除B: 2
    自室清掃: auto
  3:
    掃除C: 2
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}

		for _, mode := range []string{"validate", "generate"} {
			t.Run(mode, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				var code int
				if mode == "validate" {
					code = RunValidate(dir, &stdout, &stderr)
				} else {
					seed := int64(1)
					code = RunGenerate(dir, &seed, now, &stdout, &stderr)
				}
				if code != 0 {
					t.Fatalf("%s code=%d stderr=%s", mode, code, stderr.String())
				}
				out := stdout.String()
				for _, want := range []string{
					"各階の割り当て状況:",
					"1階: 割当対象 3 室 / 明示タスク 1 人 / 自室清掃: auto = 2 人",
					"2階: 割当対象 2 室 / 明示タスク 2 人 / 自室清掃: auto = 0 人（注意: 0人のため逆引きシートには表示されません）",
					"3階: 割当対象 2 室 / 明示タスク 2 人（auto なし・一致）",
					"4階: 割当対象 0 室（割り当て対象なし）",
				} {
					if !strings.Contains(out, want) {
						t.Fatalf("%s stdout missing %q:\n%s", mode, want, out)
					}
				}
			})
		}
	})

	t.Run("validation_error_shows_all_floors_on_stderr", func(t *testing.T) {
		dir := t.TempDir()
		yamlText := `
title: "全階表示エラー"
floors:
  1: [101, 102]
  2: [201, 202]
  3: [301, 302]
  4: [401, 402]
  5: [501, 502]
  6: [601, 602]
  7: [701, 702]
facilities: [701]
excluded_rooms: [701]
floor_tasks:
  1:
    掃除: 1
    自室清掃: auto
  2:
    掃除: 4
    自室清掃: auto
  3:
    掃除: auto
    別タスク: auto
  4:
    掃除: 3
  5:
    掃除: 1
  7:
    掃除: 1
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunValidate(dir, &stdout, &stderr); code != 1 {
			t.Fatalf("code=%d, want 1", code)
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected empty stdout, got: %s", stdout.String())
		}
		errOut := stderr.String()
		for _, want := range []string{
			"各階の割り当て状況:",
			"1階: 割当対象 2 室 / 明示タスク 1 人 / 自室清掃: auto = 1 人",
			"2階: 割当対象 2 室 / 明示タスク 4 人 / 自室清掃: auto = -2 人（2人不足）",
			"3階: 割当対象 2 室 / 明示タスク 0 人（auto 複数指定エラー）",
			"4階: 割当対象 2 室 / 明示タスク 3 人（auto なし・1人不足）",
			"5階: 割当対象 2 室 / 明示タスク 1 人（auto なし・1人余剰）",
			"6階: 割当対象 2 室（floor_tasks 未定義）",
			"7階: 割当対象 1 室 / 明示タスク 1 人（auto なし・一致）（※重複エラーにより暫定値）",
		} {
			if !strings.Contains(errOut, want) {
				t.Fatalf("stderr missing %q:\n%s", want, errOut)
			}
		}
	})

	t.Run("history_and_output_pdf_errors_show_all_floors_on_stderr", func(t *testing.T) {
		dir := t.TempDir()
		yamlText := `
title: "後段エラー"
floors:
  1: [101, 102]
  2: [201]
floor_tasks:
  1:
    掃除: 1
    自室清掃: auto
  2:
    掃除: 1
`
		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte(yamlText), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte("{bad"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := RunValidate(dir, &stdout, &stderr); code != 1 {
			t.Fatalf("history error validate code=%d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "各階の割り当て状況:") || !strings.Contains(stderr.String(), "2階: 割当対象 1 室 / 明示タスク 1 人（auto なし・一致）") {
			t.Fatalf("expected all floors on history error:\n%s", stderr.String())
		}

		// Fix history.json, block output.pdf with directory.
		if err := os.Remove(filepath.Join(dir, "history.json")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, "output.pdf"), 0o755); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunGenerate(dir, nil, now, &stdout, &stderr); code != 1 {
			t.Fatalf("output.pdf error generate code=%d, want 1", code)
		}
		if !strings.Contains(stderr.String(), "各階の割り当て状況:") || !strings.Contains(stderr.String(), "1階: 割当対象 2 室 / 明示タスク 1 人 / 自室清掃: auto = 1 人") {
			t.Fatalf("expected all floors on output.pdf error:\n%s", stderr.String())
		}
	})

	t.Run("missing_or_syntax_error_omits_floor_summary_heading", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		if code := RunValidate(dir, &stdout, &stderr); code != 1 {
			t.Fatalf("missing input code=%d, want 1", code)
		}
		if strings.Contains(stderr.String(), "各階の割り当て状況:") {
			t.Fatalf("unexpected summary heading on missing input:\n%s", stderr.String())
		}

		if err := os.WriteFile(filepath.Join(dir, "input.yaml"), []byte("title: [\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunValidate(dir, &stdout, &stderr); code != 1 {
			t.Fatalf("syntax error code=%d, want 1", code)
		}
		if strings.Contains(stderr.String(), "各階の割り当て状況:") {
			t.Fatalf("unexpected summary heading on syntax error:\n%s", stderr.String())
		}
	})
}
