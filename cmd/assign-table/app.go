package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"assign.table/internal/config"
	"assign.table/internal/history"
	"assign.table/internal/pdf"
	"assign.table/internal/solver"
)

func loadAndInspect(dir string, stderr io.Writer) (*config.ValidatedConfig, *history.History, int) {
	inputPath := filepath.Join(dir, "input.yaml")
	cfg, err := config.LoadFile(inputPath)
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
			return nil, nil, 1
		}
		fmt.Fprintf(stderr, "エラー: input.yaml の検証に失敗しました:\n%v\n", err)
		return nil, nil, 1
	}

	histPath := filepath.Join(dir, "history.json")
	hist, err := history.Load(histPath)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n", err)
		return nil, nil, 1
	}

	if warnings := history.DetectDrift(cfg, hist); len(warnings) > 0 {
		fmt.Fprintln(stderr, "警告: 前回の履歴（history.json）と現在の設定に差異があります:")
		for _, w := range warnings {
			fmt.Fprintf(stderr, "  - %s\n", w)
		}
		fmt.Fprintln(stderr, "※ 学期の切り替えなどで履歴をリセットしたい場合は、history.json（必要なら history.json.bak も）を手動で削除してから再実行してください。このまま続行します。")
	}

	return cfg, hist, 0
}

func printAutoSummary(w io.Writer, cfg *config.ValidatedConfig) {
	for _, fc := range cfg.Floors {
		for _, tq := range fc.Tasks {
			if tq.IsAuto {
				if tq.Count == 0 {
					fmt.Fprintf(w, "  - %d階 %s: auto = 0 人（注意: 0人のため逆引きシートには表示されません）\n", fc.Floor, tq.Name)
				} else {
					fmt.Fprintf(w, "  - %d階 %s: auto = %d 人\n", fc.Floor, tq.Name, tq.Count)
				}
			}
		}
	}
}

// RunValidate validates input.yaml and inspects history.json inside dir.
func RunValidate(dir string, stdout, stderr io.Writer) int {
	cfg, hist, code := loadAndInspect(dir, stderr)
	if code != 0 {
		return code
	}

	fixedCount := 0
	for _, r := range cfg.FixedRoles {
		fixedCount += len(r.Rooms)
	}

	fmt.Fprintln(stdout, "設定ファイル（input.yaml）の検証に成功しました。")
	fmt.Fprintf(stdout, "タイトル: %s\n", cfg.Title)
	fmt.Fprintf(stdout, "階数: %d 階 / 総部屋数: %d 室 / 施設: %d 室 / 空室: %d 室 / 固定役職: %d 室（%d 役職）\n",
		len(cfg.Floors), len(cfg.AllRooms()), len(cfg.FacilityRooms), len(cfg.VacantRooms), fixedCount, len(cfg.FixedRoles))
	fmt.Fprintln(stdout, "auto タスクの算出人数:")
	printAutoSummary(stdout, cfg)
	if len(hist.Rounds) == 0 {
		fmt.Fprintln(stdout, "履歴: history.json なし（初回実行として扱われます）")
	} else {
		fmt.Fprintf(stdout, "履歴: %d ラウンド読み込み済み（次回ラウンド: %d）\n", len(hist.Rounds), hist.NextRound)
	}
	return 0
}

// RunGenerate solves assignments, builds and renders output.pdf, and commits history.json.
func RunGenerate(dir string, seedOpt *int64, now func() time.Time, stdout, stderr io.Writer) int {
	cfg, hist, code := loadAndInspect(dir, stderr)
	if code != 0 {
		return code
	}

	var seed int64
	if seedOpt != nil {
		seed = *seedOpt
	} else {
		var err error
		seed, err = solver.DefaultSeed()
		if err != nil {
			fmt.Fprintf(stderr, "エラー: %v\n", err)
			return 1
		}
	}

	res, err := solver.Solve(cfg, hist, seed)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: 割り当て計算に失敗しました: %v\n", err)
		return 1
	}

	vm, err := pdf.BuildViewModel(cfg, res)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: 出力データの整合性検証に失敗しました: %v\n", err)
		return 1
	}

	pdfBytes, err := pdf.Render(vm)
	if err != nil {
		fmt.Fprintf(stderr, "エラー: PDF の生成に失敗しました: %v\n", err)
		return 1
	}

	nextHist := hist.Append(cfg.Title, res.Seed, res.RoomTasks, now)
	pdfPath := filepath.Join(dir, "output.pdf")
	histPath := filepath.Join(dir, "history.json")
	if err := history.Commit(pdfPath, histPath, pdfBytes, nextHist); err != nil {
		fmt.Fprintf(stderr, "エラー: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "割り当て表の生成が完了しました。")
	fmt.Fprintf(stdout, "各階ページ数: %d ページ / 逆引き対象階数: %d 階 / ラウンド: %d / シード: %d\n",
		len(vm.FloorPages), len(vm.ReverseSections), nextHist.NextRound-1, res.Seed)
	fmt.Fprintln(stdout, "auto タスクの算出人数:")
	printAutoSummary(stdout, cfg)
	fmt.Fprintf(stdout, "出力ファイル: %s, %s\n", pdfPath, histPath)
	return 0
}
