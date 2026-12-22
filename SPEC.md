# assign-table

- `./input.yaml` を入力として、各階ごとの割り当て表とタスク指向の逆引きシートを単一 PDF (`./output.pdf`) に出力するスタンドアロン CLI ツール。
- 割り当て履歴を `./history.json`（最新 `N = 4` ラウンド、スキーマバージョン 1）に保持し、連続重複コストを最小化する整数ハンガリアン法ソルバ（`int64`）によって直近の重複を回避する。
- 日本語フォント (`NotoSerifJP-Bold.ttf`, SIL OFL-1.1) をバイナリに埋め込み、外部依存なしの Windows 実行ファイル (`assign-table.exe`) として動作する。

## 実装するコマンド

- `validate`: `./input.yaml` と `./history.json` を検証し、確認サマリーと差異警告を表示する
- `generate [--seed <int64>]`: 割り当てを計算し、`./output.pdf` を先に書き出してから `./history.json` を更新する
- `version`: ビルドバージョンを表示する
- `license`: 同梱フォントの SIL Open Font License 1.1 全文を表示する

## `./input.yaml`

- 最上位キーは 7 キー（`title`, `floors`, `facilities`, `vacant_rooms`, `excluded_rooms`, `fixed_roles`, `floor_tasks`）によるフラットな静的 YAML スキーマとする（動的ツリー・集合演算 DSL・`PRINT` セクションは使用しない）。`excluded_rooms` は省略可の一時的な除外用キー（`null`・`[]`・省略は空扱い）であり、`facilities` / `vacant_rooms` との重複はエラーとし、`fixed_roles` に含まれる部屋は警告付きで上書きして除外する。`excluded_rooms` が空でない間、`validate` / `generate` は毎回 `stderr` に一時除外中である旨の警告（および上書きされた役職の内訳）を出力する。
- 部屋指定は 3桁・4桁の10進整数（`101..9999`、下2桁 `01..99`）および同一階内の範囲文字列（`"101..149"`）を受け付ける。
- 各階の部屋数上限は `60` 室とし、`floors[F] \ (facilities ∪ vacant_rooms ∪ excluded_rooms ∪ 有効な fixed_roles)` の各部屋に対して `floor_tasks[F]` の割当人数合計（`"auto"` は各階1つまで）が一致することを検証する。
- UTF-8 BOM のみ除去し、UTF-16・不正な UTF-8・行頭インデントのタブや全角スペースはパース前に行番号付きで拒否する。

## `./output.pdf`

- A4 縦 (`210mm × 297mm`)・余白 `12mm`。
- 割り当て表部分は数値昇順で各階 1 ページとし、ヘッダーは `title` と `N階` のみを出力する（サブタイトルおよび生成日時は出力しない）。
- 各階 `maxRowsPerCol = 30` 行で 1 段組（`<= 30` 室）または 2 段組（`31..60` 室）とし、`facilities`・`vacant_rooms`・`excluded_rooms` は空欄行として描画する。
- 逆引きシートは各階割り当て表の次のページから開始し、割り当てのある階のみ数値昇順・タスク宣言順で `担当箇所` / `人数` / `部屋番号` を出力する（`0` 人タスクおよび有効 0 室の役職は省略）。

## RULES

- 保守のしやすい構成を重視すること
