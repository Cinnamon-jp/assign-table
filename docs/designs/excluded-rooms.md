# Temporary Room Exclusions (`excluded_rooms`)

* **Author:** Cinnamon-jp
* **Status:** Approved
* **Date:** 2026-12-22

---

## Overview

`assign-table` generates a single A4 PDF (`./output.pdf`) containing per-floor room-to-task assignment pages and task-to-room reverse lookup sheets for dormitory cleaning duties. This document is a feature addendum to [assign-table.md](./assign-table.md), which remains the frozen 6-key v1 baseline record; this addendum supersedes it for `excluded_rooms`.

It adds an optional 7th top-level sequence key, `excluded_rooms`, to `./input.yaml`, documented as a temporary-exclusion field (`一時的な除外用`) distinct from permanent `facilities` and move-out `vacant_rooms`. Operators can list rooms of temporarily absent residents—such as class closures or extended trips, which can include `fixed_roles` holders—without editing `fixed_roles`, adding a second input file, or changing `./history.json` (`schema_version: 1`), solver optimization (`Hungarian`, `BuildCostMatrix`, `VerifyOptimality`), `DetectDrift`, Gate B, or PDF rendering logic. Gate A (`VerifyAssignment`) is updated only to read the unified excluded-room helper `cfg.AllExcludedRooms()`.

## The Problem

The baseline `./input.yaml` schema defines 6 top-level keys (`title`, `floors`, `facilities`, `vacant_rooms`, `fixed_roles`, `floor_tasks`) with pairwise disjointness across `facilities`, `vacant_rooms`, and `fixed_roles`.

When residents leave temporarily for a class closure, adding those rooms to `vacant_rooms` fails validation whenever any absent room holds a fixed role. In an observed operational incident (a class closure captured in the workspace `./input.yaml`), 43 absent rooms collided with 15 rooms across all 6 `fixed_roles` (`寮長` head resident, `指導寮生` resident advisor, `整美委員` cleanliness committee, `保安委員` security committee, `保健衛生` health committee, and `補食室（留）` international-student kitchenette duty), including the sole `寮長` room `724`.

Existing workarounds fail operational needs for three reasons:

1. **Error-prone manual role edits**: Removing absent `fixed_roles` entries across multiple lists in Windows Notepad and restoring them later invites copy-paste errors, typos, and dropped entries.
2. **Conflating permanent and temporary exclusions**: Placing short-term absences into `vacant_rooms` fails validation for fixed roles and mixes permanent move-outs with temporary departures, making it harder to tell which entries to remove later. (Extending `vacant_rooms` to override `fixed_roles`, as in Alternative B, would also weaken detection of stale `fixed_roles` entries.)
3. **Silent carry-over and quota shortfalls without breakdowns**: Storing temporary exclusions in the persistent `./input.yaml` risks carrying them into a subsequent round unnoticed—on Week 2, `DetectDrift` emits zero warnings because the active room set matches Week 1's `./history.json`. Large absences can also push a floor's explicit `floor_tasks` total above its remaining assignable pool, requiring per-floor deficit figures so operators can adjust task quotas manually.

Adding `excluded_rooms` preserves single-config portability (`assign-table.exe` plus one `./input.yaml`). It separates temporary absences from permanent classifications, overrides `fixed_roles` with warnings, alerts operators when temporary exclusions remain active, and reports per-floor quota shortfalls.

## Goals

* **Optional `excluded_rooms` key with single-config portability and backward compatibility**: Support an optional 7th top-level sequence key `excluded_rooms` in `./input.yaml` (omitted, `null`, or `[]` defaults to empty; accepts base-10 integer room numbers and same-floor ranges such as `"101..149"`), keeping existing 6-key `./input.yaml` files valid without edits.
* **`fixed_roles` override with validation errors on invalid inputs**: Allow rooms in `excluded_rooms` to override `fixed_roles` without failing validation, while rejecting (exit `1`) intra-list duplicates, rooms missing from `floors`, overlaps with `facilities` or `vacant_rooms`, duplicate `fixed_roles` entries (even when overridden), and floor quota mismatches (`sum(explicit) > len(pool(F))` or no-`auto` `sum(explicit) != len(pool(F))`).
* **Active-exclusion warnings and role-override reporting**: Whenever `excluded_rooms` is non-empty and config/history loading succeeds, both `validate` and `generate` print a Japanese active-exclusion warning to `stderr` (without causing a non-zero exit) reminding the operator to clear `excluded_rooms` after the temporary period. When any `fixed_roles` rooms are overridden, append a role-grouped sub-list inside that warning block (before any `DetectDrift` block), marking roles reduced to `0` effective rooms (for example, `寮長: 724（有効 0 室・逆引きシート省略）`). Reconcile room totals on `stdout` (`総部屋数 = 施設 + 空室 + 一時除外 + 固定役職 + 通常割当対象`) in `validate` always and in `generate` when `excluded_rooms` is non-empty.
* **Per-floor quota-shortage and mismatch errors**: Report `%d人不足` (shortage) or `%d人余剰` (surplus) and a per-floor room breakdown distinguishing regular exclusions from `fixed_roles` overrides, omitting exclusion sub-detail on floors with `0` temporary exclusions.
* **Blank task cells for excluded rooms and Stage 2–4 invariance**: Render excluded rooms as blank cells on floor pages (same as `vacant_rooms`), omit them (and `0`-room roles) from reverse lookup sheets and `./history.json`, and preserve `./history.json` (`schema_version: 1`), `DetectDrift`, `N = 4` recency cost scoring, `VerifyOptimality`, Gate B, and PDF rendering logic unchanged (updating only Gate A / `VerifyAssignment` to read `cfg.AllExcludedRooms()`).
* **Updated operator documentation**: Document `excluded_rooms` as temporary exclusions (`一時的な除外用`) across `input.yaml.example`, `docs/OPERATOR_GUIDE_JA.txt`, `HOW_TO_USE.md`, and `SPEC.md`, removing stale "6 top-level keys" wording.

