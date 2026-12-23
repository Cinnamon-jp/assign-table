package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"assign.table/internal/config"
	"assign.table/internal/history"
	"assign.table/internal/pdf"
	"assign.table/internal/solver"
)

func loadAndInspect(dir string, stderr io.Writer) (*config.ValidatedConfig, []config.FloorSummary, *history.History, int) {
	inputPath := filepath.Join(dir, "input.yaml")
	cfg, summaries, err := config.LoadFileWithSummary(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			absPath, absErr := filepath.Abs(inputPath)
			if absErr != nil {
				absPath = inputPath
			}
			fmt.Fprintf(stderr, "エラー: 設定ファイルが見つかりません: %s\n", absPath)
			if _, stErr := os.Stat(filepath.Join(dir, "config.yaml")); stErr == nil {
				fmt.Fprintln(stderr, "ヒント: 同じフォルダに config.yaml が見つかりました。このツールは input.yaml を読み込みます。")
			}
			if _, stErr := os.Stat(filepath.Join(dir, "input.yaml.txt")); stErr == nil {
				fmt.Fprintln(stderr, "ヒント: 同じフォルダに input.yaml.txt が見つかりました。Windows で拡張子が二重（.txt）になっていないか確認し、ファイル名を input.yaml に変更してください。")
			}
			return nil, nil, nil, 1
		}
		fmt.Fprintf(stderr, "エラー: input.yaml の検証に失敗しました:\n%v\n", err)
		if len(summaries) > 0 {
			fmt.Fprintln(stderr)
			printFloorSummaries(stderr, summaries)
		}
		return nil, summaries, nil, 1
	}

	histPath := filepath.Join(dir, "history.json")
	hist, err := history.Load(histPath)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n", err)
		if len(summaries) > 0 {
			fmt.Fprintln(stderr)
			printFloorSummaries(stderr, summaries)
		}
		return nil, summaries, nil, 1
	}

	printExcludedWarnings(stderr, cfg)

	if warnings := history.DetectDrift(cfg, hist); len(warnings) > 0 {
		if len(cfg.ExcludedRooms) > 0 {
			fmt.Fprintln(stderr)
		}
		fmt.Fprintln(stderr, "警告: 前回の履歴（history.json）と現在の設定に差異があります:")
		for _, w := range warnings {
			fmt.Fprintf(stderr, "  - %s\n", w)
		}
		fmt.Fprintln(stderr, "※ 学期の切り替えなどで履歴をリセットしたい場合は、history.json（必要なら history.json.bak も）を手動で削除してから再実行してください。このまま続行します。")
	}

	return cfg, summaries, hist, 0
}

func joinRooms(rooms []int) string {
	parts := make([]string, len(rooms))
	for i, r := range rooms {
		parts[i] = strconv.Itoa(r)
	}
	return strings.Join(parts, ", ")
}

func printExcludedWarnings(stderr io.Writer, cfg *config.ValidatedConfig) {
	if len(cfg.ExcludedRooms) == 0 {
		return
	}
	fmt.Fprintf(stderr, "警告: excluded_rooms（一時的な除外用）に %d 室が設定されています: %s\n",
		len(cfg.ExcludedRooms), joinRooms(cfg.ExcludedRooms))
	fmt.Fprintln(stderr, "  ※ 一時期間（学級閉鎖など）が終わったら excluded_rooms を空に戻してください。")
	if len(cfg.OverriddenFixedRoles) > 0 {
		remByRole := make(map[string]int, len(cfg.FixedRoles))
		for _, role := range cfg.FixedRoles {
			remByRole[role.Name] = len(role.Rooms)
		}
		fmt.Fprintln(stderr, "  ※ 以下の固定役職（fixed_roles）の部屋が一時除外で上書きされています:")
		for _, ov := range cfg.OverriddenFixedRoles {
			rem := remByRole[ov.RoleName]
			if rem == 0 {
				fmt.Fprintf(stderr, "    - %s: %s（有効 0 室・逆引きシート省略）\n", ov.RoleName, joinRooms(ov.Rooms))
			} else {
				fmt.Fprintf(stderr, "    - %s: %s（有効 %d 室）\n", ov.RoleName, joinRooms(ov.Rooms), rem)
			}
		}
	}
}

func printRoomSummary(w io.Writer, cfg *config.ValidatedConfig) {
	fixedCount := 0
	zeroRoles := 0
	for _, r := range cfg.FixedRoles {
		fixedCount += len(r.Rooms)
		if len(r.Rooms) == 0 {
			zeroRoles++
		}
	}
	poolCount := 0
	for _, fc := range cfg.Floors {
		poolCount += len(cfg.PoolRooms(fc.Floor))
	}
	roleSuffix := fmt.Sprintf("（%d 役職）", len(cfg.FixedRoles))
	if zeroRoles > 0 {
		roleSuffix = fmt.Sprintf("（%d 役職、うち有効 0 室: %d 役職）", len(cfg.FixedRoles), zeroRoles)
	}
	fmt.Fprintf(w, "階数: %d 階 / 総部屋数: %d 室 / 施設: %d 室 / 空室: %d 室 / 一時除外: %d 室 / 固定役職: %d 室%s / 通常割当対象: %d 室\n",
		len(cfg.Floors), len(cfg.AllRooms()), len(cfg.FacilityRooms), len(cfg.VacantRooms), len(cfg.ExcludedRooms), fixedCount, roleSuffix, poolCount)
}

