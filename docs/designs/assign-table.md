# assign-table

* **Author:** Cinnamon-jp
* **Status:** Approved
* **Date:** 2026-12-15

---

## Overview

`assign-table` is a standalone Go command-line tool that generates printable dormitory room-to-task assignment tables and task-to-room reverse lookup sheets as a single PDF (`./output.pdf`) from a static YAML configuration (`./input.yaml`) and recent assignment history (`./history.json`).

The tool replaces an earlier AI-generated prototype whose edge-case behavior and long-term correctness were not systematically verified. After an initial transition period operated by the author, responsibility for generating weekly schedules will transfer to non-programmer dormitory successors running a prebuilt Windows executable from GitHub Releases in Windows PowerShell, with no planned ongoing software maintenance. Verified specification conformance and documented exit codes and Japanese error messages for non-programmers are the primary objectives of this design.

## The Problem

Dormitory staff assign recurring shared-space cleaning duties (and other periodic dormitory roles) across hundreds of rooms spanning multiple floors, while accounting for vacant or facility rooms, fixed committee roles, per-floor task quotas, and rotation fairness so residents do not receive the same duty in consecutive rounds.

The current workflow fails to meet long-term operational requirements for three reasons:

1. **Unverified correctness and edge-case risk**: The existing prototype lacked systematic invariant checks and randomized property verification. Silent defects—such as double-assigning a room, leaving a resident unassigned (visually indistinguishable from a facility room on the printed sheet), violating task quotas, or overflowing a floor page—cannot be ruled out over multi-year use.
2. **Error-prone configuration and external runtime dependencies**: Future operators have no programming experience and will not maintain the codebase. A dynamic configuration language with arbitrary nested trees and custom set expressions invites path typos and structural mismatches (already observed in the prototype `config.yaml`). Requiring non-engineers to manage external font files or diagnose raw English parser and OS errors in Windows PowerShell adds further failure modes.
3. **Missing attendance verification view**: The current PDF output contains only room-oriented floor sheets. Staff verifying whether assigned residents showed up at each cleaning area have no task-oriented reverse lookup sheet grouping rooms by floor and task.

This design solves these problems by replacing the prototype with a single self-contained Windows executable built from a strictly validated flat configuration schema, an exact integer cost-minimization solver with runtime invariant checks, write-PDF-first Windows file handling, and a two-part PDF renderer to be verified by automated tests.

## Goals

* **Verified specification conformance**: Enforce runtime invariant checks before writing any output file (complete room coverage with zero orphan rooms, zero overlaps across facilities, vacant rooms, fixed roles, and tasks, exact per-task quota satisfaction, mathematical optimality of the assignment solver via primal-dual certificate, and identical room-task multisets between floor sheets and reverse lookup sheets), and verify behavior with planned unit, differential, fixed-seed property, fuzz, and PDF-content tests.
* **Self-contained Windows distribution**: Distribute a single self-contained Windows executable (`assign-table.exe`, cross-compiled with `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`) via GitHub Releases with the Japanese font (`NotoSerifJP-Bold.ttf`) embedded inside the binary and SIL OFL-1.1 attribution included, requiring no runtime installation or external asset setup.
* **Strict configuration validation for non-programmers**: Provide `validate` and `generate` commands (plus `version` and `license`) operating on fixed working-directory paths (`./input.yaml`, `./history.json`, `./output.pdf`) with a flat static YAML schema supporting integer room lists and inclusive ranges (`"101..149"`), Japanese error messages with line numbers and recovery steps on Windows PowerShell 5.1, and pre-parse rejection of common Windows Notepad/IME mistakes (UTF-16 BOM, tabs, full-width spaces in indentation, while stripping UTF-8 BOM).
* **Consecutive-repeat avoidance over recent rounds**: Minimize consecutive repeat assignments over the last `N = 4` rounds using decaying integer recency costs, prioritizing `d = 1` repeats first to reach the theoretical lower bound `max(0, 2*quota - len(pool(F)))` when quotas match the prior round (or `max(0, quota + q_prev - len(pool(F)))` in general) for any task, including high-share `floor_tasks` entries such as `自室清掃` (own-room cleaning, handled without special-case code).
* **Config-change tolerance and Windows file-lock safety**: Continue operating with an itemized Japanese warning recommending manual deletion of `./history.json` when assigned rooms or task names change without a history reset; write `./output.pdf` before mutating `./history.json` so Windows PDF viewer file locks fail before modifying `./history.json`.
* **Two-part printable PDF output**: Produce one A4 page per floor (3- and 4-digit room numbers via `room / 100`, `title` and `N階` header only, blank rows for facilities and vacant rooms, up to 30 rows per column in a 1- or 2-column layout up to 60 rooms per floor), followed by zero or more reverse lookup pages grouped by floor and then by non-zero task (including non-zero `floor_tasks` such as `自室清掃` and non-empty `fixed_roles`).

## Non-Goals

* **Dynamic YAML trees and custom set-expression DSL**: Arbitrary-depth user trees, `-`/`+`/`*` set expressions, parent-node union expansion, magic `<N>_FLOOR`/`PRIMARY` keys, and a dedicated `PRINT` section are excluded to simplify verification and reduce operator syntax errors.
* **Backward compatibility with legacy `history.json`**: The previous cumulative-count JSON format (`map[room]map[task]int`) lacks round-order data and will not be migrated or read as valid history.
* **Long-term cumulative fairness balancing**: Optimization considers only the last `N = 4` rounds; balancing total counts beyond 4 rounds is out of scope.
* **Implicit history overwriting or interactive undo flows**: Every successful `generate` call unconditionally appends a new round to `./history.json`. Implicit overwriting keyed on `title` and interactive CLI prompts/wizards are out of scope.
* **Cross-floor task merging on the reverse lookup sheet**: Tasks shared across multiple floors (such as `2F大浴場`) and multi-floor fixed roles appear under each respective floor rather than merged across floors.
* **PDF subtitles or generation timestamps**: Page headers contain only `title` and floor number.
* **GUI application or configurable CLI file-path overrides**: Only fixed-path CLI subcommands run from Windows PowerShell 5.1 (`validate`, `generate`, plus metadata subcommands `version` and `license`) operating on `./input.yaml`, `./history.json`, and `./output.pdf` are in scope (aside from an optional `--seed` flag for deterministic test/debug reproduction).

## Open Questions

None. All architectural questions (`.bak` backup retention, zero-count tasks and empty assignable pools, flat YAML top-level keys including `vacant_rooms`, observable-only drift detection, raw TTF embedding, pure-Go PDF verification, and 4-package consolidation) have been resolved and incorporated into the Technical Plan below.

## Critical User Journeys (CUJs)

### CUJ 1: Weekly Schedule Generation by a Non-Programmer Successor