## Non-Goals

* **Second input file or CLI exclusion flags**: Introducing a separate file (such as `./absent.yaml`) or CLI flags (such as `--exclude`) is out of scope to preserve single-config portability.
* **Custom text labels on `./output.pdf`**: Printing labels such as `不在` or `免除` on floor pages is out of scope; excluded rooms render as blank cells.
* **History schema or drift-suppression changes**: Changing `./history.json` (`schema_version: 1`) or suppressing `DetectDrift` warnings for temporary exclusions is out of scope.
* **Automatic quota reduction**: Automatically shrinking explicit `floor_tasks` counts when `excluded_rooms` reduces `pool(F)` is out of scope; operators review and adjust quotas manually.
* **Expiry dates, time-to-live (TTL) metadata, or automatic mutation of `./input.yaml`**: Nested YAML expiry metadata and automatic editing of `./input.yaml` are out of scope.
* **Auto-computed sub-range hints on overlap errors**: Generating copy-paste sub-range suggestions when a range literal overlaps `facilities` or `vacant_rooms` is out of scope.

## Open Questions

None. All scope, key-naming, warning, quota-error, and compatibility decisions were resolved during brainstorming and are captured in this design.

## Critical User Journeys (CUJs)

### CUJ 1: Excluding Rooms of Temporarily Absent Residents (Including Fixed-Role Holders)

* **Given**: A valid `./input.yaml` where residents—including `fixed_roles` rooms such as the sole `寮長` room `724`—are temporarily absent during a class closure, and explicit `floor_tasks` quotas fit within each floor's remaining pool.
* **When**: The operator lists those rooms (base-10 integers, same-floor ranges such as `"101..149"`, or both) under `excluded_rooms` and runs `.\assign-table.exe validate` followed by `.\assign-table.exe generate`.
* **Then**:
  * Both commands exit with status `0`.
  * `stderr` prints the active-exclusion warning block—including a role-grouped `fixed_roles` override sub-list—before any `DetectDrift` block, marking roles reduced to `0` effective rooms (for example, `寮長: 724（有効 0 室・逆引きシート省略）`).
  * `stdout` prints reconciled room counts including `一時除外`, post-override `固定役職`, and `通常割当対象`.
  * `./output.pdf` renders excluded rooms as blank cells on floor pages and omits excluded rooms and `0`-room roles from reverse lookup sheets; `./history.json` omits excluded rooms from the new round while retaining earlier rounds within the `N = 4` rolling window (e.g., lag `d = 2..4` after a single excluded round, `3..4` after two rounds, none after four or more).

### CUJ 2: Catching Forgotten Temporary Exclusions on a Subsequent Round

* **Given**: `excluded_rooms` remains populated from the previous week (even with `0` `fixed_roles` rooms overridden), so the active room set matches the latest round in `./history.json` and `DetectDrift` emits zero warnings.
* **When**: The operator runs `.\assign-table.exe validate` or `.\assign-table.exe generate`.
* **Then**:
  * The command exits with status `0`.
  * `stderr` prints the active-exclusion warning reminding the operator to clear `excluded_rooms` once the temporary period ends.
  * `stdout` displays the non-zero `一時除外` count in the reconciled room summary.

### CUJ 3: Adjusting Floor Task Quotas When Exclusions Reduce the Assignable Pool

* **Given**: Adding temporarily absent non-fixed rooms to `excluded_rooms` reduces a floor's assignable pool so that `sum(explicit) > len(pool(F))`.
* **When**: The operator runs `.\assign-table.exe validate` or `.\assign-table.exe generate`.
* **Then**:
  * Stage 1 exits with status `1`, skips non-fatal warnings, and leaves `./output.pdf` and `./history.json` untouched.
  * `stderr` reports `%d人不足` and the per-floor breakdown distinguishing regular exclusions from `fixed_roles` overrides.

### CUJ 4: Catching Typos and Overlap Mistakes in `excluded_rooms`

* **Given**: `excluded_rooms` contains an intra-list duplicate, a room missing from `floors`, an overlap with `facilities` or `vacant_rooms`, or overrides a room that is duplicated inside `fixed_roles`.
* **When**: The operator runs `.\assign-table.exe validate` or `.\assign-table.exe generate`.
* **Then**:
  * Stage 1 validation exits with status `1`, prints Japanese error messages with YAML path and `line:col` details (no auto-computed sub-range hints), skips non-fatal warnings, and leaves `./output.pdf` and `./history.json` untouched.

### CUJ 5: Backward Compatibility with Existing 6-Key `./input.yaml` Files

* **Given**: An existing `./input.yaml` omits `excluded_rooms` (or sets it to `null` or `[]`).
* **When**: The operator runs `.\assign-table.exe validate` or `.\assign-table.exe generate`.
* **Then**:
  * Both commands exit with status `0` and emit zero active-exclusion or override warnings.
  * `generate` `stdout` matches the baseline output; `validate` `stdout` includes `一時除外: 0 室` and `通常割当対象: %d 室` in its room-summary line.

## Technical Plan (Architecture)

### 1. Pipeline Overview and Stage 1 Normalization

All `excluded_rooms` handling is normalized once inside Stage 1 (`internal/config`), which writes no `stderr` output. Every downstream stage receives a disjoint partition across declared rooms (where `⊔` denotes pairwise-disjoint union):

`AllRooms == FacilityRooms ⊔ VacantRooms ⊔ ExcludedRooms ⊔ EffectiveFixedRoles ⊔ ⋃_F PoolRooms(F)`