func printFloorSummaries(w io.Writer, summaries []config.FloorSummary) {
	if len(summaries) == 0 {
		return
	}
	fmt.Fprintln(w, "各階の割り当て状況:")
	for _, fs := range summaries {
		suffix := ""
		if fs.HasPartitionErr {
			suffix = "（※重複エラーにより暫定値）"
		}
		switch {
		case !fs.HasFloorTasks && fs.PoolCount == 0:
			fmt.Fprintf(w, "  - %d階: 割当対象 0 室（割り当て対象なし）%s\n", fs.Floor, suffix)
		case !fs.HasFloorTasks && fs.PoolCount > 0:
			fmt.Fprintf(w, "  - %d階: 割当対象 %d 室（floor_tasks 未定義）%s\n", fs.Floor, fs.PoolCount, suffix)
		case fs.MultipleAuto:
			fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人（auto 複数指定エラー）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, suffix)
		case fs.HasAuto:
			switch {
			case fs.AutoCount > 0:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人 / %s: auto = %d 人%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, fs.AutoTaskName, fs.AutoCount, suffix)
			case fs.AutoCount == 0:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人 / %s: auto = 0 人（注意: 0人のため逆引きシートには表示されません）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, fs.AutoTaskName, suffix)
			default:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人 / %s: auto = %d 人（%d人不足）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, fs.AutoTaskName, fs.AutoCount, -fs.AutoCount, suffix)
			}
		default:
			switch {
			case fs.ExplicitSum == fs.PoolCount:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人（auto なし・一致）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, suffix)
			case fs.ExplicitSum > fs.PoolCount:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人（auto なし・%d人不足）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, fs.ExplicitSum-fs.PoolCount, suffix)
			default:
				fmt.Fprintf(w, "  - %d階: 割当対象 %d 室 / 明示タスク %d 人（auto なし・%d人余剰）%s\n", fs.Floor, fs.PoolCount, fs.ExplicitSum, fs.PoolCount-fs.ExplicitSum, suffix)
			}
		}
	}
}

// RunValidate validates input.yaml and inspects history.json inside dir.
func RunValidate(dir string, stdout, stderr io.Writer) int {
	cfg, summaries, hist, code := loadAndInspect(dir, stderr)
	if code != 0 {
		return code
	}

	fmt.Fprintln(stdout, "設定ファイル（input.yaml）の検証に成功しました。")
	fmt.Fprintf(stdout, "タイトル: %s\n", cfg.Title)
	printRoomSummary(stdout, cfg)
	printFloorSummaries(stdout, summaries)
	if len(hist.Rounds) == 0 {
		fmt.Fprintln(stdout, "履歴: history.json なし（初回実行として扱われます）")
	} else {
		fmt.Fprintf(stdout, "履歴: %d ラウンド読み込み済み（次回ラウンド: %d）\n", len(hist.Rounds), hist.NextRound)
	}
	return 0
}

// RunGenerate solves assignments, builds and renders output.pdf, and commits history.json.
func RunGenerate(dir string, seedOpt *int64, now func() time.Time, stdout, stderr io.Writer) int {
	cfg, summaries, hist, code := loadAndInspect(dir, stderr)
	if code != 0 {
		return code
	}

	printErrWithSummaries := func(format string, args ...any) int {
		fmt.Fprintf(stderr, format, args...)
		if len(summaries) > 0 {
			fmt.Fprintln(stderr)
			printFloorSummaries(stderr, summaries)
		}
		return 1
	}

	var seed int64
	if seedOpt != nil {
		seed = *seedOpt
	} else {
		var err error
		seed, err = solver.DefaultSeed()
		if err != nil {
			return printErrWithSummaries("エラー: %v\n", err)
		}
	}

	res, err := solver.Solve(cfg, hist, seed)
	if err != nil {
		return printErrWithSummaries("エラー: 割り当て計算に失敗しました: %v\n", err)
	}

	vm, err := pdf.BuildViewModel(cfg, res)
	if err != nil {
		return printErrWithSummaries("エラー: 出力データの整合性検証に失敗しました: %v\n", err)
	}

	pdfBytes, err := pdf.Render(vm)
	if err != nil {
		return printErrWithSummaries("エラー: PDF の生成に失敗しました: %v\n", err)
	}

	nextHist := hist.Append(cfg.Title, res.Seed, res.RoomTasks, now)
	pdfPath := filepath.Join(dir, "output.pdf")
	histPath := filepath.Join(dir, "history.json")
	if err := history.Commit(pdfPath, histPath, pdfBytes, nextHist); err != nil {
		return printErrWithSummaries("エラー: %v\n", err)
	}

	fmt.Fprintln(stdout, "割り当て表の生成が完了しました。")
	fmt.Fprintf(stdout, "各階ページ数: %d ページ / 逆引き対象階数: %d 階 / ラウンド: %d / シード: %d\n",
		len(vm.FloorPages), len(vm.ReverseSections), nextHist.NextRound-1, res.Seed)
	if len(cfg.ExcludedRooms) > 0 {
		printRoomSummary(stdout, cfg)
	}
	printFloorSummaries(stdout, summaries)
	fmt.Fprintf(stdout, "出力ファイル: %s, %s\n", pdfPath, histPath)
	return 0
}
