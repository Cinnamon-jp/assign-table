package history

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"assign.table/internal/config"
)

// DetectDrift compares cfg against the latest recorded round in hist (ignoring title)
// and returns sorted Japanese warning messages for observable configuration drift.
func DetectDrift(cfg *config.ValidatedConfig, hist *History) []string {
	if cfg == nil || hist == nil || len(hist.Rounds) == 0 {
		return nil
	}
	latest := hist.Rounds[len(hist.Rounds)-1]

	activeSet := make(map[int]bool)
	poolSet := make(map[int]bool)
	fixedRoomRole := make(map[int]string)
	fixedRoleNames := make(map[string]bool, len(cfg.FixedRoles))
	floorTaskNames := make(map[int]map[string]bool, len(cfg.Floors))

	for _, role := range cfg.FixedRoles {
		fixedRoleNames[role.Name] = true
		for _, r := range role.Rooms {
			activeSet[r] = true
			fixedRoomRole[r] = role.Name
		}
	}

	for _, fc := range cfg.Floors {
		tset := make(map[string]bool, len(fc.Tasks))
		for _, t := range fc.Tasks {
			tset[t.Name] = true
		}
		floorTaskNames[fc.Floor] = tset
		for _, r := range cfg.PoolRooms(fc.Floor) {
			activeSet[r] = true
			poolSet[r] = true
		}
	}

	prevSet := make(map[int]string, len(latest.Assignments))
	for k, v := range latest.Assignments {
		if r, err := strconv.Atoi(k); err == nil {
			prevSet[r] = v
		}
	}

	var addedRooms, removedRooms []int
	for r := range activeSet {
		if _, ok := prevSet[r]; !ok {
			addedRooms = append(addedRooms, r)
		}
	}
	for r := range prevSet {
		if !activeSet[r] {
			removedRooms = append(removedRooms, r)
		}
	}
	sort.Ints(addedRooms)
	sort.Ints(removedRooms)

	var warnings []string
	if len(addedRooms) > 0 {
		warnings = append(warnings, fmt.Sprintf("前回履歴にない割り当て対象部屋が追加されました: %s", joinRooms(addedRooms)))
	}
	if len(removedRooms) > 0 {
		warnings = append(warnings, fmt.Sprintf("前回履歴にあった部屋が割り当て対象から外れました（空室・施設・削除など）: %s", joinRooms(removedRooms)))
	}

	// Rule 2: tasks/roles recorded on floor F in latest round that no longer exist in floor_tasks[F] U fixed_roles.
	type floorTaskKey struct {
		floor int
		task  string
	}
	missingTasksSeen := make(map[floorTaskKey]bool)
	var missingTasks []floorTaskKey
	for r, prevTask := range prevSet {
		f := r / 100
		if fixedRoleNames[prevTask] {
			continue
		}
		if tset, ok := floorTaskNames[f]; ok && tset[prevTask] {
			continue
		}
		key := floorTaskKey{floor: f, task: prevTask}
		if !missingTasksSeen[key] {
			missingTasksSeen[key] = true
			missingTasks = append(missingTasks, key)
		}
	}
	sort.Slice(missingTasks, func(i, j int) bool {
		if missingTasks[i].floor != missingTasks[j].floor {
			return missingTasks[i].floor < missingTasks[j].floor
		}
		return missingTasks[i].task < missingTasks[j].task
	})
	for _, mt := range missingTasks {
		warnings = append(warnings, fmt.Sprintf("%d階の前回タスク/役職 %q が現在の設定に存在しません。", mt.floor, mt.task))
	}

	// Rule 3: fixed role changes for rooms that also existed in latest round,
	// or pool rooms whose latest assignment matches a current fixed role name.
	var roleChanges []string
	fixedRooms := make([]int, 0, len(fixedRoomRole))
	for r := range fixedRoomRole {
		fixedRooms = append(fixedRooms, r)
	}
	sort.Ints(fixedRooms)
	for _, r := range fixedRooms {
		newRole := fixedRoomRole[r]
		if prevTask, ok := prevSet[r]; ok && prevTask != newRole {
			roleChanges = append(roleChanges, fmt.Sprintf("部屋 %d の固定役職が変更されました（前回: %q -> 今回: %q）。", r, prevTask, newRole))
		}
	}

	poolRooms := make([]int, 0, len(poolSet))
	for r := range poolSet {
		poolRooms = append(poolRooms, r)
	}
	sort.Ints(poolRooms)
	for _, r := range poolRooms {
		if prevTask, ok := prevSet[r]; ok && fixedRoleNames[prevTask] {
			roleChanges = append(roleChanges, fmt.Sprintf("部屋 %d が固定役職 %q から通常割り当て対象に変更されました。", r, prevTask))
		}
	}
	sort.Strings(roleChanges)
	warnings = append(warnings, roleChanges...)

	return warnings
}

func joinRooms(rooms []int) string {
	parts := make([]string, len(rooms))
	for i, r := range rooms {
		parts[i] = strconv.Itoa(r)
	}
	return strings.Join(parts, ", ")
}