```text
./input.yaml
     │
     ▼
[Stage 1: internal/config]
  LoadFile -> parseDocument -> validateParsed
    1. Validate floors
    2. Validate facilities
    3. Validate vacant_rooms (disjoint from facilities)
    4. Validate excluded_rooms (dedup, floor membership, disjoint from facilities/vacant_rooms)
    5. Validate fixed_roles BEFORE override, then partition (fixed_roles ∩ excluded_rooms)
       into OverriddenFixedRoles; keep empty FixedRole structs in FixedRoles
    6. Validate floor_tasks floor existence and role-name disjointness
    7. Validate per-floor pool & task quotas using PoolRooms(F) via AllExcludedRooms()
     │
     ▼  ValidatedConfig (effective FixedRoles + ExcludedRooms + OverriddenFixedRoles)
[CLI Orchestration: cmd/assign-table/app.go :: loadAndInspect]
  1. config.LoadFile & history.Load (absent history.json -> empty v1; corrupt/error -> exit 1)
  2. printExcludedWarnings(stderr, cfg)   <-- runs even if history.json is absent
  3. blank line separator if both active-exclusion and DetectDrift warnings fire
  4. history.DetectDrift(cfg, hist)       <-- unchanged
     │
     ├──► [Stage 2: internal/solver]
     │      Solve / BuildCostMatrix / Hungarian / VerifyOptimality  (unchanged)
     │      VerifyAssignment (Gate A)                               (uses cfg.AllExcludedRooms())
     │
     ├──► [History: internal/history]
     │      schema_version: 1, DetectDrift, Commit                  (unchanged)
     │
     ├──► [Stage 3: internal/pdf projection]
     │      BuildViewModel / VerifyCrossView (Gate B)               (unchanged)
     │
     └──► [Stage 4: internal/pdf rendering]
            Render A4 PDF                                           (unchanged)
```

Baseline stage summary (see [assign-table.md](./assign-table.md)): Stage 3 projects floor-page rows and reverse lookup sections and verifies Gate B (multiset equality of `(room, task)` pairs between both views); Stage 4 renders the A4 PDF. `history.Load` treats a missing `./history.json` as an empty v1 history and returns an error only for unreadable or malformed files.

### 2. Input Configuration Schema Extension (`./input.yaml`)

`excluded_rooms` is an optional 7th top-level YAML sequence key accepting base-10 integer room numbers and inclusive same-floor ranges (e.g., `"101..149"`), reusing `parseRoomListSection` and `ParseRoomSpec` (`101..9999`, `MaxRoomsPerFloor = 60` declared rooms per floor; see [assign-table.md](./assign-table.md)). Omitting the key, setting a `null` value, or passing `[]` normalizes to `ExcludedRooms == nil` with zero warnings.

Top-of-file example placement in [input.yaml.example](../../input.yaml.example) keeps temporary exclusions visible and uses flat, `#`-commented, 2-space-indented entries containing unassigned regular rooms only:

```yaml
title: "2026年度 ○月○日 当番表"

# 一時的な除外用（学級閉鎖・長期帰省など。期間終了後は空に戻してください）
# 固定役職（fixed_roles）の部屋を含めると上書きして除外します（警告が出ます）。
# facilities / vacant_rooms との重複はエラーになります。
excluded_rooms:
  # - 306
  # - "404..410"
```

#### Stage 1 Validation Order (`validateParsed`)

Stage 1 accumulates multiple errors in a single pass before returning. In order:

1. **`floors`**: Build declared rooms per floor; enforce `MaxRoomsPerFloor = 60`.
2. **`facilities`**: Reject intra-list duplicates and rooms missing from `floors`.
3. **`vacant_rooms`**: Reject intra-list duplicates, rooms missing from `floors`, and overlaps with `facilities`.
4. **`excluded_rooms`**: Reject intra-list duplicates, rooms missing from `floors`, overlaps with `facilities`, and overlaps with `vacant_rooms` (no auto-computed sub-range hints). Only entries passing all checks enter the valid exclusion set used in Step 5, so invalid entries never mask or override `fixed_roles`. Exact error templates:
   * `excluded_rooms に部屋番号 %d が重複しています。`
   * `excluded_rooms の部屋番号 %d は floors に存在しません。`
   * `部屋番号 %d は facilities と excluded_rooms の両方に含まれています。`
   * `部屋番号 %d は vacant_rooms と excluded_rooms の両方に含まれています。`
5. **`fixed_roles` (validate before override)**: Run all existing checks (in-role duplicate, `floors` membership, overlap with `facilities`/`vacant_rooms`, and cross-role duplicate) regardless of `excluded_rooms`. Record cross-role ownership for every entry passing those checks. Partition valid entries into effective `FixedRoles` rooms and `OverriddenFixedRoles` rooms (both sorted ascending). Retain every declared `FixedRole` struct even when its effective room slice is empty so `floor_tasks` role-name reservation and `DetectDrift` item 2 stay intact. Append `OverriddenFixedRole` entries in `fixed_roles` YAML declaration order whenever at least one room of that role is overridden.
6. **`floor_tasks` floor and role-name checks**: Unchanged. `floor_tasks` task names may not collide with any `fixed_roles` name (including roles reduced to `0` effective rooms).
7. **Per-floor pool and quota validation**: Compute `pool := cfg.PoolRooms(fc.Floor)`. `floor_tasks` assigns explicit non-negative integer counts plus at most one `auto` slot per floor (`autoCount = len(pool) - explicitSum`; `autoCount == 0` is valid, `< 0` fails). Validate quotas using the templates in Section 3.

### 3. Component Contracts and Downstream Invariance

#### Modified Packages