* **Given**: A successor has downloaded `assign-table.exe` into a working folder on Windows alongside a valid `./input.yaml` (updated with the current week's `title` and any room/role changes) and an optional valid `./history.json` from prior weeks.
* **When**: The successor runs `.\assign-table.exe validate` and then `.\assign-table.exe generate` in Windows PowerShell 5.1.
* **Then**:
  * `validate` prints a Japanese summary of floors, total rooms, facilities, vacant rooms, fixed roles, and resolved `"auto"` counts, exiting with status `0`.
  * `generate` assigns every assignable room using the `N = 4` recency-cost solver, verifies all runtime invariants, writes `./output.pdf` (1 page per floor in ascending numeric order followed by per-floor × per-task reverse lookup sheets), writes the updated history via a temporary file and rename (retaining the latest 4 rounds), prints a Japanese summary, and exits with status `0`.

### CUJ 2: Catching Manual Configuration Mistakes Before Generation

* **Given**: An operator edits `./input.yaml` in Windows Notepad and introduces a mistake (such as a UTF-8 BOM, a tab or full-width space in line indentation, a room listed in more than one of `facilities`, `vacant_rooms`, and `fixed_roles`, a room omitted from `floor_tasks`, a room number like `201` placed under floor `1`, explicit task counts exceeding assignable rooms, or a floor exceeding 60 rooms).
* **When**: The operator runs `.\assign-table.exe validate` (or `.\assign-table.exe generate`).
* **Then**: UTF-8 BOM is stripped without error; encoding, pre-parse indentation, and YAML syntax errors report line numbers (without a YAML path) and stop before structural validation, while all post-parse structural errors are reported in UTF-8 Japanese error messages (in interactive PowerShell 5.1 consoles without CP932 mojibake) with YAML path and `line:col` details; the process exits with a non-zero status code; and neither `./output.pdf` nor `./history.json` is created or modified.

### CUJ 3: Roster or Task Changes Without Manual History Reset

* **Given**: `./history.json` contains prior rounds from earlier weeks, and the operator updates `./input.yaml` for a new term (adding or removing rooms, moving rooms into/out of `facilities`, `vacant_rooms`, or `fixed_roles`, or renaming a task such as `トイレ1期` to `トイレ1期(手前)`) without deleting `./history.json`.
* **When**: The operator runs `.\assign-table.exe generate`.
* **Then**: The tool detects observable differences against the latest recorded `assignments` (rooms added to or removed from the active assigned set, fixed-role changes, or task/role names in the latest round missing from current config—without attempting to distinguish brand-new rooms from rooms moved out of prior `facilities` or `vacant_rooms`), prints an itemized Japanese warning to `stderr` advising deletion of `./history.json` if a reset is desired, completes assignment using matching `(room, task)` history, writes a verified `./output.pdf`, updates `./history.json`, and exits with status `0`.

### CUJ 4: Recovering When `output.pdf` Is Locked on Windows

* **Given**: The operator ran `generate` once, opened `./output.pdf` in Microsoft Edge or Adobe Acrobat, spotted a typo in `title`, edited `./input.yaml`, and left `./output.pdf` open in the viewer.
* **When**: The operator runs `.\assign-table.exe generate`.
* **Then**: The tool detects the Windows file-lock or access-denied error when writing `./output.pdf`, prints a Japanese message instructing the operator to close `./output.pdf` (and check file/folder permissions on access denial) and re-run, exits with status `1`, and leaves `./history.json` untouched.

## Technical Plan (Architecture)

### 1. System Pipeline and Component Boundaries

`assign-table` is organized as a linear four-stage pipeline across four `internal/` packages (`internal/config`, `internal/solver`, `internal/history`, `internal/pdf`) plus `cmd/assign-table`. Both `validate` and `generate` share the exact same validation path (Stage 1 config validation plus Stage 2 history loading and drift inspection) so `validate` catches every configuration, encoding, and history-syntax failure before `generate` runs.

```text
                       +-----------------------+
                       | ./input.yaml          |
                       | ./history.json (opt.) |
                       +-----------+-----------+
                                   |
                                   v
+----------------------------------------------------------------------+
| Stage 1: Config Loader & Validator (internal/config)                 |
|  - Strip UTF-8 BOM; reject UTF-16/invalid UTF-8/leading \t & U+3000  |
|  - Parse yaml.Node (strict keys, no duplicates, preserve order)      |
|  - Expand bounded "101..9999" ranges; enforce floor/room invariants  |
|  - Check disjointness, zero orphan rooms, quotas, <= 60 rooms/floor  |
+----------------------------------+-----------------------------------+
                                   | *ValidatedConfig
                                   v
+----------------------------------------------------------------------+
| Stage 2: History & Solver Engine (internal/history, internal/solver) |
|  - Load schema_version=1 history (fail on corrupt/legacy/0B JSON)    |
|  - Detect observable diffs vs latest round -> warnings on stderr     |
|  - Fixed roles: direct assignment (one role per listed room)         |
|  - Per floor: N=4 decaying int64 Hungarian solver + seeded tie-break |
|  - Runtime Gate A: O(m^2) optimality + bijection + coverage/quotas   |
+----------------------------------+-----------------------------------+
                                   | *AssignmentResult
                                   v
+----------------------------------------------------------------------+
| Stage 3: Document Projection (internal/pdf)                          |
|  - Floor pages: numeric floor sort, maxRowsPerCol=30 (1 or 2 cols)   |
|  - Reverse sheets: numeric floor -> YAML-ordered tasks -> asc rooms  |
|  - Omit 0-count tasks and empty floors from reverse lookup sheets    |
|  - Runtime Gate B: floor-view multiset == reverse-view multiset      |
+----------------------------------+-----------------------------------+
                                   | *DocumentViewModel
                                   v
+----------------------------------------------------------------------+
| Stage 4: PDF Renderer & Commit (internal/pdf, internal/history)      |
|  - Register //go:embed raw NotoSerifJP-Bold.ttf (no compression)     |
|  - Render complete A4 PDF via signintech/gopdf into memory           |
|  - Write ./output.pdf first (translate Windows lock/access errors)   |
|  - Copy ./history.json -> ./history.json.bak; CreateTemp+rename JSON |
+----------------------------------------------------------------------+
```

### 2. Input Configuration Schema (`./input.yaml`)

The configuration uses six fixed lowercase `snake_case` top-level keys parsed directly from `go.yaml.in/yaml/v3` `yaml.Node` trees (never decoded into unordered Go `map[string]any`).

```yaml
title: "清掃割り振り表　（2026-12-13 -> 2026-12-17）"

floors:
  1: ["101..149"]
  2: ["201..249"]
  # Supports mixed integers and inclusive ranges, 3-digit (101..999) and 4-digit (1001..9999).
  # Example: [101, "102..110", 115]

facilities:
  - 101
  - "127..133"
  - 224

vacant_rooms:
  - 149
  - 230

fixed_roles:
  寮長: [225]
  指導寮生: [111, 201, 211, 227]
  整美委員: [110, 112, 126, 202]

floor_tasks:
  1:
    フロア: 2
    トイレ1期(手前): 3
    トイレ2期(奥側): 3
    ゴミ分別: 3
    洗濯室: 2
    自室清掃: auto
  2:
    フロア: 5
    トイレ1期(手前): 3
    トイレ2期(奥側): 3
    ゴミ分別: 3
    洗濯室: 2
    1Fシャワー1: 2
    自室清掃: auto
```

#### Schema and Validation Rules

1. **Encoding and pre-parse checks**:
   * Reject inputs exceeding `1 MiB` (`1,048,576` bytes) before decoding.
   * Strip an optional leading UTF-8 BOM.
   * Reject UTF-16 LE/BE BOMs and invalid UTF-8 byte sequences with a Japanese error instructing the operator to save as UTF-8.
   * Scan the leading whitespace of every line before YAML parsing; reject any line containing an ASCII tab (`\t`) or full-width space (`U+3000`) in leading indentation with a line-numbered Japanese diagnostic (while allowing `U+3000` inside scalar values such as `title`).
   * Encoding, pre-parse indentation, size-limit, empty-file, multi-document, and YAML syntax errors halt before structural validation with line-numbered diagnostics. Once parsed, all structural errors are collected in a single pass with YAML path and `(line:col)` locations.
2. **Strict YAML subset and structure**:
   * Top-level keys must be a subset of `{title, floors, facilities, vacant_rooms, fixed_roles, floor_tasks}`. Unknown or duplicated keys at any mapping level fail validation.
   * Reject empty files, multi-document streams (more than one document; an optional single leading `---` header is allowed), YAML aliases (`*anchor`), unreferenced `&anchor` definitions, merge keys (`<<`), custom `!tag`s, and YAML node nesting deeper than `16` levels.
   * String scalar strictness and control characters: `title`, `fixed_roles` keys, and `floor_tasks[F]` keys must have YAML scalar tag `!!str` (rejecting unquoted scalars tagged `!!int`, `!!bool`, `!!float`, or `!!null`, such as `title: 2026` or `title: true`). Trim leading/trailing whitespace via `strings.TrimSpace` when storing and comparing `title`, role names, and task names (so `"フロア"` and `"フロア "` collide as duplicates); reject empty trimmed strings and ASCII control runes (`< 0x20` or `0x7F`).
   * Integer scalar strictness: floor keys, room integers, and explicit task counts must be unquoted YAML `!!int` scalars matching `^(0|[1-9][0-9]*)$` on `node.Value` (rejecting quoted strings such as `"1"`, `"101"`, `"3"`, leading zeroes like `0101`, `+101`, `1_01`, floats, and `0x`/`0o`/`0b` literals).
   * `title` must be non-empty after trimming.
   * `floors` must be a non-empty mapping of integer floor keys (`1..99`) to non-empty room lists.
   * Optional top-level sections use type-specific empty defaults:
     * `facilities` and `vacant_rooms` (sequence fields): omitted, `null`, or `[]` default to empty (`{}` fails type validation). `vacant_rooms` behaves identically to `facilities` (excluded from task assignment and rendered as blank rows) so operators can edit move-in/move-out vacancies separately from permanent facility rooms.
     * `fixed_roles` (mapping field): omitted, `null`, or `{}` default to empty (`[]` fails type validation). An empty room list under a `fixed_roles` key (e.g., `寮長: []`) is valid: it assigns zero rooms and is omitted from reverse lookup sheets while reserving the role name against `floor_tasks` collisions.
     * `floor_tasks` (mapping field): required whenever any floor has `len(pool(F)) > 0`. If every floor has `len(pool(F)) == 0`, top-level `floor_tasks` may be omitted, `null`, or `{}`. Likewise, for any individual floor with `len(pool(F)) == 0`, `floor_tasks[F]` may be omitted, `null`, or `{}`.
3. **Room specification and bounded range literals**:
   * Room lists in `floors`, `facilities`, `vacant_rooms`, and `fixed_roles` accept unquoted base-10 integers and inclusive range strings (`!!str`) matching `^[1-9][0-9]{2,3}\.\.[1-9][0-9]{2,3}$`.
   * Every resolved room integer `r` must satisfy `101 <= r <= 9999` and `1 <= r % 100 <= 99` (floor `F = r / 100`, supporting floors `1..99` and rejecting `99`, `100`, `200`, `1000`, and 5+ digit numbers).
   * Range literals must satisfy `101 <= start <= end <= 9999` and `start / 100 == end / 100` (same-floor constraint, because any cross-floor inclusive range necessarily crosses a multiple of 100 that violates `1 <= r % 100 <= 99`). This caps every range expansion at `<= 99` rooms before slice allocation.
   * Inside `floors[F]`, every room must satisfy `r / 100 == F`, have no duplicates, and total `len(floors[F]) <= 60` (guaranteeing single-page A4 fit at 30 rows × 2 columns).
4. **Global partition, name-disjointness, and coverage invariants**:
   * Every room in `facilities`, `vacant_rooms`, and `fixed_roles` must exist in `floors`.
   * No room may appear twice within `facilities`, within `vacant_rooms`, within a single role, across two different `fixed_roles`, or across any pair among `facilities`, `vacant_rooms`, and `fixed_roles`.
   * No `fixed_roles` key may match any task name declared in `floor_tasks` on any floor (after trimming whitespace).
   * For each floor `F`, define `pool(F) = floors[F] \ (facilities ∪ vacant_rooms ∪ fixed_roles)`.
   * Every floor key in `floor_tasks` must exist in `floors`.
   * If `len(pool(F)) > 0`, `floor_tasks[F]` **must** exist and define at least one task (otherwise orphan rooms fail validation with exact missing room numbers).
   * If `len(pool(F)) == 0`, `floor_tasks[F]` may be omitted, `null`, or `{}`, or may declare tasks whose explicit/auto quotas all resolve to `0`.
5. **Task quota rules (zero-count policy)**:
   * Every task name must be non-empty after trimming; duplicate trimmed task names within the same floor fail validation.
   * Each task value is either a non-negative base-10 integer (`>= 0`) or the exact lowercase string `"auto"`.
   * At most one `"auto"` task is allowed per floor.
   * With `"auto"`: `auto_count = len(pool(F)) - sum(explicit)`. Validation fails if `auto_count < 0`. `auto_count == 0` is permitted and printed explicitly in the `validate`/`generate` summary so operators notice unintended zeroes.
   * Without `"auto"`: `sum(explicit)` must equal `len(pool(F))` (both excess and under-allocation fail validation).

### 3. Assignment Algorithm and Cost Model (`N = 4`)

Each floor with `len(pool(F)) > 0` is solved independently. Rooms in `fixed_roles` bypass the solver and receive their declared role directly.

#### Cost Matrix Construction

Let `m = len(pool(F))` (`1 <= m <= 60`). Expand `floor_tasks[F]` (excluding any task whose resolved quota is `0`) into `m` task slots `slot[0..m-1]`. For room `r` and slot `j` with task name `t`, inspect the latest `N = 4` rounds in `history.json`, where lag `d = 1` is the most recent round and `d = 4` is the fourth most recent round:

```text
W(1) = 1_000_000   (repeat from 1 round ago)
W(2) =    10_000   (repeat from 2 rounds ago)
W(3) =       100   (repeat from 3 rounds ago)
W(4) =         1   (repeat from 4 rounds ago)

C(r, t) = sum over d in {1, 2, 3, 4} where history[d][r] == t of W(d)
```

Because `m <= 60` and the weight base is `100`:

* Maximum sum of `d = 4` costs across the entire floor is `60 < W(3)`.
* Maximum sum of `d = 3, 4` costs across the entire floor is `6,060 < W(2)`.
* Maximum sum of `d = 2, 3, 4` costs across the entire floor is `606,060 < W(1)`.
* Maximum total floor cost is `<= 60 * 1,010,101 = 60,606,060`, fitting inside `int64` without overflow.
* Note: The `100x` base maintains strict lexicographic dominance for any `m <= 99`; raising the layout cap above `99` would require a larger weight base.

Minimizing `sum(C(r_i, t_i))` across a floor guarantees **lexicographic floor-wide optimality**: it minimizes `d = 1` back-to-back repeats first (achieving zero whenever `2 * quota <= m`, `max(0, 2 * quota - m)` when quotas match the previous round, and `max(0, quota + q_prev - m)` in general), then `d = 2`, then `d = 3`, then `d = 4`. No cumulative count beyond `N = 4` is added.

#### Solver, Tie-Breaking, and Runtime Optimality Certificate

* **Solver**: Potential-based `O(m^3)` Hungarian algorithm operating on `int64` (no `float64`) inside `internal/solver` with zero external dependencies. Pre-implementation target latency for `m <= 60` across 10 floors is under `1 ms`.
* **Seeded tie-breaking**: When `--seed` is omitted, draw a non-negative 63-bit integer seed (`int64(u64 & ((1<<63)-1))`) from `crypto/rand` so every generated seed fits inside signed `int64` for `history.json` persistence and `--seed <int64>` replay; when `--seed <int64>` is passed explicitly, any valid signed `int64` is accepted. Each floor `F` constructs its own isolated `math/rand/v2` PCG stream keyed by `(seed, F)` to permute row (room) and column (slot) order before building the cost matrix. Because the permutation preserves integer costs `C(r, t)`, minimum-cost ties break without deterministic index bias toward low-numbered rooms.
* **Runtime primal-dual and coverage certificate (Gate A)**: Before inspecting the solver's dual variables, handle `m == 0` with empty slice returns and zero cost. For `m >= 1`, verify in `O(m^2)` that:
  1. `cost` is a square `m × m` matrix and `match`, `u`, `v` each have length `m`.
  2. `match` is a bijection on `0..m-1` (every `match[i]` is in `[0, m)` with no duplicate column indices).
  3. `u[i] + v[j] <= C[i][j]` for all `0 <= i, j < m` (dual feasibility).
  4. `u[i] + v[match[i]] == C[i][match[i]]` for all `0 <= i < m` (complementary slackness).
  5. `sum_{i=0}^{m-1} C[i][match[i]] == totalCost` (objective equality).
  6. Post-unpermutation assignment integrity on `*AssignmentResult`: every room in `pool(F) ∪ fixed_roles` is assigned once, zero `facilities` or `vacant_rooms` appear in `RoomTasks`, every `fixed_roles` room maps to its declared role, and every floor's assigned task counts match its validated quotas.

Any Gate A violation aborts immediately before PDF rendering or disk writes.

### 4. History Persistence (`./history.json`), Drift Detection, and Commit Order

#### Versioned JSON Schema

```json
{
  "schema_version": 1,
  "window_size": 4,
  "next_round": 2,
  "rounds": [
    {
      "round": 1,
      "generated_at": "2026-12-14T08:30:00+09:00",
      "title": "清掃割り振り表　（2026-12-13 -> 2026-12-17）",
      "seed": 48291038472910234,
      "assignments": {
        "103": "フロア",
        "104": "ゴミ分別",
        "110": "整美委員"
      }
    }
  ]
}
```

* `rounds` stores at most the latest `4` entries in chronological order (oldest first, newest last). `next_round` starts at `1` on first initialization and increments by `1` on each successful `generate` run. `generated_at` uses RFC 3339 timestamps with local offset.
* `assignments` maps stringified room number (`"103"`) to assigned task name (for both `floor_tasks` and `fixed_roles`; `facilities` and `vacant_rooms` are omitted).
* **Missing file**: First run initializes empty history (`schema_version: 1`, `window_size: 4`, `next_round: 1`, `rounds: []`) with no warning.
* **Validation on load**: Enforce `<= 1 MiB` file size and strip an optional leading UTF-8 BOM. Reject 0-byte files, invalid JSON, `schema_version != 1` (including the legacy cumulative-count format), `window_size != 4`, `next_round < 1`, `len(rounds) > 4`, `round < 1`, non-monotonic `round` numbers or `round >= next_round`, non-canonical room keys in `assignments` (must match `^(10[1-9]|[1-9][0-9]{2,3})$` with `101 <= r <= 9999` and `1 <= r % 100 <= 99`, rejecting `"200"`, `"0103"`, `"+103"`), or empty task names. On failure, exit `1` and print a Japanese message advising the operator to delete or move `./history.json` without modifying the file.
* **Observable drift detection**: When `len(rounds) > 0`, compare `ValidatedConfig` against the newest entry in `rounds` (ignoring `title`) and report only differences observable from stored `assignments`:
  1. Rooms added to or removed from the active assigned set (`pool(F) ∪ fixed_roles` across all floors, covering floor membership changes and transitions into or out of `facilities` / `vacant_rooms`).
  2. Task or role names recorded in the latest round on floor `F` that no longer exist in `floor_tasks[F] ∪ fixed_roles`.
  3. Rooms whose current `fixed_roles` assignment differs from their latest recorded assignment (when a latest recorded assignment exists), or rooms currently in `pool(F)` whose latest recorded assignment matches a current `fixed_roles` name (unambiguous because `fixed_roles` and `floor_tasks` names are disjoint).

  On any mismatch, print an itemized Japanese warning to `stderr` recommending manual deletion of `./history.json` if a reset is desired, and proceed using matching `(room, task)` history entries.

#### Write-PDF-First Commit Order (Windows File-Lock Safety)

1. Execute Stages 1–3 and render the entire PDF in memory.
2. Write `./output.pdf` directly (refusing to follow symlinks via `Lstat` check when existing), flush to disk, and close the handle. On Windows sharing/lock errors (`32`, `33`), print `output.pdf が他のアプリで開かれています。閉じてから再実行してください。` and exit `1`; on Windows access denied (`5`), print `output.pdf に書き込めません。他のアプリで開いている場合は閉じ、読み取り専用やフォルダ権限も確認してから再実行してください。` and exit `1` — in both cases leaving `./history.json` untouched and creating no `.bak`/`.tmp` files.
3. Only after `./output.pdf` succeeds:
   * If `./history.json` already exists, copy its exact bytes to `./history.json.bak` (overwriting any previous `.bak`) and flush to disk.
   * Append the new round, retain at most the latest 4 entries in `rounds`, serialize pretty-printed sorted JSON to a unique temp file in `.` (`os.CreateTemp(".", "history.json.tmp-*")`), flush, close, and rename it to replace `./history.json`.
   * If any Step 3 operation fails after Step 2 succeeded, remove the leftover temp file, print a Japanese error stating that `./output.pdf` was updated while `./history.json` could not be saved (advising the operator to resolve any disk/lock issue and re-run or delete `./output.pdf`), and exit `1`.

### 5. Document Projection and PDF Layout (`./output.pdf`)

#### Embedded Font Asset

* Workspace `NotoSerifJP-Bold.ttf` (`7.32 MB`) is a static TrueType font (`sfnt = 0x00010000`, `glyf` outlines present, no `CFF`/`fvar` tables).
* Store the uncompressed `NotoSerifJP-Bold.ttf` and SIL OFL-1.1 `OFL.txt` under `internal/pdf/assets/` and embed both with `//go:embed`. Register the raw bytes directly with `github.com/signintech/gopdf` (`AddTTFFontData`), which handles TrueType glyph subsetting and `/ToUnicode` CMap emission.

#### Page Layout Rules (A4 Portrait: `210mm × 297mm`)

Let `K` denote the number of declared floors in ascending numeric order (`1 <= K <= 99`). All pages use `12mm` margins on all four sides (printable region: `x = 12mm..198mm`, `width = 186mm`, `y = 12mm..285mm`, `height = 273mm`). Line thickness for table borders is `0.25mm`.

1. **Floor Assignment Pages (Pages `1..K`)**:
   * Ordered by ascending numeric floor (`1 < 2 < ... < 99`).
   * **Header**: `title` at `x = 12mm, y = 12mm` starting at `16pt` and shrinking in `0.5pt` steps down to `8pt` via `MeasureTextWidth` to fit `186mm` (wrapping up to 2 lines at `8pt`, truncating line 2 with `...` only if wider than `372mm` across 2 lines so it stays above `N階`); centered floor label `N階` at `16pt` (`y = 24mm`). No subtitle and no generation timestamp.
   * **Table**: Starts at `y = 36mm`, **with no column header row** (matching the baseline floor sheets). Rooms on the floor are sorted ascending. Split at fixed `maxRowsPerCol = 30` with fixed row height `7.6mm` (`30 × 7.6mm = 228mm`, ending at `y = 264mm <= 285mm`):
     * `len(rooms) <= 30`: single column at `x = 12mm`, width `89mm` (`17mm` centered room number at `10pt` + `72mm` left-aligned task name with `2mm` horizontal padding).
     * `31 <= len(rooms) <= 60`: two `89mm` columns separated by an `8mm` gutter (`x = 12mm` for `rooms[0:30]`, `x = 109mm` for `rooms[30:]`).
   * Rows for `facilities` and `vacant_rooms` render with an empty task cell. Task names start at `10pt` and shrink in `0.5pt` steps down to `6pt` via `MeasureTextWidth` to fit `68mm` usable width; if still wider at `6pt`, wrap onto at most 2 rune-broken lines at `5.5pt` (truncating line 2 with `...` if an extreme string exceeds `136mm` across 2 lines).
2. **Reverse Lookup Sheets (Pages `K+1..end`)**:
   * Omitted if no floor has any assigned rooms. Otherwise starts on a new page immediately after page `K`.
   * **Repeated page header**: `title` top-left (`14pt` shrinking in `0.5pt` steps down to `8pt`, max 2 lines + `...` above `逆引きシート`) and centered `逆引きシート` (`14pt` at `y = 23mm`). Table content renders inside `y = 34mm..285mm`.
   * Grouped by ascending numeric floor (`1階`, `2階`, ...). Floors with `0` assigned rooms (neither non-zero `floor_tasks` nor non-empty `fixed_roles`) are omitted from reverse lookup sheets.
   * Per-floor section layout:
     * Floor heading `N階` (`12pt`, left-aligned at `x = 12mm`, `7mm` height; `3mm` vertical gap before subsequent floor headings only when continuing on the same page, omitted when starting at `y = 34mm`).
     * Column header row (`9.5pt`, `#EEEEEE` background fill, `7mm` height) with exact Japanese headers across `186mm`: `担当箇所` (`48mm`, left-aligned `2mm` padding), `人数` (`16mm`, centered), `部屋番号` (`122mm`, left-aligned `2mm` padding -> `118mm` usable).
     * Task rows in YAML declaration order: first `floor_tasks[F]` in YAML order, then `fixed_roles` with at least one room on floor `F` in YAML order; tasks with `0` assigned rooms on floor `F` are omitted.
     * Task names start at `9.5pt` and shrink in `0.5pt` steps down to `6.5pt` to fit `44mm` usable width (wrapping onto multiple rune lines at `6.5pt` if still wider). Count displays the centered integer string (e.g., `3`) at `9.5pt`. Room numbers are rendered at `9.5pt`, sorted ascending, formatted as `", "`-separated decimals (`106, 107, 124`), and wrapped at `", "` token boundaries via `MeasureTextWidth` against `118mm` (retaining trailing commas on wrapped lines, never splitting digits mid-number).
     * Row height is `max(taskLines, roomLines) * 5.0mm + 3.0mm`.
   * **Keep-with-next and continuation pagination**: Keep `floor heading (7mm) + column header (7mm) + first task row` together as an indivisible 3-element unit; if their combined height exceeds the remaining height below `y = 285mm`, start a new page before drawing the floor heading. When subsequent rows of the same floor overflow onto the next page, draw the page header, continuation heading `N階（続き）` (`11pt`, left-aligned at `x = 12mm`, `6mm`), and the repeated column header row (`7mm`) before continuing rows.
3. **Runtime Cross-View Invariant (Gate B)**:
   * Before rendering PDF bytes, `internal/pdf` asserts that the multiset of `(room, task)` pairs across all floor pages (excluding blank `facilities` and `vacant_rooms` rows) equals the multiset of `(room, task)` pairs across all reverse lookup sections.

### 6. CLI Interface and Windows PowerShell 5.1 Support

* **Subcommands** (parsed via `main() { os.Exit(run(os.Args[1:])) }` using Go stdlib `flag.FlagSet` with English default diagnostics suppressed in favor of Japanese error text):
  * `assign-table validate`: Runs Stage 1 + history loading and drift inspection; prints a Japanese summary (`stdout`) covering floor count, total rooms, facilities, vacant rooms, fixed roles, resolved `auto` values (highlighting any `auto = 0`), and history status, plus any drift warnings on `stderr`; exits `0` on valid config (including when drift warnings are present), `1` on validation/history/IO errors, `2` on invalid flags or extra positional arguments.
  * `assign-table generate [--seed <int64>]`: Runs Stages 1–4; prints a Japanese summary (`stdout`) of generated pages, resolved `auto` counts, and written files, plus any drift warnings on `stderr`; exits `0` on success (even with drift warnings), `1` on validation/solver/PDF/commit errors, `2` on invalid flags (e.g., non-integer `--seed`) or extra positional arguments. Passing `--seed 0` explicitly selects deterministic seed `0` (distinguished from omitted `--seed` via `flag.FlagSet.Visit`).
  * `assign-table version`: Prints only the build version (injected via `-ldflags`) and exits `0` (exits `2` on unexpected args/flags).
  * `assign-table license`: Prints only the embedded SIL OFL-1.1 font license text and exits `0` (exits `2` on unexpected args/flags).
  * `-h` / `--help` (both top-level and after `validate` / `generate` / `version` / `license` via `errors.Is(err, flag.ErrHelp)`): Prints Japanese usage instructions to `stdout` and exits `0`.
  * Invoking with no arguments or an unknown subcommand prints Japanese usage instructions (showing `.\assign-table.exe validate` and `.\assign-table.exe generate`) to `stderr` and exits `2`.
* **Windows console & path diagnostics**:
  * On Windows (`windows` build tag), inspect console attachment on both `STD_OUTPUT_HANDLE` and `STD_ERROR_HANDLE` (`GetConsoleMode`); when either handle is attached to an interactive console, save `GetConsoleOutputCP()`, switch console output code page to UTF-8 (`65001`), and restore the saved code page via `defer` inside `run(...)` before `main()` calls `os.Exit` so subsequent PowerShell 5.1 commands keep their original console code page.
  * Whenever `./input.yaml` is missing, print its resolved absolute path; if `./config.yaml` or `./input.yaml.txt` exists in the same directory, print a specific Japanese hint explaining the expected filename.

## Alternatives Considered

### Alternative A: Arbitrary-Depth YAML Tree + Custom Set-Expression DSL (`-`, `+`, `*`) + `<N>_FLOOR` / `PRIMARY` Keys

* **Pros**: Allows arbitrary grouping hierarchies and reusable named room subsets for non-cleaning scheduling layouts without modifying Go code (as originally envisioned in [SPEC.md](../../SPEC.md)).
* **Cons**: Requires a polymorphic YAML AST, expression lexer/parser, operator-precedence rules, parent-node union expansion, and DAG cycle detection. Duplicate floor encoding (`<N>_FLOOR` keys alongside `room / 100`) and path indirection already caused broken references in the prototype `config.yaml` (`PRIMARY.ALL_ROOMS.1_FLOOR` / `PRIMARY.FACILITIES` vs `"all_rooms.1F - facility - posts"`), creating syntax errors for non-programmer successors.
* **Trade-off Rationale**: Supersedes [SPEC.md](../../SPEC.md)'s dynamic tree/DSL design because parser and expression complexity conflicted with systematic invariant verification and unattended operation by non-programmers. Replaced with the flat 6-key static schema (`title`, `floors`, `facilities`, `vacant_rooms`, `fixed_roles`, `floor_tasks`) and bounded `"101..149"` range literals.

### Alternative B: Dynamic `x1`-Boundary Two-Column Split (`<= 10` Rooms → 1 Column)

* **Pros**: Splits columns on decade boundaries (`x1` room numbers ending in `1`, such as `131`) across varied floor sizes, matching `31` on 49-room floors as described in [SPEC.md](../../SPEC.md).
* **Cons**: Ambiguous when multiple `x1` boundaries satisfy `left >= right` (left column row count at least right column row count, e.g., `31` and `41` on 49 rooms), breaks on sparse floors lacking a valid `x1` split (e.g., `105..119`), and risks overflowing A4 height when a floor exceeds 60 rooms.
* **Trade-off Rationale**: Supersedes [SPEC.md](../../SPEC.md)'s `31`-room rule with fixed `maxRowsPerCol = 30` (and a 60-room/floor validation cap), which reproduces `101..130` | `131..149` on 49-room floors, handles `<= 30` rooms as one column, and guarantees single-page vertical fit without shrinking row height.

### Alternative C: Implicit `title`-Keyed Upsert in `history.json`

* **Pros**: Re-running `generate` after fixing a typo in the same week replaces the latest round automatically instead of appending a duplicate draft entry, with zero extra CLI flags.
* **Cons**: Relies on the operator remembering to change `title` every week; forgetting to update `title` silently overwrites the previous week's assignment history without error.
* **Trade-off Rationale**: Implicit `title`-keyed overwriting risks silent history loss whenever `title` is reused unchanged. Unconditional round appending paired with 1-generation `./history.json.bak` backup keeps every run's state transition explicit.

### Alternative D: Composite Recency + Long-Term Cumulative Fairness Cost Model

* **Pros**: Balances rare duties evenly over an entire semester or academic year in addition to avoiding recent repeats (superseding [SPEC.md](../../SPEC.md)'s cumulative-evenness framing).
* **Cons**: Adds secondary weight tuning, newcomer baseline-bias edge cases when residents move in mid-term, and unbounded or long-lived state requirements.
* **Trade-off Rationale**: Dormitory operations require avoiding consecutive repeats over the latest `N = 4` rounds rather than equalizing multi-month totals. Excluding long-term cumulative balancing keeps the lexicographic `int64` cost matrix minimal and eliminates newcomer baseline bias.

### Alternative E: External Co-Located `NotoSerifJP-Bold.ttf` File Beside `assign-table.exe`

* **Pros**: Keeps the Go executable smaller (`~3–5 MB` instead of `~10–12 MB`) and lets operators swap fonts without rebuilding.
* **Cons**: Google Fonts downloads can contain variable fonts or nested `static/` archives, so non-programmers on Windows may place an incompatible file, omit the `.ttf` when moving `assign-table.exe`, or launch from another working directory.
* **Trade-off Rationale**: Embedding raw `NotoSerifJP-Bold.ttf` (`7.32 MB`, SIL OFL-1.1 attributed) via `//go:embed` eliminates external font path failures, variable-font incompatibilities, and runtime decompression overhead in exchange for a ~7 MB larger static executable.

### Alternative F: Dedicated `PRINT` YAML Section & PDF Header Subtitle/Timestamp

* **Pros**: Decouples PDF page membership from room numbers and displays separate subtitle metadata or generation timestamps on each page (as in [SPEC.md](../../SPEC.md) and the prototype PDF).
* **Cons**: Duplicates room definitions already declared in `floors`, risking mismatches between `floors` and `PRINT`; `title` already includes the schedule date range, making subtitle and timestamp redundant.
* **Trade-off Rationale**: Supersedes [SPEC.md](../../SPEC.md) because `floors` plus `room / 100` uniquely determines floor pages without a `PRINT` section, and page headers are restricted to `title` and `N階`.

### Alternative G: Backward Compatibility with Legacy Cumulative `history.json`

* **Pros**: Preserves historical counts from the previous prototype's `history.json`.
* **Cons**: The legacy flat map (`map[room]map[task]int`) discards round order and cannot reconstruct which tasks occurred 1–4 rounds ago; adding migration logic introduces one-time code with no ongoing value after reset.
* **Trade-off Rationale**: Starting fresh with versioned round-ordered `history.json` (`schema_version: 1`) avoids carrying legacy schema ambiguity. Unrecognized legacy files are rejected with a Japanese delete/move instruction without overwriting them.

### Alternative H: Cross-Floor Reverse-Lookup Aggregation (`2F大浴場`, `fixed_roles`)

* **Pros**: Groups all rooms assigned to a multi-floor duty (such as a shared bath across multiple floors) or all committee members under one unified attendance list.
* **Cons**: Requires either hardcoding domain names or introducing an opt-in merge configuration (`merge_in_reverse_lookup`) and separate layout rules for unified vs per-floor sections.
* **Trade-off Rationale**: Keeping reverse lookup per floor × per task preserves arbitrary task naming and uniform projection rules without special-case merge logic.

### Alternative I: Skipping 1-Generation `.bak` History Backup

* **Pros**: Omitting `./history.json.bak` keeps one fewer file in the working directory.
* **Cons**: Without a local backup, an operator who notices a typo after running `generate` has no single-step rollback without adding an `undo` subcommand or expanding `rounds` beyond `N = 4`.
* **Trade-off Rationale**: Copying existing `./history.json` to `./history.json.bak` on each successful run provides single-step manual recovery while keeping `history.json` bounded to `N = 4`.

### Alternative J: Rejecting Zero-Count (`0` / `auto == 0`) Tasks

* **Pros**: Failing validation on `0` or `auto == 0` catches accidental zero quotas immediately at validation time.
* **Cons**: Rejecting `0` forces non-programmers to delete and later re-type YAML task lines during weeks when a task is paused or `vacant_rooms` additions reduce `auto` to `0`.
* **Trade-off Rationale**: Permitting `0` and `auto == 0` (omitting `0`-count rows from the reverse lookup sheet while printing explicit `auto = 0` notices in CLI output) protects non-programmers from unnecessary YAML edits.

### Alternative K: Archived or Unsuitable Go Libraries (`gopkg.in/yaml.v3`, `gofpdf`, `go-pdf/fpdf`, `maroto`, `cobra`, Float Hungarian Libraries, `pgregory.net/rapid`)

* **Pros**: Widely referenced in Go examples (`gofpdf`, `gopkg.in/yaml.v3`), high-level grid PDF wrappers (`maroto`), feature-rich CLI scaffolding (`cobra`), or property-test shrinking (`pgregory.net/rapid`).
* **Cons**: `gopkg.in/yaml.v3`, `gofpdf`, and `go-pdf/fpdf` are archived; `gofpdf`/`fpdf` lack automatic CJK TTF subsetting (embedding the full ~7.3 MB font rather than a glyph subset); `maroto` adds another dependency layer and grid abstraction around `gofpdf`/`fpdf`/`gopdf` without simplifying two fixed-geometry tables; `cobra` adds unnecessary dependencies for two primary subcommands (plus `version` and `license`); third-party `float64` Hungarian packages risk precision loss and do not expose dual potentials `(u, v)` for runtime optimality certificates; `pgregory.net/rapid` is an external test dependency unnecessary for uniform random `m × m` integer matrices.
* **Trade-off Rationale**: Using `go.yaml.in/yaml/v3` (`yaml.Node`), `github.com/signintech/gopdf` (CJK TTF subsetting + `MeasureTextWidth`), Go stdlib `flag`, a compact internal `int64` Hungarian solver with Gate A, and deterministic stdlib `math/rand/v2` property loops keeps `go.mod` minimal with two direct runtime dependencies and zero CGO.

## Risks & Limits

* **Input and Local File Security**:
  * Unbounded YAML/JSON files, deep YAML nesting, or untrusted working-directory symlinks could trigger memory exhaustion, stack overflow, or unintended file overwrites in shared directories. Mitigated by enforcing a `1 MiB` limit on `./input.yaml` and `./history.json`, a `16`-level YAML depth cap, `<= 99` rooms per range literal, symlink `Lstat` refusal when writing `./output.pdf`, `os.CreateTemp(".", "history.json.tmp-*")` for history replacement, `go.sum` dependency pinning, and `SHA256SUMS.txt` release checksums.
* **Windows SmartScreen and Antivirus Heuristic Quarantine**:
  * Unsigned static Go Windows executables with embedded font blobs can trigger Windows Defender SmartScreen warnings or heuristic quarantine. Partially addressed by documenting SmartScreen bypass steps in `README.txt` and publishing `SHA256SUMS.txt` alongside reproducible `-trimpath` builds; unsigned executables may still require manual user approval or an antivirus exclusion.
* **Divergent `./output.pdf` and `./history.json` on Step 3 Failure**:
  * Because `./output.pdf` is written first, an I/O failure or transient sync lock (e.g., OneDrive or antivirus scan) during Step 3 leaves the new `./output.pdf` on disk while `./history.json` still reflects the previous round. Mitigated by removing the temporary file on error, retaining `./history.json.bak`, and printing a Japanese recovery message instructing the operator to resolve the disk/lock error and re-run (or remove `./output.pdf`).
* **Hard Scalability Ceiling (`60` Rooms/Floor, `99` Floors) & Cost-Base Coupling**:
  * Single-page A4 geometry caps each floor at `60` rooms (30 rows × 2 columns) and 4-digit room syntax caps floors at `99` (`101..9999`). Separately, the `100x` recency weight base (`[1_000_000, 10_000, 100, 1]`) guarantees lexicographic optimality only while `m <= 99`; any future change allowing `>= 100` rooms/floor requires increasing the weight base.
* **Windows PowerShell 5.1 Output Redirection & Double-Click / CWD Constraints**:
  * Saving and restoring `GetConsoleOutputCP()` keeps interactive PowerShell 5.1 terminals intact without CP932 mojibake, whereas shell pipe/file redirection (`> out.txt`) in PowerShell 5.1 depends on `[Console]::OutputEncoding`. Double-clicking `assign-table.exe` in Windows Explorer invokes it with zero arguments (exiting `2` immediately without pausing), and running from another directory fails to locate `./input.yaml`. Documented in `README.txt`.
* **Rare or Non-JIS Characters Outside `NotoSerifJP-Bold.ttf`**:
  * Unsupported glyphs (emoji or rare kanji) render as font `.notdef` boxes in generated PDFs. Planned mitigation: add `internal/pdf/font_test.go` to check standard dormitory character classes with `IsCurrFontContainGlyph` before release.
* **Stale `./history.json.bak` After Manual Reset**:
  * Deleting only `./history.json` to start a new term leaves the older `./history.json.bak` until the next `generate` overwrites it. `README.txt` advises deleting both files when performing a full reset.

## Non-Functional Requirements

* **Performance & Latency Targets (Pre-Implementation Design Estimates)**:
  * Hungarian assignment target across a 10-floor × 60-room dormitory: `< 1 ms` total (hard supported ceiling: up to 99 floors, 60 rooms/floor).
  * End-to-end `generate` execution target (parse, validate, solve, render PDF, commit): `< 1 s` on standard x86_64 Windows systems.
* **Storage & Artifact Budgets (Design Estimates)**:
  * Single Windows executable target (`CGO_ENABLED=0 GOOS=windows GOARCH=amd64`): `~10–12 MB` including the raw `7.32 MB` embedded `NotoSerifJP-Bold.ttf`.
  * `./history.json` is bounded to `N = 4` rounds (`~15–25 KB` target for ~450 rooms) and does not grow across multi-year operation.
  * `./output.pdf` target footprint: `< 500 KB` via `gopdf` TrueType glyph subsetting.
* **Security, Privacy & Licensing**:
  * Offline local execution with zero network calls, zero telemetry, and zero external runtime dependencies.
  * Embeds `NotoSerifJP-Bold.ttf` under SIL Open Font License 1.1; the full `OFL.txt` notice will be stored in `internal/pdf/assets/OFL.txt`, bundled in GitHub Release archives, and printed via `assign-table license`.
* **Rollout, Recovery & Portability**:
  * Published as a versioned GitHub Release `.zip` archive (`assign-table-<tag>-windows-amd64.zip`) containing `assign-table.exe`, `input.yaml.example`, `README.txt` (to be authored at `docs/OPERATOR_GUIDE_JA.txt`), and `OFL.txt`, accompanied by `SHA256SUMS.txt`.
  * Write-PDF-first commit order ensures `./history.json` is never mutated if `./output.pdf` fails to write; `./history.json.bak` provides 1-step manual rollback by renaming back to `history.json`.

## Additional Resources

* [SPEC.md](../../SPEC.md): Legacy specification documenting original floor-layout intent (superseded by this design and scheduled for update in Phase 6).
* [go.mod](../../go.mod): Existing Go module definition (`module assign.table`, `go 1.27.5`).
* Workspace baseline files (retained through Phases 1–5 for asset extraction and fixture migration, removed in Phase 6): `NotoSerifJP-Bold.ttf` (copied to `internal/pdf/assets/NotoSerifJP-Bold.ttf` in Phase 1), legacy `config.yaml`, and baseline `output.pdf` (1F–9F, 49 rooms/floor, 30 left / 19 right column split).

## Future Improvements

* **Dry-run preview mode (`--dry-run`)**: Generate `./output.pdf` without mutating `./history.json` if future operators request draft previews.
* **Configurable file paths**: Add optional `--input`, `--history`, and `--output` CLI flags if one executable folder is later shared across multiple dormitory buildings.
* **External font override**: Allow an optional `--font <path>` override while retaining the embedded default font.

---

## Detailed Implementation Plan

### Go Toolchain, Module, and Packaging Baseline

* Retain existing module path `assign.table` and pin `go 1.27.5` in `go.mod` (`go-version-file: go.mod` in GitHub Actions workflows).
* Keep direct dependencies in `go.mod` to exactly two zero-CGO runtime libraries:
  * `go.yaml.in/yaml/v3` (ordered `yaml.Node` parsing and exact `(line:col)` locations)
  * `github.com/signintech/gopdf` (pure-Go PDF writer, TTF subsetting, `/ToUnicode` CMaps, `MeasureTextWidth`, `IsCurrFontContainGlyph`)
* Exclude external test/system dependencies (`rapid`, `ledongthuc/pdf`, `pdfcpu`, `golang.org/x/sys`). PDF text verification in `go test` uses a pure-Go `/ToUnicode` stream reader built on stdlib `compress/zlib`.

### File Action Summary

| File Path | Action | Phase |
| :--- | :--- | :--- |
| `go.mod`, `go.sum` | Modify / Create | Phase 1 |
| `.gitignore` | Create | Phase 1 |
| `internal/pdf/assets/NotoSerifJP-Bold.ttf` | Create (copy from root) | Phase 1 |
| `internal/pdf/assets/OFL.txt` | Create | Phase 1 |
| `internal/pdf/font.go`, `internal/pdf/font_test.go` | Create | Phase 1 |
| `internal/config/types.go`, `range.go`, `loader.go`, `validator.go` | Create | Phase 2 |
| `internal/config/config_test.go`, `internal/config/fuzz_test.go` | Create | Phase 2 |
| `testdata/input.valid.yaml`, `input.yaml.example` | Create (migrated) | Phase 2 |
| `internal/history/history.go`, `drift.go`, `commit.go`, `commit_windows.go`, `commit_other.go` | Create | Phase 3 |
| `internal/history/history_test.go`, `commit_test.go` | Create | Phase 3 |
| `internal/solver/hungarian.go`, `cost.go`, `assign.go`, `solver_test.go` | Create | Phase 3 |
| `internal/pdf/projection.go`, `projection_test.go`, `renderer.go`, `pdfextract_test.go`, `renderer_test.go` | Create | Phase 4 |
| `cmd/assign-table/main.go`, `app.go`, `console_windows.go`, `console_other.go`, `main_test.go` | Create | Phase 5 |
| `NotoSerifJP-Bold.ttf`, `config.yaml`, `history.json`, `output.pdf` (repo root) | Delete | Phase 6 |
| `SPEC.md` | Modify | Phase 6 |
| `README.md`, `docs/OPERATOR_GUIDE_JA.txt` | Create | Phase 6 |
| `.github/workflows/ci.yml`, `.github/workflows/release.yml` | Create | Phase 6 |

---

### Phased Execution Plan

#### Phase 1: Module, `.gitignore`, and Embedded Font Asset (`internal/pdf/assets/`)

1. **`go.mod` & `go.sum`**: Keep `module assign.table` and `go 1.27.5`. Run `go get go.yaml.in/yaml/v3 github.com/signintech/gopdf` and `go mod tidy` to populate `go.sum`.
2. **`.gitignore`**: Ignore generated runtime and build outputs (`output.pdf`, `history.json`, `history.json.bak`, `history.json.tmp*`, `coverage.out`, `assign-table`, `assign-table.exe`).
3. **`internal/pdf/assets/NotoSerifJP-Bold.ttf` & `internal/pdf/assets/OFL.txt`**:
   * Copy workspace root `NotoSerifJP-Bold.ttf` (uncompressed `7.32 MB`) to `internal/pdf/assets/NotoSerifJP-Bold.ttf`. Do **not** delete the root copy until Phase 6.
   * Create `internal/pdf/assets/OFL.txt` using the copyright/license strings verified in `NotoSerifJP-Bold.ttf`'s OpenType `name` table (`nameID=0`: `(c) 2017-2024 Adobe (http://www.adobe.com/).`, `nameID=1`: `Noto Serif JP`, `nameID=13`: SIL Open Font License Version 1.1) prepended to the full SIL Open Font License 1.1 text.
4. **`internal/pdf/font.go` & `internal/pdf/font_test.go`**:
   * Embed `assets/NotoSerifJP-Bold.ttf` and `assets/OFL.txt` via `//go:embed`. Expose `TTFBytes() []byte` and `LicenseText() string`.
   * In `font_test.go`:
     * Verify OpenType SFNT header (`0x00010000`), presence of `glyf` table, absence of `CFF`/`fvar`, and non-empty `LicenseText()`.
     * Initialize a `*gopdf.GoPdf` instance (`Start`, `AddTTFFontData`, `SetFont`) and assert `pdf.IsCurrFontContainGlyph(r) == true` for every `rune` in the enumerated UI/fixture sets: full-width space (`'　'`), `'（'`, `'）'`, `'('`, `')'`, `'~'`, `'-'`, `'>'`, `','`, `' '`, ASCII digits `'0'`–`'9'`, hiragana, katakana, and dormitory kanji (`清掃割り振り表逆引きシート階担当箇所人数部屋番号自室整美委員指導寮生保安長大浴場補食留洗濯ゴミ分別手前奥側保健衛生`).
5. **Phase 1 Verification Checkpoint**:
   * `go vet ./internal/pdf`
   * `go test -race -v ./internal/pdf`

#### Phase 2: Stage 1 Config Parser, Validator, Fuzz Tests, and Migrated Fixtures (`internal/config`, `testdata/`)

1. **`internal/config/types.go`**: Define slice-backed config structs (no Go map fields, so iteration ordering is deterministic):
   * `ValidatedConfig{Title string, Floors []FloorConfig, FixedRoles []FixedRole, FacilityRooms []int, VacantRooms []int}`
   * `FloorConfig{Floor int, Rooms []int, Tasks []TaskQuota}`, `FixedRole{Name string, Rooms []int}`, and `TaskQuota{Name string, Count int, IsAuto bool}` (`Count >= 0` after validation).
   * Sort invariants: `Floors` ascends by `Floor`; `FacilityRooms`, `VacantRooms`, `FloorConfig.Rooms`, and `FixedRole.Rooms` ascend by room number; `FloorConfig.Tasks` keeps YAML declaration order.
   * Read-only helpers on `ValidatedConfig`: `AllRooms() map[int]bool` and `PoolRooms(floor int) []int`.
   * `ValidationError{Path string, Line int, Col int, Message string}` implementing `error`, plus `ValidationErrors []ValidationError`.
2. **`internal/config/range.go`**:
   * `ParseRoomSpec(node *yaml.Node, basePath string) ([]int, []ValidationError)`: accept only scalar `!!int` matching `^(0|[1-9][0-9]*)$` on `node.Value` or `!!str` matching `^[1-9][0-9]{2,3}\.\.[1-9][0-9]{2,3}$`.
   * Enforce `101 <= start <= end <= 9999`, `start/100 == end/100`, and `1 <= start%100 <= end%100 <= 99` **before** allocating `make([]int, 0, end-start+1)` (maximum 99 elements per range literal).
3. **`internal/config/loader.go` (`LoadFile(path string)` / `LoadBytes(raw []byte)`)**:
   * Enforce `len(raw) <= 1<<20` (`1 MiB`). Strip leading UTF-8 BOM (`\xEF\xBB\xBF`). Reject UTF-16 LE/BE BOMs (`\xFF\xFE`, `\xFE\xFF`) and `!utf8.Valid(raw)`. Reject empty/whitespace-only inputs.
   * Before YAML decoding, scan the leading whitespace (`' '`, `'\t'`, `'\u3000'`) of every line; collect any line containing `\t` or `\u3000` in indentation and abort with line-numbered Japanese errors.
   * Reject multi-document streams (`> 1` document via `yaml.NewDecoder`; optional single leading `---` allowed), YAML aliases (`yaml.AliasNode`), unreferenced `&anchor` definitions, merge keys (`tag == "!!merge"`), custom `!tag`s, and YAML node depth `> 16`.
   * Enforce known top-level keys `{title, floors, facilities, vacant_rooms, fixed_roles, floor_tasks}` and reject duplicate mapping keys at every depth.
   * String, optional-section, and integer rules:
     * Require `node.Kind == yaml.ScalarNode && node.Tag == "!!str"` for `title`, `fixed_roles` keys, and `floor_tasks[F]` keys (rejecting `!!int`/`!!bool`/`!!float`/`!!null`). Trim with `strings.TrimSpace` and reject empty strings or ASCII control runes (`r < 0x20 || r == 0x7F`).
     * Treat omitted, `null`, or `[]` as empty for list fields (`facilities`, `vacant_rooms`), and omitted, `null`, or `{}` as empty for `fixed_roles` (and for `floor_tasks` / `floor_tasks[F]` when pools are empty).
     * Reject quoted integers and non-decimal integer tags (including leading-zero `0101`, `+101`, `1_01`, hex/octal/binary, and floats).
4. **`internal/config/validator.go`**:
   * Enforce `room/100 == floor` and `len(floors[F]) <= 60`, with no duplicates inside `floors[F]`, `facilities`, `vacant_rooms`, or any `fixed_roles[R]`.
   * Enforce subset membership in `floors` and pairwise disjointness across `facilities`, `vacant_rooms`, and `fixed_roles`.
   * Enforce disjointness between `fixed_roles` names and all task names in `floor_tasks`.
   * Compute `pool(F)`; require `floor_tasks[F]` (with `>= 1` task) whenever `pool(F)` is non-empty, reporting unassigned rooms as missing if omitted.
   * Enforce at most one `"auto"` task per floor, `explicit >= 0`, `auto >= 0`, and `sum(explicit) == len(pool(F))` when `"auto"` is absent.
   * Collect all structural errors in one pass.
5. **`testdata/input.valid.yaml` & `input.yaml.example`**:
   * Create both fixtures migrated from legacy `config.yaml` into the 6-key flat schema (9 floors `101..149` through `901..949`, `vacant_rooms: [710, 934, 944]`, the remaining 46 rooms from legacy `FACILITIES` in `facilities`, `fixed_roles`, and `floor_tasks`). Keep legacy root `config.yaml` intact until Phase 6.
6. **`internal/config/config_test.go` & `internal/config/fuzz_test.go`**:
   * `config_test.go`:
     * Positive cases: `testdata/input.valid.yaml`, `input.yaml.example`, 4-digit rooms (`1001..1049`), UTF-8 BOM + CRLF, optional single `---` header, `0`-count tasks, `auto == 0`, empty `fixed_roles` lists (`寮長: []`), empty assignable floor pool (with omitted/null/empty `floor_tasks[F]` and top-level `floor_tasks` omitted when all pools empty).
     * Negative cases covering each validation rule listed in §2: `> 1 MiB` input, unknown/duplicate keys, aliases, anchors, merge keys, custom `!tag`, depth `> 16`, multi-doc, UTF-16, invalid UTF-8, `\t`/`U+3000` indentation, control characters, non-`!!str` `title`/task/role keys, trimmed duplicate task names, quoted/leading-zero/signed/underscore/hex integers, `{}` on list fields / `[]` on mapping fields, cross-floor/out-of-range/inverted range specs, `> 60` rooms/floor, overlaps across `facilities`/`vacant_rooms`/`fixed_roles`, `fixed_roles` vs `floor_tasks` name collision, orphan rooms, `>= 2` `"auto"`, and quota overflow/underflow.
   * `fuzz_test.go`: `FuzzParseRoomSpec` and `FuzzLoadConfig` (`testing.F`) checking that sampled inputs during bounded fuzz runs (`5s` in CI, `10s` in local pre-release verification) do not panic and that `ParseRoomSpec` never allocates or returns more than 99 rooms per range literal.
7. **Phase 2 Verification Checkpoint**:
   * `go vet ./internal/config`
   * `go test -race -v ./internal/config`
   * `go test -fuzz=^FuzzParseRoomSpec$ -fuzztime=5s ./internal/config`
   * `go test -fuzz=^FuzzLoadConfig$ -fuzztime=5s ./internal/config`

#### Phase 3: History Persistence, Observable Drift, Commit, and Exact `int64` Solver (`internal/history`, `internal/solver`)

1. **`internal/history/history.go`**:
   * Define `History{SchemaVersion int, WindowSize int, NextRound int, Rounds []RoundRecord}` and `RoundRecord{Round int, GeneratedAt string, Title string, Seed int64, Assignments map[string]string}` with JSON tags matching §4.
   * `Load(path string) (*History, error)`:
     * If `path` does not exist, return `&History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}, nil`.
     * Otherwise check `len(raw) <= 1<<20` (`1 MiB`), strip any leading UTF-8 BOM, and reject 0-byte files, invalid JSON, `SchemaVersion != 1`, `WindowSize != 4`, `NextRound < 1`, `len(Rounds) > 4`, `Round < 1`, non-monotonic `Round` (`prevRound := 0; r.Round > prevRound`), `Round >= NextRound`, invalid room keys (must match `^(10[1-9]|[1-9][0-9]{2,3})$` with `101 <= r <= 9999` and `1 <= r%100 <= 99`), or empty task names.
   * `(h *History) Append(title string, seed int64, assignments map[int]string, now func() time.Time) *History`: builds string-keyed `Assignments`, appends record with `Round: h.NextRound`, `GeneratedAt: now().Format(time.RFC3339)`, increments `NextRound` by `1`, and keeps at most the latest 4 entries in `Rounds`.
2. **`internal/history/drift.go`**:
   * `DetectDrift(cfg *config.ValidatedConfig, hist *History) []string`: when `len(hist.Rounds) > 0`, compares `cfg` against `hist.Rounds[len(hist.Rounds)-1]` and emits sorted Japanese warnings only for the three drift conditions defined in §4.
3. **`internal/history/commit.go`, `commit_windows.go`, `commit_other.go`**:
   * `Commit(pdfPath, histPath string, pdfBytes []byte, nextHist *History) error`:
     1. Reject symlink `pdfPath` via `os.Lstat` if present; open and write `pdfPath` (`os.O_CREATE|os.O_WRONLY|os.O_TRUNC`, `0o644`), call `Sync()`, and `Close()`. On error, translate via `translatePDFWriteError(err)` without touching `histPath`.
     2. If `histPath` exists, read exact bytes, write `histPath + ".bak"` (`0o644`), `Sync()`, and `Close()`.
     3. Marshal `nextHist` with 2-space indent + trailing newline (`json.MarshalIndent`), create `tmp, err := os.CreateTemp(".", "history.json.tmp-*")`, write bytes, `Sync()`, `Close()`, and `os.Rename(tmp.Name(), histPath)`. On any Step 3 error, remove `tmp.Name()` (best-effort) and return a Japanese partial-commit error stating that `output.pdf` was written while `history.json` was not updated.
   * `commit_windows.go` defines local constants `const errAccessDenied syscall.Errno = 5`, `errSharingViolation syscall.Errno = 32`, `errLockViolation syscall.Errno = 33` (avoiding non-existent stdlib `syscall.ERROR_SHARING_VIOLATION`) and delegates errno classification (`1` for lock `32`/`33`, `2` for access denied `5`) to OS-independent helper `classifyLockErrno(uintptr)` in `commit.go`.
   * `commit_other.go` implements `!windows` `translatePDFWriteError(err)` returning a Japanese write/permission error (`output.pdf に書き込めません。ファイル権限や書き込み先を確認してから再実行してください。`) while keeping `history.json` untouched.
4. **`internal/history/history_test.go` & `internal/history/commit_test.go`**:
   * `history_test.go`: tests missing file (`NextRound == 1`), `> 1 MiB` rejection, UTF-8 BOM strip, 0-byte rejection, legacy cumulative JSON rejection, corrupt/out-of-range v1 fields (`Round < 1`, non-canonical room key `"0103"`/`"200"`), 5-round trimming, and `DetectDrift` cases (including `title`-only change yielding 0 warnings and newly active `fixed_roles` not emitting duplicate Rule 3 output).
   * `commit_test.go`: tests `classifyLockErrno(5/32/33)`, symlink refusal and write error on `pdfPath` preserving `history.json` without `.bak`/temp files, `.bak` rotation across rounds, and Step 3 failure temp cleanup + Japanese partial-commit error.
5. **`internal/solver/hungarian.go`, `cost.go`, `assign.go`**:
   * Define `AssignmentResult{Seed int64, RoomTasks map[int]string, FloorPools map[int][]int, TotalCosts map[int]int64}`.
   * `Hungarian(cost [][]int64) (match []int, u, v []int64, totalCost int64)`: `O(m^3)` potential-based `int64` algorithm (`m == 0` returns empty slices, `0`).
   * `VerifyOptimality(cost [][]int64, match []int, u, v []int64, totalCost int64) error`: enforces Gate A matrix conditions 1–5 (`m == 0`, square dimensions, `match` bijection on `0..m-1`, dual feasibility, complementary slackness, sum equality).
   * `BuildCostMatrix(rooms []int, slots []string, hist *history.History) [][]int64`: `W = [1_000_000, 10_000, 100, 1]`.
   * `DefaultSeed() (int64, error)`: reads 8 bytes via `crypto/rand` and masks bit 63 (`int64(binary.LittleEndian.Uint64(b) & ((1 << 63) - 1))`) to return a non-negative `int64`.
   * `Solve(cfg *config.ValidatedConfig, hist *history.History, seed int64) (*AssignmentResult, error)`: assigns `fixed_roles` directly to each listed room; for each floor with `len(pool) > 0`, seeds `math/rand/v2.NewPCG(uint64(seed), uint64(floor)^0x9e3779b97f4a7c15)` to permute rooms and slots, runs `Hungarian`, runs `VerifyOptimality`, unpermutes assignments, and executes post-unpermutation Gate A condition 6 (verifying every room in `pool(F) ∪ fixed_roles` is assigned once, zero `facilities`/`vacant_rooms` are assigned, `fixed_roles` match declarations, and task counts match quotas).
6. **`internal/solver/solver_test.go`**:
   * Differential test comparing `Hungarian` against exhaustive permutation search on 1,000 fixed-seed random `m × m` matrices (`m = 1..7`).
   * Fixed-seed `math/rand/v2` property tests (`m = 1..60`, 500 trials) verifying Gate A pass, permutation invariance of optimal `totalCost`, and identical output for identical seeds.
   * Gate A negative tests (tampered non-bijective `match`, violated dual bound, mismatched `totalCost`, tampered `RoomTasks` coverage/quota failure, `m == 0`).
   * 100-round simulation on `testdata/input.valid.yaml` asserting zero `d = 1` repeats when `2*quota <= len(pool(F))`, at most `max(0, quota + q_prev - len(pool(F)))` repeats otherwise, and that adding or removing rooms and tasks mid-simulation still passes Gate A, assigns every pool room once, and satisfies all task quotas.
7. **Phase 3 Verification Checkpoint**:
   * `go vet ./internal/history ./internal/solver`
   * `GOOS=windows GOARCH=amd64 go vet ./internal/history ./internal/solver`
   * `go test -race -v ./internal/history ./internal/solver`

#### Phase 4: Document Projection, Gate B, and A4 PDF Renderer (`internal/pdf`)

1. **`internal/pdf/projection.go` & `internal/pdf/projection_test.go`**:
   * Define view-model structs:
     * `DocumentViewModel{Title string, FloorPages []FloorPage, ReverseSections []ReverseFloorSection}`
     * `FloorPage{Floor int, Title string, Columns []Column}` and `Column{Rows []FloorRow}` and `FloorRow{Room int, Task string}`
     * `ReverseFloorSection{Floor int, Rows []ReverseTaskRow}` and `ReverseTaskRow{Task string, Count int, Rooms []int}`
   * `BuildViewModel(cfg *config.ValidatedConfig, res *solver.AssignmentResult) (*DocumentViewModel, error)`: builds floor pages (`maxRowsPerCol = 30`), builds reverse lookup sections omitting `0`-count tasks and `0`-assignment floors, and executes Runtime Gate B via exported `VerifyCrossView(vm *DocumentViewModel) error` verifying exact `(room, task)` multiset equality across floor pages and reverse sections.
   * `projection_test.go`: tests 1-column (`1, 10, 30` rooms), 2-column (`31, 49, 60` rooms), numeric floor order (`1, 2, 10`), YAML task order, `0`-count task omission, empty-floor omission, empty-document behavior, and Gate B tampering error.
2. **`internal/pdf/renderer.go`**:
   * `Render(vm *DocumentViewModel) ([]byte, error)`: initialize `gopdf.GoPdf` with `gopdf.Config{PageSize: gopdf.Rect{W: 210, H: 297}, Unit: gopdf.UnitMM}` (**do not** pass `*gopdf.PageSizeA4` with `UnitMM`, because `PageSizeA4` is in points `595.28 × 841.89` and would yield a `595mm × 842mm` page).
   * Load embedded font bytes (`TTFBytes()`) via `AddTTFFontData` and render the layout geometry, font sizes, shrink-to-fit steps, overflow truncation fallbacks, Japanese headers (`担当箇所`, `人数`, `部屋番号`), `", "` token wrapping, 3-element keep-with-next, and continuation headings (`N階（続き）`) specified in §5 into a `bytes.Buffer`.
3. **`internal/pdf/pdfextract_test.go` & `internal/pdf/renderer_test.go`**:
   * `pdfextract_test.go`: pure-Go `/ToUnicode` stream reader parsing `%PDF-1.` / `%%EOF`, `/Count`, any `/FlateDecode` stream object (both page content streams and `/ToUnicode` CMap streams) via stdlib `compress/zlib`, `beginbfchar` / `beginbfrange` UTF-16BE CMaps, and `<HEX> Tj` / `TJ` operators into per-page UTF-8 text.
   * `renderer_test.go`:
     * Fixtures: `testdata/input.valid.yaml` plus in-memory edge-case fixtures (floor `10` with 4-digit rooms `1001..1015`, 60-room floor, 25-room `自室清掃` comma wrapping, 40-char Japanese `title`, 25-char task name, empty floor omitted from reverse lookup, keep-with-next boundary floor break, and all-zero-assignment document).
     * Assertions: expected page count, A4 MediaBox (`595.28 × 841.89 pt ± 0.1 pt`), decoded UTF-8 room/task text on floor and reverse pages, headers containing only `title` and floor/sheet label (no subtitle or timestamp strings), keep-with-next pagination, and output size `< 500 KB`.
4. **Phase 4 Verification Checkpoint**:
   * `go vet ./internal/pdf`
   * `go test -race -v ./internal/pdf`

#### Phase 5: CLI Entrypoint, Orchestration, and Windows Console (`cmd/assign-table`)

1. **`cmd/assign-table/console_windows.go` & `console_other.go`**:
   * `initConsole() func()`: on `windows`, resolve `GetConsoleOutputCP`, `GetStdHandle`, `GetConsoleMode`, and `SetConsoleOutputCP` via `syscall.NewLazyDLL("kernel32.dll")`, checking `proc.Find() == nil` before calling. Inspect `GetConsoleMode` on both `STD_OUTPUT_HANDLE` and `STD_ERROR_HANDLE`; if either is a Windows console handle, save the original output code page (`GetConsoleOutputCP`), call `SetConsoleOutputCP(65001)`, and return a closure restoring `origCP`. On non-Windows or non-console pipes, return a no-op closure.
2. **`cmd/assign-table/app.go`**:
   * `RunValidate(dir string, stdout, stderr io.Writer) int` and `RunGenerate(dir string, seedOpt *int64, now func() time.Time, stdout, stderr io.Writer) int`: resolve `input.yaml`, `history.json`, and `output.pdf` under `dir`; print resolved absolute path + `config.yaml`/`input.yaml.txt` hints when `input.yaml` is missing; print Japanese validation/generation summaries (including `auto = 0`) to `stdout` and drift warnings to `stderr`.
3. **`cmd/assign-table/main.go`**:
   * Declare `var version = "dev"` for `-ldflags "-X main.version=..."`.
   * Implement `main() { os.Exit(run(os.Args[1:])) }` where `defer restore()` calls `initConsole()` inside `run` so console restoration executes on all exit paths (`0`, `1`, `2`).
   * Parse `validate`, `generate`, `version`, `license`, `-h`/`--help` via stdlib `flag.FlagSet` (`flag.ContinueOnError`, `SetOutput(io.Discard)`), handling `errors.Is(err, flag.ErrHelp)` on subcommands (`validate -h`, `generate -h`, etc.) to exit `0` with Japanese usage, inspecting `fs.Visit` to preserve `--seed 0`, and exiting `0`, `1`, or `2` per §6.
4. **`cmd/assign-table/main_test.go`**:
   * Subcommand exit-code matrix (`validate`, `validate -h` -> `0`, `generate`, `generate -h` -> `0`, `generate --seed 0`, `generate --seed abc` -> `2`, extra args -> `2`, unknown subcommand -> `2`, `-h` -> `0`, `version` -> `0`, `license` -> `0`).
   * E2E tests in `t.TempDir()`:
     * Missing `input.yaml` + `config.yaml` hint.
     * First run without `history.json`.
     * 5 sequential runs verifying `N = 4` trimming and `.bak` rotation.
     * Drift warning with exit `0`.
     * Corrupt/legacy `history.json` rejection without overwrite.
     * Non-writable `output.pdf` simulation (directory or read-only collision at `output.pdf` on Unix, verifying Japanese error and untouched `history.json`).
5. **Phase 5 Verification Checkpoint**:
   * `go vet ./...`
   * `GOOS=windows GOARCH=amd64 go vet ./...`
   * `go test -race ./...`
   * `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=dev" -o assign-table.exe ./cmd/assign-table`

#### Phase 6: Legacy Cleanup, Operator Docs, and CI/Release Workflows

1. **Workspace Legacy Cleanup (only after Phase 1 copied the font and Phase 2 migrated fixtures)**:
   * Delete obsolete root files: `NotoSerifJP-Bold.ttf`, `config.yaml`, `history.json`, `output.pdf`.
   * Update [SPEC.md](../../SPEC.md) to replace the legacy nested-tree/DSL and `config.yaml` specification with the flat `./input.yaml` schema, embedded font, `N = 4` solver, and 30-row layout while preserving `## RULES`.
2. **Operator & Developer Documentation**:
   * Create `README.md` documenting local build, test, coverage, fuzzing, and Windows cross-compilation commands.
   * Create `docs/OPERATOR_GUIDE_JA.txt` in plain Japanese covering SmartScreen unblock (`プロパティ -> 許可する` or `Unblock-File`), Windows Explorer double-click vs PowerShell CWD launch, `.\assign-table.exe validate` / `generate`, PowerShell 5.1 pipe-redirection note, deleting both `history.json` and `history.json.bak` for a term reset, and renaming `history.json.bak` to undo one run.
3. **CI & Release Workflows**:
   * `.github/workflows/ci.yml`:
     * Setup: `actions/setup-go` with `go-version-file: go.mod`.
     * Static & Windows vet: `go vet ./...` and `GOOS=windows GOARCH=amd64 go vet ./...`.
     * Tests & coverage gate: `go test -race ./...` and `go test -race -coverprofile=coverage.out -coverpkg=./internal/... ./internal/...`, followed by an `awk` script over `coverage.out` (ignoring `cmd/assign-table`) asserting statement coverage `>= 90%` for `assign.table/internal/config`, `assign.table/internal/solver`, `assign.table/internal/history`, and `>= 80%` for `assign.table/internal/pdf` and overall `internal/...`.
     * Bounded fuzz smoke: `go test -fuzz=^FuzzParseRoomSpec$ -fuzztime=5s ./internal/config` and `go test -fuzz=^FuzzLoadConfig$ -fuzztime=5s ./internal/config`.
     * Cross-compile: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o assign-table.exe ./cmd/assign-table`.
   * `.github/workflows/release.yml`:
     * Trigger: git tags matching `v*`.
     * Test & build: `go test -race ./...`, then `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=${GITHUB_REF_NAME}" -o dist/assign-table.exe ./cmd/assign-table`.
     * Flat archive staging & checksums: copy `input.yaml.example`, `docs/OPERATOR_GUIDE_JA.txt` (as `README.txt`), and `internal/pdf/assets/OFL.txt` (as `OFL.txt`) into `dist/`, zip `dist/*` into `assign-table-${GITHUB_REF_NAME}-windows-amd64.zip` with files at archive root, compute `SHA256SUMS.txt`, and upload both to the GitHub Release.
4. **Phase 6 Verification Checkpoint**:
   * Run the complete Verification Plan commands below.

---

### Verification Plan

* **Compilation & Cross-Platform Static Analysis**:
  * `go vet ./...`
  * `GOOS=windows GOARCH=amd64 go vet ./...`
  * `go build ./cmd/assign-table`
  * `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=dev" -o assign-table.exe ./cmd/assign-table`
* **Unit, Differential, Property, and E2E Tests**:
  * `go test -race ./...` (covering config negative matrix, Hungarian exhaustive differential test for `m = 1..7`, `math/rand/v2` property loops for `m = 1..60`, 100-round repeat-bound simulation, Gate A/B tampering tests, atomic commit + `.bak` + `classifyLockErrno`, pure-Go `/ToUnicode` PDF text extraction, and CLI CUJ tests).
* **Test Coverage Gate (`internal/...`)**:
  * Run `go test -race -coverprofile=coverage.out -coverpkg=./internal/... ./internal/...` and check statement sums grouped by package prefix: `>= 90%` on `internal/config`, `internal/solver`, `internal/history`, and `>= 80%` on `internal/pdf` and overall `internal/...`.
* **Bounded Fuzz Tests**:
  * `go test -fuzz=^FuzzParseRoomSpec$ -fuzztime=10s ./internal/config` (`10s` for manual local verification vs `5s` in CI)
  * `go test -fuzz=^FuzzLoadConfig$ -fuzztime=10s ./internal/config`
* **Manual Windows PowerShell 5.1 Verification**:
  * Execute `.\assign-table.exe validate` and `.\assign-table.exe generate` on Windows PowerShell 5.1 (verifying UTF-8 Japanese rendering and restored code page after exit, locked `output.pdf` handling in Microsoft Edge/Adobe Acrobat, and A4 layout checks—text wrapping, margins, and absence of clipping—on floor and reverse lookup sheets).

---

*Drafted with EGM (Elephant-Goldfish Method)*
