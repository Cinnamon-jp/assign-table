package history

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// SchemaVersion is the supported history.json schema version.
	SchemaVersion = 1
	// WindowSize is the number of recent rounds retained and used for cost calculation.
	WindowSize = 4
	// MaxHistoryBytes caps history.json at 1 MiB.
	MaxHistoryBytes = 1 << 20
)

// History persists the latest WindowSize assignment rounds.
type History struct {
	SchemaVersion int           `json:"schema_version"`
	WindowSize    int           `json:"window_size"`
	NextRound     int           `json:"next_round"`
	Rounds        []RoundRecord `json:"rounds"`
}

// RoundRecord stores one completed schedule generation round.
type RoundRecord struct {
	Round       int               `json:"round"`
	GeneratedAt string            `json:"generated_at"`
	Title       string            `json:"title"`
	Seed        int64             `json:"seed"`
	Assignments map[string]string `json:"assignments"`
}

func corruptHistoryError(detail string) error {
	return fmt.Errorf("history.json が破損しているか非対応の形式です（%s）。history.json を削除または別の場所へ移動してから再実行してください。", detail)
}

func isCanonicalRoomKey(k string) bool {
	if len(k) != 3 && len(k) != 4 {
		return false
	}
	if k[0] < '1' || k[0] > '9' {
		return false
	}
	for i := 1; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	r, err := strconv.Atoi(k)
	if err != nil {
		return false
	}
	return r >= 101 && r <= 9999 && r%100 >= 1 && r%100 <= 99
}

// Load reads and validates history.json at path. If missing, it initializes an empty v1 History.
func Load(path string) (*History, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &History{
				SchemaVersion: SchemaVersion,
				WindowSize:    WindowSize,
				NextRound:     1,
				Rounds:        []RoundRecord{},
			}, nil
		}
		return nil, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, MaxHistoryBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxHistoryBytes {
		return nil, corruptHistoryError("ファイルサイズが上限 1 MiB を超えています")
	}

	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, corruptHistoryError("ファイルが空です")
	}

	var h History
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, corruptHistoryError(fmt.Sprintf("JSON 構文エラー: %v", err))
	}

	if h.SchemaVersion != SchemaVersion {
		return nil, corruptHistoryError(fmt.Sprintf("schema_version=%d（対応バージョンは %d）", h.SchemaVersion, SchemaVersion))
	}
	if h.WindowSize != WindowSize {
		return nil, corruptHistoryError(fmt.Sprintf("window_size=%d（%d のみ対応）", h.WindowSize, WindowSize))
	}
	if h.NextRound < 1 {
		return nil, corruptHistoryError(fmt.Sprintf("next_round=%d は 1 以上である必要があります", h.NextRound))
	}
	if h.Rounds == nil {
		return nil, corruptHistoryError("rounds が未設定です")
	}
	if len(h.Rounds) > WindowSize {
		return nil, corruptHistoryError(fmt.Sprintf("rounds 件数=%d（上限 %d 件）", len(h.Rounds), WindowSize))
	}

	prevRound := 0
	for i, rec := range h.Rounds {
		if rec.Round < 1 {
			return nil, corruptHistoryError(fmt.Sprintf("rounds[%d].round=%d は 1 以上である必要があります", i, rec.Round))
		}
		if rec.Round <= prevRound {
			return nil, corruptHistoryError(fmt.Sprintf("rounds[%d].round=%d が前のラウンド %d より大きくありません", i, rec.Round, prevRound))
		}
		if rec.Round >= h.NextRound {
			return nil, corruptHistoryError(fmt.Sprintf("rounds[%d].round=%d が next_round=%d 以上です", i, rec.Round, h.NextRound))
		}
		prevRound = rec.Round
		if rec.Assignments == nil {
			return nil, corruptHistoryError(fmt.Sprintf("rounds[%d].assignments が未設定です", i))
		}
		for roomKey, taskName := range rec.Assignments {
			if !isCanonicalRoomKey(roomKey) {
				return nil, corruptHistoryError(fmt.Sprintf("rounds[%d] に不正な部屋番号キー %q があります", i, roomKey))
			}
			if strings.TrimSpace(taskName) == "" {
				return nil, corruptHistoryError(fmt.Sprintf("rounds[%d] の部屋 %s に空のタスク名があります", i, roomKey))
			}
		}
	}

	return &h, nil
}

// Append returns a new History with the given round appended, retaining at most WindowSize rounds.
func (h *History) Append(title string, seed int64, assignments map[int]string, now func() time.Time) *History {
	baseNext := 1
	var existing []RoundRecord
	if h != nil {
		if h.NextRound >= 1 {
			baseNext = h.NextRound
		}
		existing = h.Rounds
	}

	strAssignments := make(map[string]string, len(assignments))
	for room, task := range assignments {
		strAssignments[strconv.Itoa(room)] = task
	}

	newRec := RoundRecord{
		Round:       baseNext,
		GeneratedAt: now().Format(time.RFC3339),
		Title:       title,
		Seed:        seed,
		Assignments: strAssignments,
	}

	rounds := make([]RoundRecord, 0, len(existing)+1)
	for _, r := range existing {
		clonedMap := make(map[string]string, len(r.Assignments))
		for k, v := range r.Assignments {
			clonedMap[k] = v
		}
		r.Assignments = clonedMap
		rounds = append(rounds, r)
	}
	rounds = append(rounds, newRec)
	if len(rounds) > WindowSize {
		rounds = rounds[len(rounds)-WindowSize:]
	}

	return &History{
		SchemaVersion: SchemaVersion,
		WindowSize:    WindowSize,
		NextRound:     baseNext + 1,
		Rounds:        rounds,
	}
}