* **`internal/config`**:
  * `OverriddenFixedRole` carries `{RoleName string, Rooms []int}` (no derived `RemainingCount` field; callers read remaining counts from `cfg.FixedRoles`).
  * `ValidatedConfig` adds `ExcludedRooms []int` (sorted ascending) and `OverriddenFixedRoles []OverriddenFixedRole` (`fixed_roles` declaration order).
  * `AllExcludedRooms() map[int]bool` allocates and returns a fresh map copy of `FacilityRooms ∪ VacantRooms ∪ ExcludedRooms` safe for caller mutation; `PoolRooms(floor int)` initializes its excluded map from it.
  * Step 7 quota errors preserve existing `"超えています"` and `"一致しません"` substrings and use unified category labels (`施設`, `空室`, `一時除外`, `固定役職`, `通常割当対象`):
    * `auto` overflow (`autoCount < 0`): `%d階の明示指定タスクの合計（%d人）が割り当て可能部屋数（%d室）を超えています（%d人不足）。`
    * No-`auto` shortage (`explicitSum > len(pool)`): `%d階のタスク人数合計（%d人）が割り当て可能部屋数（%d室）と一致しません（%d人不足）。`
    * No-`auto` surplus (`explicitSum < len(pool)`, `余剰` = surplus): `%d階のタスク人数合計（%d人）が割り当て可能部屋数（%d室）と一致しません（%d人余剰）。`
    * Breakdown suffix (omitted on floor `F` when `hasPartitionErr[F]` is true—set whenever any room on floor `F` fails a cross-section overlap check among `facilities`, `vacant_rooms`, `excluded_rooms`, and `fixed_roles`, or a cross-role duplicate check in `fixed_roles`): when floor exclusions `> 0`, `（総部屋数 %d室 = 施設 %d + 空室 %d + 一時除外 %d（通常対象から %d、固定役職上書き %d）+ 固定役職 %d + 通常割当対象 %d）`; when `0`, `（総部屋数 %d室 = 施設 %d + 空室 %d + 一時除外 0 + 固定役職 %d + 通常割当対象 %d）`. Only non-fixed exclusions reduce `len(pool)`; overridden `fixed_roles` rooms were already outside `pool`.

* **`internal/solver`**:
  * `VerifyAssignment` (Gate A) calls `cfg.AllExcludedRooms()` and reports `Gate A: 施設・空室・一時除外の部屋 %d にタスク %q が割り当てられています`. Optimization logic (`Solve`, `BuildCostMatrix`, `Hungarian`, `VerifyOptimality`) is unchanged.

#### Unchanged Downstream Packages

* **`internal/history`**:
  * `./history.json` stays at `schema_version: 1`. `DetectDrift` (items 1–3 in [assign-table.md](./assign-table.md) §4) requires no changes: item 1 (active-set additions/removals, whose wording `空室・施設・削除など` stays unchanged) observes exclusions starting and ending; item 2 (tasks/roles in the latest round missing from current config) does not falsely flag `0`-room roles because empty `FixedRole` structs stay registered (though emptying an entire floor's pool with omitted `floor_tasks[F]` triggers item 2 for that floor's prior tasks); item 3 (fixed-role changes) skips excluded rooms. Earlier rounds retained in the `N = 4` window keep supplying recency penalties if residents return within 3 excluded rounds.

* **`internal/pdf`**:
  * Excluded rooms have no `RoomTasks` entry, producing blank floor-page cells (`FloorRow.Task == ""`). `BuildViewModel` omits blank rows, `0`-room roles, and empty-assignment floors from reverse lookup sections. Gate B (`VerifyCrossView`) holds unchanged.

### 4. CLI Warning and Summary Output Contract (`cmd/assign-table/app.go`)

#### Active-Exclusion Warning Block (`loadAndInspect`)

Call `printExcludedWarnings(stderr, cfg)` after `config.LoadFile` and `history.Load` succeed (so Stage 1 config and history-load errors with exit `1` skip non-fatal warnings; later `RunGenerate` errors such as a locked `output.pdf` occur after warnings have printed) and before `history.DetectDrift`. It runs even when `./history.json` is absent.

* When `len(cfg.ExcludedRooms) == 0`, print nothing.
* When `len(cfg.ExcludedRooms) > 0`, print verbatim (all excluded and overridden room numbers in full ascending `", "`-separated order, **no `...` truncation**, using a small local `joinRooms` helper):
  * `警告: excluded_rooms（一時的な除外用）に %d 室が設定されています: %s\n`
  * `  ※ 一時期間（学級閉鎖など）が終わったら excluded_rooms を空に戻してください。\n`
  * If `len(cfg.OverriddenFixedRoles) > 0`:
    * `  ※ 以下の固定役職（fixed_roles）の部屋が一時除外で上書きされています:\n`
    * Per role in `fixed_roles` YAML declaration order (deriving remaining count `rem := len(role.Rooms)` from `cfg.FixedRoles`):
      * `rem == 0`: `    - %s: %s（有効 0 室・逆引きシート省略）\n`
      * `rem > 0`: `    - %s: %s（有効 %d 室）\n`
* When `len(cfg.ExcludedRooms) > 0 && len(warnings) > 0`, print one blank line (`\n`) before the `DetectDrift` warning block (`history.json.bak` referenced in that existing message is the 1-generation backup written by `Commit`).

```text
警告: excluded_rooms（一時的な除外用）に 3 室が設定されています: 306, 405, 724
  ※ 一時期間（学級閉鎖など）が終わったら excluded_rooms を空に戻してください。
  ※ 以下の固定役職（fixed_roles）の部屋が一時除外で上書きされています:
    - 寮長: 724（有効 0 室・逆引きシート省略）

警告: 前回の履歴（history.json）と現在の設定に差異があります:
  - ...
※ 学期の切り替えなどで履歴をリセットしたい場合は、history.json（必要なら history.json.bak も）を手動で削除してから再実行してください。このまま続行します。
```

#### Reconciled `stdout` Summaries

Define one shared helper `printRoomSummary(w io.Writer, cfg *config.ValidatedConfig)` outputting:

`階数: %d 階 / 総部屋数: %d 室 / 施設: %d 室 / 空室: %d 室 / 一時除外: %d 室 / 固定役職: %d 室（%d 役職） / 通常割当対象: %d 室\n`

