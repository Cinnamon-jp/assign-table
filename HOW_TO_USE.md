# assign-table 使い方ガイド

`assign-table` は、寮の部屋ごとの担当割り振り表と、担当箇所ごとの逆引きシートを 1 つの A4 PDF（`output.pdf`）として作成するコマンドラインツールです。直近 4 回分の履歴（`history.json`）をもとに、同じ担当が連続しないよう自動で割り当てを計算します。

---

## 1. 扱うファイル一覧

すべて**コマンドを実行する同じフォルダ（作業フォルダ）**に配置・生成されます。

| ファイル名 | 役割 | 補足 |
| :--- | :--- | :--- |
| `assign-table.exe` | ツール本体（Windows 用） | 日本語フォント内蔵・単体で動作 |
| `input.yaml` | 設定ファイル（**自分で作成・編集**） | `input.yaml.example` をコピーして作成 |
| `output.pdf` | 出力される割り当て表 PDF | `generate` 実行時に生成・上書き |
| `history.json` | 直近 4 回分の割り当て履歴 | 初回 `generate` 時に自動作成 |
| `history.json.bak` | 1 回前の `history.json` のバックアップ | 2 回目以降の `generate` 時に自動作成 |

---

## 2. 初回セットアップ（Windows の場合）

### 2-1. 配布 ZIP の展開
リリース ZIP（`assign-table-*-windows-amd64.zip`）を展開すると、次の 4 ファイルが入っています。

- `assign-table.exe`
- `input.yaml.example`
- `README.txt`
- `OFL.txt`

### 2-2. Windows SmartScreen のブロック解除（初回のみ）
インターネットからダウンロードした `.exe` は、初回実行時に Windows の保護機能でブロックされることがあります。次のどちらかで許可してください。

- **エクスプローラーで解除する**
  1. `assign-table.exe` を右クリック →「プロパティ」を開く
  2. 下部の「セキュリティ」欄の「許可する」にチェックを入れる
  3. 「OK」を押す
- **PowerShell で解除する**
  ```powershell
  Unblock-File .\assign-table.exe
  ```

※ 青い警告画面が出た場合は「詳細情報」→「実行」でも起動できます。

### 2-3. PowerShell の開き方（重要）
`assign-table.exe` は**ダブルクリックで起動しないでください**（引数なしで実行されるため、エラーになってすぐ画面が閉じます）。

1. `assign-table.exe` と `input.yaml` があるフォルダをエクスプローラーで開く
2. フォルダ上部のアドレスバーをクリックし、`powershell` と入力して `Enter` を押す
3. 開いた PowerShell 画面でコマンドを入力する

---

## 3. 設定ファイル（`input.yaml`）の書き方

初回のみ `input.yaml.example` をコピーして `input.yaml` に名前を変更し、メモ帳やテキストエディタで編集します。

### 編集時の必須ルール（メモ帳でのミス防止）
- **文字コードは UTF-8** で保存する（UTF-8 BOM 付きはそのまま読み込めますが、UTF-16 はエラーになります）
- **行頭の字下げ（インデント）は半角スペースのみ**を使う（Tab キーや全角スペースを行頭に入れない）
- **ファイル名が `input.yaml.txt` にならないよう注意する**（エクスプローラーの「ファイル名拡張子」を表示しておくと安全です）
- ファイルサイズは 1 MiB 以下

### スキーマ構成（6 つのトップレベルキー）

```yaml
title: "清掃割り振り表　（2026-12-13 -> 2026-12-17）"

floors:
  1: ["101..149"]
  2: ["201..249"]

facilities:
  - 101
  - "127..133"

vacant_rooms:
  - 149

fixed_roles:
  寮長: [225]
  指導寮生: [111, 201]

floor_tasks:
  1:
    フロア: 2
    トイレ1期(手前): 3
    自室清掃: auto
  2:
    フロア: 6
    自室清掃: auto
```

#### 各項目のルール
- `title`（必須）: PDF の各ページ上部に表示されるタイトル文字列。
- `floors`（必須）: 階番号（`1`〜`99` の引用符なし整数）ごとに全部屋を指定します。
  - 部屋番号は 3 桁〜4 桁の引用符なし整数（`101`〜`9999`、下 2 桁 `01`〜`99`）または同一階の範囲文字列（例: `"101..149"`、`"1001..1049"`）が使えます。
  - **1 階あたりの上限は 60 室**です（A4 1 ページに収めるため）。
- `facilities`（省略可）: 施設・共有設備などの部屋番号。割り当て対象外となり、PDF では空欄になります。
- `vacant_rooms`（省略可）: 空室の部屋番号。`facilities` と同様に割り当て対象外・空欄になりますが、入退居で頻繁に編集しやすいよう項目が分かれています。
- `fixed_roles`（省略可）: 役職名ごとに固定で割り当てる部屋を指定します。空リスト（例: `寮長: []`）も指定でき、その場合は割り当て 0 件として扱われ逆引きシートにも出ません。
  - 同じ部屋を `facilities` / `vacant_rooms` / 複数の `fixed_roles` に重複登録することはできません。
  - `fixed_roles` の役職名と `floor_tasks` のタスク名は重複できません。
