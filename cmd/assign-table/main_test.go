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