Here `総部屋数 == 施設 + 空室 + 一時除外 + 固定役職 + 通常割当対象`, where `固定役職` counts post-override rooms and `%d 役職` counts all declared roles. When `zeroRoles > 0` (the count of entries in `cfg.FixedRoles` with `len(role.Rooms) == 0`, whether declared empty `[]` or reduced to `0` by `excluded_rooms`), format the parenthetical as `（%d 役職、うち有効 0 室: %d 役職）` instead of `（%d 役職）`.

* **`RunValidate`**: Always calls `printRoomSummary` (replacing its prior summary line).
* **`RunGenerate`**: Calls `printRoomSummary` only when `len(cfg.ExcludedRooms) > 0`, immediately after `各階ページ数: %d ページ / 逆引き対象階数: %d 階 / ラウンド: %d / シード: %d\n` (leaving 6-key `generate` `stdout` unchanged).

## Alternatives Considered

### Alternative A: Name the 7th Top-Level Key `absent_rooms` Instead of `excluded_rooms`

* **Pros**: Signals resident absence more narrowly than general exclusion.
* **Cons**: Implies only resident absence, whereas temporary exclusions can also cover repairs, quarantine, or other short-term exemptions.
* **Trade-off Rationale**: `excluded_rooms` covers any temporary exclusion category without renaming the key later; potential confusion with `facilities` or `vacant_rooms` is addressed by labeling it `一時的な除外用` in `input.yaml.example` and operator docs.

### Alternative B: Allow `vacant_rooms` Itself to Override `fixed_roles` (Keep 6 Top-Level Keys)

* **Pros**: Avoids adding a 7th top-level key and keeps rollback compatibility with older binaries reading 6-key configs.
* **Cons**: Conflates permanent move-outs with short-term absences, weakens detection of stale `fixed_roles` entries against `vacant_rooms`, and makes removing temporary entries error-prone.
* **Trade-off Rationale**: Separating temporary exclusions into a dedicated key preserves strict `vacant_rooms` vs `fixed_roles` validation and isolates edits for reversal.

### Alternative C: Separate Exclusion File (`./absent.yaml`) or CLI Flag (`--exclude`)

* **Pros**: Keeps `./input.yaml` focused on permanent settings and reduces forgotten entries in `./input.yaml`.
* **Cons**: Requires carrying a second input file alongside `./input.yaml` or typing room lists on Windows PowerShell command lines.
* **Trade-off Rationale**: Preserving single-config portability (`assign-table.exe` plus one `./input.yaml`) takes precedence over splitting configuration across files or CLI flags.

### Alternative D: Structured YAML with Expiry Date or TTL Metadata

* **Pros**: Enables automatic warnings or errors once an exclusion passes a declared end date.
* **Cons**: Adds nested YAML objects and date syntax for non-programmer Windows Notepad users, expanding parser and test scope.
* **Trade-off Rationale**: An active-exclusion `stderr` warning alerts operators to active entries while keeping flat sequence syntax.

### Alternative E: Allow Overlap Between `excluded_rooms` and `facilities` / `vacant_rooms` as a Warning or No-Op

* **Pros**: Allows writing whole-floor range literals (such as `"701..749"`) without splitting around facilities or vacant rooms.
* **Cons**: Masks copy-paste typos and stale entries across `facilities`, `vacant_rooms`, and `excluded_rooms`.
* **Trade-off Rationale**: Strict overlap errors (exit `1`) preserve typo detection across room lists at the cost of splitting ranges manually.

### Alternative F: Auto-Reduce Explicit `floor_tasks` Quotas When `excluded_rooms` Shrinks `pool(F)`

* **Pros**: Lets `generate` succeed during large absences without editing `floor_tasks`.
* **Cons**: Silently alters per-task quotas across cleaning areas without operator review.
* **Trade-off Rationale**: Avoiding unintended quota changes takes precedence; operators inspect per-floor shortfalls from `validate` and edit `floor_tasks` explicitly.

### Alternative G: Suppress `./history.json` `DetectDrift` Warnings for Temporary Exclusions

* **Pros**: Reduces `stderr` warning volume when temporary exclusions start and end.
* **Cons**: Couples `internal/history` and `./history.json` schema to temporary-exclusion metadata and complicates cross-version history compatibility.
* **Trade-off Rationale**: Avoiding schema and drift-logic changes takes precedence; a blank line separates temporary-exclusion reminders from history-drift guidance.

### Alternative H: Auto-Compute Valid Sub-Range Copy-Paste Hints on `facilities`/`vacant_rooms` Range Overlap

* **Pros**: Reduces manual range splitting when an operator writes `"701..749"` over facilities or vacant rooms.
* **Cons**: Adds range-subtraction diagnostic logic and test scope while lengthening error output.
* **Trade-off Rationale**: For a narrow whole-floor range case, strict overlap errors plus an operator-doc note avoid extra diagnostic logic and test scope.

## Risks & Limits

* **Warning fatigue and indistinguishable printed blanks**: Excluded rooms render blank on `./output.pdf` (same as `facilities` and `vacant_rooms`). Operators who ignore the active-exclusion `stderr` warning can print schedules that silently omit returning residents. Mitigated by printing the warning whenever `excluded_rooms` is non-empty and reminding operators in docs to check CLI output before printing.
* **Whole-floor exclusion with omitted `floor_tasks[F]`**: When `excluded_rooms` empties an entire floor's pool and `floor_tasks[F]` is omitted, `DetectDrift` item 2 flags every prior task on that floor as missing. Accepted trade-off to keep `internal/history` unchanged.
* **Partial-commit and binary rollback interaction**: `output.pdf` is written before `history.json`; if committing `history.json` fails, `output.pdf` reflects exclusions absent from `history.json`. Rolling back to a prior binary after committing an exclusion round succeeds on `schema_version: 1` `history.json` (which omits those rooms) while rejecting `./input.yaml` until `excluded_rooms` is removed.
* **Unbounded `stderr` room-list line length**: `printExcludedWarnings` outputs every excluded room on one line without truncation, up to the inherited `99 × 60 = 5,940` room ceiling.
* **Inherited limits**: `MaxConfigBytes = 1 MiB`, `<= 99` rooms per range, `16`-level YAML depth cap, and `MaxRoomsPerFloor = 60` carry over from [assign-table.md](./assign-table.md).