- `floor_tasks`（割り当て対象の部屋がある場合は必須）: 階ごとにタスク名と人数を指定します。
  - 人数は `0` 以上の整数、または各階につき 1 つまで `auto` が指定できます。
  - `auto` の人数は「その階の割り当て対象部屋数 − 他のタスクの合計人数」で自動計算されます（`0` 人になる場合も許容され、逆引きシートからは省略されます）。
  - `auto` を使わない場合は、その階のタスク人数合計と割り当て対象部屋数が一致している必要があります。

---

## 4. 週次の基本的な使い方

PowerShell（またはターミナル）で作業フォルダに移動し、次の順に実行します。

### 手順 1: 設定ファイルをチェックする（`validate`）
```powershell
.\assign-table.exe validate
```
- `input.yaml` の書式・部屋番号の整合性・各階の `auto` 人数・`history.json` の状態をチェックして表示します。
- 問題がなければ `設定ファイル（input.yaml）の検証に成功しました。` と表示され、終了コード `0` で終わります。

### 手順 2: 割り当て表 PDF を生成する（`generate`）
```powershell
.\assign-table.exe generate
```
- 直近 4 回分の `history.json` を参照し、連続で同じ担当が重ならないように割り当てを計算します。
- `output.pdf` を先に書き出してから、`history.json` を更新します（既存の `history.json` は `history.json.bak` に退避されます）。
- 成功すると生成ページ数や `auto` 人数、シード値が表示されます。

### 手順 3: `output.pdf` を開いて確認・印刷する
- 各階 1 ページ（1〜30 室は 1 列、31〜60 室は 2 列）の部屋別表に続き、最後に階別・担当別の「逆引きシート」が出力されます。

---

## 5. コマンド一覧と終了コード

### サブコマンド

| コマンド | 説明 |
| :--- | :--- |
| `.\assign-table.exe validate` | `input.yaml` と `history.json` を検証し、サマリーを表示します |
| `.\assign-table.exe generate` | 割り当てを計算し、`output.pdf` と `history.json` を出力します |
| `.\assign-table.exe generate --seed 12345` | 指定した整数シードで再現可能な割り当てを生成します（`0` も指定可） |
| `.\assign-table.exe version` | ビルドバージョンを表示します |
| `.\assign-table.exe license` | 同梱フォント（Noto Serif JP）のライセンス（SIL OFL 1.1）を表示します |
| `.\assign-table.exe -h` | 使い方のヘルプを表示します（各サブコマンド後ろの `-h` も可） |

### 終了コード

| コード | 意味 |
| :--- | :--- |
| `0` | 正常終了（設定変更の警告が出た場合や `-h` 表示も含む） |
| `1` | 設定・履歴の検証エラー、または `output.pdf` / `history.json` の読み書きエラー |
| `2` | サブコマンド未指定・不明なコマンド・不正なオプション・余分な引数 |

---

## 6. ソースから実行・ビルドする場合（開発者向け）

Go（`go 1.27.5` 以降）がインストールされた環境では、リポジトリルートから直接実行・ビルドできます。

```bash
cp input.yaml.example input.yaml
go run ./cmd/assign-table validate
go run ./cmd/assign-table generate
```

Windows 用バイナリのクロスコンパイル:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=dev" -o assign-table.exe ./cmd/assign-table
```

---

## 7. よくあるトラブルと対処方法

### 「output.pdf が他のアプリで開かれています。閉じてから再実行してください。」と出た
Microsoft Edge や Adobe Acrobat などで前回の `output.pdf` を開いたまま `generate` を実行すると、Windows のファイルロックにより上書きできません。
- PDF ビューアを閉じてから `.\assign-table.exe generate` を再実行してください。
- `output.pdf` の書き込みに失敗した場合、`history.json` は一切変更されないため安全です。

### 「設定ファイルが見つかりません」と出た
- PowerShell を**作業フォルダ以外の場所**から開いていないか確認してください。
- ファイル名が `config.yaml` や `input.yaml.txt` になっていないか確認し、正しいファイル名 `input.yaml` に変更してください。

### 部屋・空室・タスク名を変えたら「前回の履歴と現在の設定に差異があります」と警告が出た
- 学期途中の入退居やタスク名変更であれば、そのまま続行しても問題ありません（一致する履歴だけを使って計算し、終了コード `0` で完了します）。
- 新学期などで履歴をリセットしたい場合は、`history.json` と `history.json.bak` を削除してから再実行してください。

### 直前の 1 回だけやり直したい（ロールバック）
`generate` を実行した直後にタイトルの誤字などに気付いて 1 回前に戻したい場合:
1. `history.json` を削除する
2. `history.json.bak` の名前を `history.json` に変更する
3. `input.yaml` を修正し、`.\assign-table.exe generate` を再実行する

### 履歴を完全にリセットしたい
同じフォルダにある **`history.json` と `history.json.bak` の両方**を削除してから `generate` を実行してください（`history.json` だけ消すと `.bak` が残ります）。

### 「history.json が破損しているか非対応の形式です」と出た
旧バージョンの `history.json` や壊れたファイルが残っています。ツールはファイルを自動上書きしないため、手動で `history.json`（および必要に応じて `history.json.bak`）を削除または別フォルダへ移動してから再実行してください。

### Windows PowerShell 5.1 で出力をファイルに保存すると文字化けする
対話画面上では自動で UTF-8 表示になりますが、`> out.txt` のようにファイルへリダイレクトすると PowerShell 5.1 側の既定エンコーディングにより文字化けすることがあります。必要に応じて実行前に次を実行してください。

```powershell
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
```
