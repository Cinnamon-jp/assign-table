package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"assign.table/internal/pdf"
)

var version = "dev"

const usageText = `使い方:
  .\assign-table.exe validate            input.yaml と history.json を検証します
  .\assign-table.exe generate [--seed N] 割り当て表（output.pdf）と履歴（history.json）を生成します
  .\assign-table.exe version             バージョン情報を表示します
  .\assign-table.exe license             同梱フォントのライセンス（SIL OFL 1.1）を表示します
  .\assign-table.exe -h                  このヘルプを表示します
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	restore := initConsole()
	defer restore()

	if len(args) == 0 {
		fmt.Fprintln(stderr, "エラー: サブコマンドを指定してください。")
		fmt.Fprint(stderr, usageText)
		return 2
	}

	cmd := args[0]
	rest := args[1:]

	if cmd == "-h" || cmd == "--help" {
		fmt.Fprint(stdout, usageText)
		return 0
	}

	switch cmd {
	case "validate":
		if code, ok := parseNoArgSubcommand("validate", rest, stdout, stderr); !ok {
			return code
		}
		return RunValidate(".", stdout, stderr)

	case "generate":
		fs := flag.NewFlagSet("generate", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		seedVal := fs.Int64("seed", 0, "乱数シード")
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(stdout, usageText)
				return 0
			}
			fmt.Fprintln(stderr, "エラー: generate のオプション指定が不正です（--seed には整数を指定してください）。")
			fmt.Fprint(stderr, usageText)
			return 2
		}
		if fs.NArg() > 0 {
			fmt.Fprintf(stderr, "エラー: 余分な引数があります: %v\n", fs.Args())
			fmt.Fprint(stderr, usageText)
			return 2
		}
		var seedPtr *int64
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "seed" {
				v := *seedVal
				seedPtr = &v
			}
		})
		return RunGenerate(".", seedPtr, time.Now, stdout, stderr)

	case "version":
		if code, ok := parseNoArgSubcommand("version", rest, stdout, stderr); !ok {
			return code
		}
		fmt.Fprintln(stdout, version)
		return 0

	case "license":
		if code, ok := parseNoArgSubcommand("license", rest, stdout, stderr); !ok {
			return code
		}
		fmt.Fprint(stdout, pdf.LicenseText())
		return 0

	default:
		fmt.Fprintf(stderr, "エラー: 不明なコマンド %q です。\n", cmd)
		fmt.Fprint(stderr, usageText)
		return 2
	}
}

func parseNoArgSubcommand(name string, rest []string, stdout, stderr io.Writer) (int, bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)
			return 0, false
		}
		fmt.Fprintf(stderr, "エラー: %s に不正なオプションが指定されました。\n", name)
		fmt.Fprint(stderr, usageText)
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "エラー: %s に余分な引数があります: %v\n", name, fs.Args())
		fmt.Fprint(stderr, usageText)
		return 2, false
	}
	return 0, true
}