## Non-Functional Requirements

* **Determinism**: `ValidatedConfig.ExcludedRooms` and each `OverriddenFixedRole.Rooms` are sorted ascending; `OverriddenFixedRoles` preserves `fixed_roles` YAML declaration order.
* **Performance and Dependencies**: Zero new third-party dependencies. Stage 1 performs linear `O(R)` passes over declared room slices with map lookups.
* **Backward Compatibility and Rollback**: Existing 6-key `./input.yaml` files remain valid with zero active-exclusion warnings (`testdata/input.valid.yaml` remains a 6-key fixture to guard this). `./history.json` remains `schema_version: 1` and readable across older and newer binaries. Rolling back to a prior binary while `./input.yaml` contains `excluded_rooms` exits with status `1` and `未定義のキー "excluded_rooms"` until that key is removed.

## Additional Resources

* Baseline design document: [assign-table.md](./assign-table.md)
* Repository docs: [SPEC.md](../../SPEC.md), [HOW_TO_USE.md](../../HOW_TO_USE.md), [docs/OPERATOR_GUIDE_JA.txt](../OPERATOR_GUIDE_JA.txt), [input.yaml.example](../../input.yaml.example)

## Future Improvements

No follow-up extensions are currently planned. Expiry tracking or printed absence labels on `./output.pdf` remain separate future design decisions if needed.

---

## Detailed Implementation Plan

### Target Files to Modify

Production files left unchanged: `internal/solver/{hungarian,cost}.go`, `internal/history/{history,drift,commit*}.go`, `internal/pdf/{font,projection,renderer}.go`, and `testdata/input.valid.yaml`.

### Phase 1: Stage 1 Config Normalization, Gate A, and Core Tests

#### 1. `internal/config/types.go` (Modify)
* **Type / Scope**: Go configuration types and query helpers.
* **Proposed Changes**: Add `OverriddenFixedRole{RoleName string, Rooms []int}`; add `ExcludedRooms []int` and `OverriddenFixedRoles []OverriddenFixedRole` to `ValidatedConfig`; add `AllExcludedRooms() map[int]bool` returning a fresh map union of `FacilityRooms`, `VacantRooms`, and `ExcludedRooms`; refactor `PoolRooms(floor int)` to initialize from `AllExcludedRooms()` and add `c.FixedRoles` rooms (which already exclude overridden rooms); update `PoolRooms`'s doc comment.
* **Rationale**: Carries normalized exclusion/override data out of Stage 1 and centralizes the excluded-room union shared by `PoolRooms` and Gate A.

#### 2. `internal/config/loader.go` (Modify)
* **Type / Scope**: Go YAML parser.
* **Proposed Changes**: Add `excluded []rawRoomEntry` to `parsedInput`; bump `seenTop` capacity hint from `6` to `7`; add `case "excluded_rooms":` calling `parseRoomListSection(vNode, "excluded_rooms", &errs)`; update unknown-key error text to list all 7 keys.
* **Rationale**: Parses the optional 7th sequence key reusing existing integer/range parsing and `null`/`[]` defaults.

#### 3. `internal/config/validator.go` (Modify)
* **Type / Scope**: Go Stage 1 validator.
* **Proposed Changes**:
  * Validate `p.excluded` using `seenExcl` (recording `seenExcl[entry.room] = true` before `allRooms`/overlap checks, guarding `allRooms` with `&& p.hasFloors` like `vacant_rooms`) and a separate `validExcl` map for entries passing all checks; populate sorted `cfg.ExcludedRooms`. Emit the 4 Japanese templates from Technical Plan §2 (no sub-range hints).
  * Validate all `fixed_roles` entries against `seenInRole`, `floors`, `seenFac`, `seenVac`, and cross-role `roleAssigned` before applying `validExcl` overrides; record `roleAssigned[room] = pr.name` on valid entries; partition valid rooms into effective `roleRooms` and `overriddenRooms` (both sorted ascending); always append `FixedRole` even when `len(roleRooms) == 0`; populate `cfg.OverriddenFixedRoles` when `len(overriddenRooms) > 0`.
  * Track per-floor counts (`f` facility rooms, `v` vacant rooms, `e_reg` non-fixed excluded rooms, `e_fix` overridden fixed-role rooms, `r_eff` non-overridden fixed-role rooms) and a per-floor `hasPartitionErr` map (set to `true` for `entry.room/100` on any cross-section overlap among `facilities`/`vacant_rooms`/`excluded_rooms`/`fixed_roles` or cross-role duplicate in `fixed_roles`). Update the 3 quota-error templates from Technical Plan §3 (using positive deltas `explicitSum - len(pool)` for shortage and `len(pool) - explicitSum` for surplus), omitting the `（通常対象から ...）` sub-detail when `e_reg + e_fix == 0` and skipping the breakdown suffix when `hasPartitionErr` is true on that floor.
* **Rationale**: Prevents overrides from masking invalid `fixed_roles`, preserves empty `FixedRole` entries for role-name reservation and `DetectDrift` item 2 (`assign-table.md` §4), and reports per-floor deficit or surplus counts when exclusions change `pool(F)`.

#### 4. `internal/solver/assign.go` (Modify)
* **Type / Scope**: Go solver Gate A check.
* **Proposed Changes**: Replace manual `FacilityRooms ∪ VacantRooms` construction in `VerifyAssignment` with `cfg.AllExcludedRooms()`; update error text to `Gate A: 施設・空室・一時除外の部屋 %d にタスク %q が割り当てられています`.
* **Rationale**: Causes Gate A to abort before PDF rendering or disk writes if any room in `ExcludedRooms` receives a task, sharing one exclusion definition with `PoolRooms`.

#### 5. `internal/config/config_test.go` (Modify)
* **Type / Scope**: Go Stage 1 unit tests.
* **Proposed Changes**: In `TestLoadValidFixtures`, add zero-length assertions for `ExcludedRooms` and `OverriddenFixedRoles` on both `testdata/input.valid.yaml` and `input.yaml.example`. Add positive tests for omitted/`null`/`[]`/integer/range `excluded_rooms`, partial and `0`-remaining `fixed_roles` overrides, ascending sort of `ExcludedRooms` and each `OverriddenFixedRole.Rooms` plus preserved `fixed_roles` YAML declaration order for `OverriddenFixedRoles`, empty `FixedRole` + `roleNameSet` conflict detection, whole-floor exclusion (`len(pool(F)) == 0`), and `AllExcludedRooms()` / `PoolRooms()` partition completeness. Add negative tests for intra-list duplicates, missing rooms (and missing `floors:` guard), non-sequence values, single-room and range overlaps with `facilities`/`vacant_rooms` (no sub-range hints), both intra-role (`r1: [101, 101]`) and cross-role (`r1: [101], r2: [101]`) duplicate `fixed_roles` while `101` is in `excluded_rooms`, and all 3 quota templates (both `e_reg + e_fix > 0` and `== 0`, plus `hasPartitionErr` skip).
* **Rationale**: Covers the Stage 1 validation branches, invariants, and diagnostic templates added for `excluded_rooms`.

#### 6. `internal/config/fuzz_test.go` (Modify)
* **Type / Scope**: Go fuzz tests.
* **Proposed Changes**: Add `FuzzLoadConfig` seed corpus entries exercising valid `excluded_rooms` ranges, `fixed_roles` overrides, and malformed inputs (e.g., `"excluded_rooms: [101, \"102..103\"]"`, `"excluded_rooms: bad"`).
* **Rationale**: Expands fuzzing coverage over the new YAML key and override path.

#### 7. `internal/solver/solver_test.go` (Modify)
* **Type / Scope**: Go solver and Gate A tests.
* **Proposed Changes**: Add a Gate A negative test injecting a task onto an `ExcludedRooms` room and asserting error substring `"一時除外"`; add a positive `Solve` test with regular excluded rooms and an overridden `fixed_roles` room; add a `BuildCostMatrix` test confirming a room assigned task `T` at round `r`, omitted at `r+1`, and returned at `r+2` receives exact cost `W(2) = 10_000` for task `T`.
* **Rationale**: Verifies Gate A rejects erroneous assignments to `ExcludedRooms`, Hungarian solving requires no changes for normalized configs, and returning residents keep recency penalties within the `N = 4` window.

* **Phase 1 Checkpoint**: `go test -race -count=1 ./internal/config ./internal/solver`

### Phase 2: CLI Diagnostics and Downstream Regression Tests

#### 8. `cmd/assign-table/app.go` (Modify)
* **Type / Scope**: Go CLI orchestration and diagnostics.
* **Proposed Changes**: Add local `joinRooms([]int) string` (matching existing `strconv.Itoa` + `strings.Join(..., ", ")` convention), `printExcludedWarnings(stderr io.Writer, cfg *config.ValidatedConfig)` implementing Technical Plan §4 verbatim (no truncation, deriving remaining counts from `cfg.FixedRoles`), and shared `printRoomSummary(w io.Writer, cfg *config.ValidatedConfig)`. In `loadAndInspect`, call `printExcludedWarnings` after `config.LoadFile` and `history.Load` succeed and before `history.DetectDrift`, printing `"\n"` when `len(cfg.ExcludedRooms) > 0 && len(warnings) > 0`. Call `printRoomSummary` unconditionally in `RunValidate`, and only when `len(cfg.ExcludedRooms) > 0` in `RunGenerate` (immediately after `各階ページ数: ...`).
* **Rationale**: Surfaces active temporary exclusions unconditionally when loading succeeds, separates override sub-lists from `history.json` reset guidance, skips non-fatal warnings on Stage 1/history exit `1`, and ensures printed room-category counts sum to total rooms.

#### 9. `internal/history/history_test.go` (Modify)
* **Type / Scope**: Go history and `DetectDrift` tests.
* **Proposed Changes**: Add `DetectDrift` tests verifying zero false item 2 missing-role warnings for `0`-room roles, zero false item 3 role-change warnings on excluded fixed-role rooms, expected item 1 removal/return warnings, and zero drift warnings on unchanged carry-over in a subsequent round. Add a pure `History.Append` test confirming an omitted room's prior-round `assignments` entry remains in `hist.Rounds` at lag `d = 2` and ages out after 4 subsequent rounds.
* **Rationale**: Verifies that the tested `excluded_rooms` scenarios pass with no production changes to `internal/history` and that `History.Rounds` retains prior entries.

#### 10. `internal/pdf/projection_test.go` (Modify)
* **Type / Scope**: Go PDF projection and Gate B tests.
* **Proposed Changes**: Add tests verifying blank `FloorRow.Task` cells for regular and overridden-fixed excluded rooms, omission of excluded rooms and `0`-room roles from `ReverseSections`, single-floor full exclusion, and all-floors-excluded (`len(vm.ReverseSections) == 0`) passing Gate B `VerifyCrossView`.
* **Rationale**: Verifies that the tested `excluded_rooms` scenarios pass with no production changes to `internal/pdf` and maintain Gate B cross-view equality.

#### 11. `cmd/assign-table/main_test.go` (Modify)
* **Type / Scope**: Go CLI E2E tests.
* **Proposed Changes**: Add tests for active-exclusion warning with `0` overrides (exit `0`), partial and `0`-remaining `fixed_roles` overrides (`有効 0 室・逆引きシート省略`, exit `0`), missing `./history.json` (warning still printed), exact `"\n\n警告: 前回の履歴"` separator when both blocks fire, unchanged carry-over in a subsequent round (0 drift warnings, active-exclusion warning still printed), reconciled `stdout` in `validate` and active-exclusion `generate`, warning suppression on Stage 1/`history.json` exit `1`, and `!strings.Contains(stdout, "一時除外")` on 6-key `generate`.
* **Rationale**: Verifies CLI warning order, active-exclusion alerts, exit codes, and `stdout` reconciliation.

* **Phase 2 Checkpoint**: `go test -race -count=1 ./...`

### Phase 3: Sample Config and Operator Documentation

#### 12. `input.yaml.example` (Modify)
* **Type / Scope**: Sample configuration file.
* **Proposed Changes**: Add empty (`null`) `excluded_rooms:` directly under `title:` with `# - 306`, `# - "404..410"` (unassigned regular rooms), and Japanese comments stating `一時的な除外用`, `fixed_roles` override warnings, `facilities`/`vacant_rooms` overlap errors, and clearing after the temporary period.
* **Rationale**: Keeps the example compliant with pre-parse indentation rules (spaces only, no tabs or leading `U+3000`) and places temporary exclusions at the top so operators inspect and clear them.

#### 13. `SPEC.md` (Modify)
* **Type / Scope**: Repository specification document.
* **Proposed Changes**: Update top-level keys from 6 to 7 (`excluded_rooms` as `一時的な除外用`), pool formula to `floors[F] \ (facilities ∪ vacant_rooms ∪ excluded_rooms ∪ effective fixed_roles)`, override/active-exclusion warnings, strict overlap errors, and blank-row PDF rendering.
* **Rationale**: Updates `SPEC.md` from 6 keys to 7 keys so it matches the implementation.

#### 14. `HOW_TO_USE.md` (Modify)
* **Type / Scope**: Japanese usage guide.
* **Proposed Changes**: Update schema heading/example to 7 keys (`excluded_rooms` directly under `title`), update the `fixed_roles` overlap bullet to state `excluded_rooms` cannot overlap `facilities`/`vacant_rooms` and overrides `fixed_roles` with a warning, document active-exclusion/override warnings, clearing after the period ends, the need to split room ranges (such as `"101..149"`) when they overlap `facilities`/`vacant_rooms`, checking CLI output because blank PDF cells match facilities/vacant rooms, and troubleshooting `%d人不足` and `%d人余剰`.
* **Rationale**: Equips Japanese-speaking operators to use `excluded_rooms` and resolve quota or overlap errors without reading source code.

#### 15. `docs/OPERATOR_GUIDE_JA.txt` (Modify)
* **Type / Scope**: Bundled Windows operator guide (packaged in release ZIP as `README.txt`).
* **Proposed Changes**: Add a new section `6. 一時的な除外（excluded_rooms）` (preserving existing plain-text ASCII divider lines `---...---`) covering `一時的な除外用`, active-exclusion/override warnings, clearing afterward, checking CLI output before printing (blank PDF cells), splitting ranges overlapping `facilities`/`vacant_rooms`, and adjusting `floor_tasks` on `%d人不足` or `%d人余剰`.
* **Rationale**: Provides non-programmer Windows successors using the distributed ZIP with `excluded_rooms` usage and troubleshooting guidance.

* **Phase 3 Checkpoint**: `go test -race -count=1 ./internal/config` (re-validates `input.yaml.example` via `TestLoadValidFixtures`)

### Verification Plan

* **Compilation/Build**:
  * `go build -o /tmp/assign-table ./cmd/assign-table`
  * `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=dev" -o /tmp/assign-table.exe ./cmd/assign-table`
* **Static Analysis**:
  * `go vet ./...`
  * `GOOS=windows GOARCH=amd64 go vet ./...`
* **Tests**:
  * `go test -race -count=1 ./...`
* **Coverage Gate (same deduplicating `awk` logic as `.github/workflows/ci.yml`)**:
  ```bash
  go test -race -coverprofile=coverage.out -coverpkg=./internal/... ./internal/...
  awk '
    NR == 1 { next }
    { key = $1; stmts[key] = $2 + 0; if (($3 + 0) > 0) hit[key] = 1 }
    END {
      for (key in stmts) {
        split(key, p, "/"); pkg = p[1] "/" p[2] "/" p[3]
        pt[pkg] += stmts[key]; at += stmts[key]
        if (hit[key]) { pc[pkg] += stmts[key]; ac += stmts[key] }
      }
      req["assign.table/internal/config"] = 90.0
      req["assign.table/internal/solver"] = 90.0
      req["assign.table/internal/history"] = 90.0
      req["assign.table/internal/pdf"] = 80.0
      fail = 0
      for (pkg in req) {
        pct = (pt[pkg] > 0) ? (100.0 * pc[pkg] / pt[pkg]) : 0.0
        printf "%s: %.2f%% (required >= %.1f%%)\n", pkg, pct, req[pkg]
        if (pct + 1e-9 < req[pkg]) fail = 1
      }
      ap = (at > 0) ? (100.0 * ac / at) : 0.0
      printf "overall internal/...: %.2f%% (required >= 80.0%%)\n", ap
      if (ap + 1e-9 < 80.0) fail = 1
      exit fail
    }
  ' coverage.out
  rm -f coverage.out
  ```
* **Fuzz Tests**:
  * `go test -fuzz=^FuzzParseRoomSpec$ -fuzztime=10s ./internal/config`
  * `go test -fuzz=^FuzzLoadConfig$ -fuzztime=10s ./internal/config`
* **Manual Scenario Verification**:
  * Copy `input.yaml.example` to a temp dir: `validate` exits `0` with zero active-exclusion warnings.
  * Fixture A (single-room override `寮長: [724]` with unadjusted quotas): `validate` exits `1` with `%d人不足` and per-floor breakdown.
  * Fixture B (single-room override `寮長: [724]` with adjusted quotas): run `generate` twice consecutively; both runs exit `0`, and run 2 prints the active-exclusion warning on `stderr` even with `0` drift warnings.

---

*Drafted with EGM*
