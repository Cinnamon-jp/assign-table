package config

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const MaxRoomsPerFloor = 60

func validateParsed(p *parsedInput, errs *ValidationErrors) (*ValidatedConfig, []FloorSummary, ValidationErrors) {
	if !p.hasTitle {
		*errs = append(*errs, ValidationError{
			Path:    "title",
			Message: "必須項目 title が未指定です。",
		})
	}
	if !p.hasFloors {
		*errs = append(*errs, ValidationError{
			Path:    "floors",
			Message: "必須項目 floors が未指定です。",
		})
	}

	// Build floor room sets and validate per-floor constraints.
	allRooms := make(map[int]int) // room -> floor
	floorMap := make(map[int]*FloorConfig, len(p.floors))
	floorNumbers := make([]int, 0, len(p.floors))

	for _, pf := range p.floors {
		seenInFloor := make(map[int]bool, len(pf.rooms))
		uniqueRooms := make([]int, 0, len(pf.rooms))
		for _, entry := range pf.rooms {
			if entry.room/100 != pf.floor {
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("部屋番号 %d は %d 階に配置できません（%d 階は %d01〜%d99 のみ有効）。", entry.room, pf.floor, pf.floor, pf.floor, pf.floor),
				})
				continue
			}
			if seenInFloor[entry.room] {
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("%d階に部屋番号 %d が重複しています。", pf.floor, entry.room),
				})
				continue
			}
			seenInFloor[entry.room] = true
			uniqueRooms = append(uniqueRooms, entry.room)
			allRooms[entry.room] = pf.floor
		}
		sort.Ints(uniqueRooms)
		if len(uniqueRooms) > MaxRoomsPerFloor {
			*errs = append(*errs, ValidationError{
				Path:    fmt.Sprintf("floors.%d", pf.floor),
				Line:    pf.line,
				Col:     pf.col,
				Message: fmt.Sprintf("%d階の部屋数が %d 室あり、1ページ上限（%d室）を超えています。", pf.floor, len(uniqueRooms), MaxRoomsPerFloor),
			})
		}
		floorMap[pf.floor] = &FloorConfig{
			Floor: pf.floor,
			Rooms: uniqueRooms,
		}
		floorNumbers = append(floorNumbers, pf.floor)
	}
	sort.Ints(floorNumbers)

	// Validate facilities, vacant_rooms, excluded_rooms, and fixed_roles membership & disjointness.
	hasPartitionErr := make(map[int]bool)

	seenFac := make(map[int]bool, len(p.facilities))
	facRooms := make([]int, 0, len(p.facilities))
	for _, entry := range p.facilities {
		if seenFac[entry.room] {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("facilities に部屋番号 %d が重複しています。", entry.room),
			})
			continue
		}
		seenFac[entry.room] = true
		if _, ok := allRooms[entry.room]; !ok && p.hasFloors {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("facilities の部屋番号 %d は floors に存在しません。", entry.room),
			})
			continue
		}
		facRooms = append(facRooms, entry.room)
	}
	sort.Ints(facRooms)

	seenVac := make(map[int]bool, len(p.vacants))
	vacRooms := make([]int, 0, len(p.vacants))
	for _, entry := range p.vacants {
		if seenVac[entry.room] {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("vacant_rooms に部屋番号 %d が重複しています。", entry.room),
			})
			continue
		}
		seenVac[entry.room] = true
		if _, ok := allRooms[entry.room]; !ok && p.hasFloors {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("vacant_rooms の部屋番号 %d は floors に存在しません。", entry.room),
			})
			continue
		}
		if seenFac[entry.room] {
			hasPartitionErr[entry.room/100] = true
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("部屋番号 %d は facilities と vacant_rooms の両方に含まれています。", entry.room),
			})
			continue
		}
		vacRooms = append(vacRooms, entry.room)
	}
	sort.Ints(vacRooms)

	seenExcl := make(map[int]bool, len(p.excluded))
	validExcl := make(map[int]bool, len(p.excluded))
	var exclRooms []int
	for _, entry := range p.excluded {
		if seenExcl[entry.room] {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("excluded_rooms に部屋番号 %d が重複しています。", entry.room),
			})
			continue
		}
		seenExcl[entry.room] = true
		if _, ok := allRooms[entry.room]; !ok && p.hasFloors {
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("excluded_rooms の部屋番号 %d は floors に存在しません。", entry.room),
			})
			continue
		}
		if seenFac[entry.room] {
			hasPartitionErr[entry.room/100] = true
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("部屋番号 %d は facilities と excluded_rooms の両方に含まれています。", entry.room),
			})
			continue
		}
		if seenVac[entry.room] {
			hasPartitionErr[entry.room/100] = true
			*errs = append(*errs, ValidationError{
				Path:    entry.path,
				Line:    entry.line,
				Col:     entry.col,
				Message: fmt.Sprintf("部屋番号 %d は vacant_rooms と excluded_rooms の両方に含まれています。", entry.room),
			})
			continue
		}
		validExcl[entry.room] = true
		exclRooms = append(exclRooms, entry.room)
	}
	sort.Ints(exclRooms)

	roleAssigned := make(map[int]string)
	roleNameSet := make(map[string]bool, len(p.fixedRoles))
	fixedRoles := make([]FixedRole, 0, len(p.fixedRoles))
	var overriddenFixedRoles []OverriddenFixedRole
	for _, pr := range p.fixedRoles {
		roleNameSet[pr.name] = true
		seenInRole := make(map[int]bool, len(pr.rooms))
		roleRooms := make([]int, 0, len(pr.rooms))
		var overriddenRooms []int
		for _, entry := range pr.rooms {
			if seenInRole[entry.room] {
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("fixed_roles.%s に部屋番号 %d が重複しています。", pr.name, entry.room),
				})
				continue
			}
			seenInRole[entry.room] = true
			if _, ok := allRooms[entry.room]; !ok && p.hasFloors {
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("fixed_roles.%s の部屋番号 %d は floors に存在しません。", pr.name, entry.room),
				})
				continue
			}
			if seenFac[entry.room] {
				hasPartitionErr[entry.room/100] = true
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("部屋番号 %d は facilities と fixed_roles.%s の両方に含まれています。", entry.room, pr.name),
				})
				continue
			}
			if seenVac[entry.room] {
				hasPartitionErr[entry.room/100] = true
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("部屋番号 %d は vacant_rooms と fixed_roles.%s の両方に含まれています。", entry.room, pr.name),
				})
				continue
			}
			if prevRole, exists := roleAssigned[entry.room]; exists {
				hasPartitionErr[entry.room/100] = true
				*errs = append(*errs, ValidationError{
					Path:    entry.path,
					Line:    entry.line,
					Col:     entry.col,
					Message: fmt.Sprintf("部屋番号 %d は fixed_roles.%s と fixed_roles.%s の両方に割り当てられています。", entry.room, prevRole, pr.name),
				})
				continue
			}
			roleAssigned[entry.room] = pr.name
			if validExcl[entry.room] {
				overriddenRooms = append(overriddenRooms, entry.room)
			} else {
				roleRooms = append(roleRooms, entry.room)
			}
		}
		sort.Ints(roleRooms)
		fixedRoles = append(fixedRoles, FixedRole{
			Name:  pr.name,
			Rooms: roleRooms,
		})
		if len(overriddenRooms) > 0 {
			sort.Ints(overriddenRooms)
			overriddenFixedRoles = append(overriddenFixedRoles, OverriddenFixedRole{
				RoleName: pr.name,
				Rooms:    overriddenRooms,
			})
		}
	}

	// Map floor_tasks by floor number and validate floor existence & role-name disjointness.
	ftMap := make(map[int]parsedFloorTasks, len(p.floorTasks))
	for _, pft := range p.floorTasks {
		if _, ok := floorMap[pft.floor]; !ok && p.hasFloors {
			*errs = append(*errs, ValidationError{
				Path:    fmt.Sprintf("floor_tasks.%d", pft.floor),
				Line:    pft.line,
				Col:     pft.col,
				Message: fmt.Sprintf("floor_tasks.%d は floors に存在しない階です。", pft.floor),
			})
		}
		for _, t := range pft.tasks {
			if roleNameSet[t.name] {
				*errs = append(*errs, ValidationError{
					Path:    fmt.Sprintf("floor_tasks.%d.%s", pft.floor, t.name),
					Line:    t.line,
					Col:     t.col,
					Message: fmt.Sprintf("タスク名 %q は fixed_roles の役職名と重複しています。別の名前を指定してください。", t.name),
				})
			}
		}
		ftMap[pft.floor] = pft
	}

	// Build temporary ValidatedConfig to compute PoolRooms per floor, then validate quotas.
	cfg := &ValidatedConfig{
		Title:                p.title,
		Floors:               make([]FloorConfig, 0, len(floorNumbers)),
		FixedRoles:           fixedRoles,
		FacilityRooms:        facRooms,
		VacantRooms:          vacRooms,
		ExcludedRooms:        exclRooms,
		OverriddenFixedRoles: overriddenFixedRoles,
	}
	for _, fNum := range floorNumbers {
		cfg.Floors = append(cfg.Floors, *floorMap[fNum])
	}

	facByFloor := make(map[int]int)
	for _, r := range facRooms {
		facByFloor[r/100]++
	}
	vacByFloor := make(map[int]int)
	for _, r := range vacRooms {
		vacByFloor[r/100]++
	}
	exclByFloor := make(map[int]int)
	for _, r := range exclRooms {
		exclByFloor[r/100]++
	}
	exclFixByFloor := make(map[int]int)
	for _, ov := range overriddenFixedRoles {
		for _, r := range ov.Rooms {
			exclFixByFloor[r/100]++
		}
	}
	fixedEffByFloor := make(map[int]int)
	for _, role := range fixedRoles {
		for _, r := range role.Rooms {
			fixedEffByFloor[r/100]++
		}
	}

	summaries := make([]FloorSummary, 0, len(cfg.Floors))

	for i := range cfg.Floors {
		fc := &cfg.Floors[i]
		pool := cfg.PoolRooms(fc.Floor)
		pft, hasFT := ftMap[fc.Floor]
		exclFix := exclFixByFloor[fc.Floor]
		exclReg := exclByFloor[fc.Floor] - exclFix

		fs := FloorSummary{
			Floor:                fc.Floor,
			TotalRooms:           len(fc.Rooms),
			FacilityCount:        facByFloor[fc.Floor],
			VacantCount:          vacByFloor[fc.Floor],
			ExcludedRegularCount: exclReg,
			ExcludedFixedCount:   exclFix,
			FixedRoleCount:       fixedEffByFloor[fc.Floor],
			PoolCount:            len(pool),
			HasPartitionErr:      hasPartitionErr[fc.Floor],
			HasFloorTasks:        hasFT && len(pft.tasks) > 0,
		}

		if !fs.HasFloorTasks {
			if len(pool) > 0 {
				*errs = append(*errs, ValidationError{
					Path:    fmt.Sprintf("floor_tasks.%d", fc.Floor),
					Line:    pft.line,
					Col:     pft.col,
					Message: fmt.Sprintf("%d階に未割り当ての部屋（%s）が残っています。floor_tasks.%d に担当タスクを定義してください。", fc.Floor, formatRoomList(pool), fc.Floor),
				})
			}
			summaries = append(summaries, fs)
			continue
		}

		autoIdx := -1
		multipleAuto := false
		explicitSum := 0
		for j, t := range pft.tasks {
			if t.isAuto {
				if autoIdx >= 0 {
					multipleAuto = true
					*errs = append(*errs, ValidationError{
						Path:    fmt.Sprintf("floor_tasks.%d.%s", fc.Floor, t.name),
						Line:    t.line,
						Col:     t.col,
						Message: fmt.Sprintf("%d階で auto が複数指定されています。auto は各階1つまでです。", fc.Floor),
					})
				} else {
					autoIdx = j
				}
			} else {
				explicitSum += t.count
			}
		}

		fs.ExplicitSum = explicitSum
		fs.HasAuto = autoIdx >= 0
		fs.MultipleAuto = multipleAuto
		if autoIdx >= 0 && !multipleAuto {
			fs.AutoTaskName = pft.tasks[autoIdx].name
			fs.AutoCount = len(pool) - explicitSum
		}
		summaries = append(summaries, fs)

		if autoIdx >= 0 {
			autoCount := len(pool) - explicitSum
			if autoCount < 0 {
				msg := fmt.Sprintf("%d階の明示指定タスクの合計（%d人）が割り当て可能部屋数（%d室）を超えています（%d人不足）。", fc.Floor, explicitSum, len(pool), explicitSum-len(pool))
				if !hasPartitionErr[fc.Floor] {
					msg += formatFloorBreakdown(len(fc.Rooms), facByFloor[fc.Floor], vacByFloor[fc.Floor], exclReg, exclFix, fixedEffByFloor[fc.Floor], len(pool))
				}
				*errs = append(*errs, ValidationError{
					Path:    fmt.Sprintf("floor_tasks.%d", fc.Floor),
					Line:    pft.line,
					Col:     pft.col,
					Message: msg,
				})
				continue
			}
			quotas := make([]TaskQuota, 0, len(pft.tasks))
			for j, t := range pft.tasks {
				cnt := t.count
				if j == autoIdx {
					cnt = autoCount
				}
				quotas = append(quotas, TaskQuota{
					Name:   t.name,
					Count:  cnt,
					IsAuto: t.isAuto,
				})
			}
			fc.Tasks = quotas
		} else {
			if explicitSum != len(pool) {
				var msg string
				if explicitSum > len(pool) {
					msg = fmt.Sprintf("%d階のタスク人数合計（%d人）が割り当て可能部屋数（%d室）と一致しません（%d人不足）。", fc.Floor, explicitSum, len(pool), explicitSum-len(pool))
				} else {
					msg = fmt.Sprintf("%d階のタスク人数合計（%d人）が割り当て可能部屋数（%d室）と一致しません（%d人余剰）。", fc.Floor, explicitSum, len(pool), len(pool)-explicitSum)
				}
				if !hasPartitionErr[fc.Floor] {
					msg += formatFloorBreakdown(len(fc.Rooms), facByFloor[fc.Floor], vacByFloor[fc.Floor], exclReg, exclFix, fixedEffByFloor[fc.Floor], len(pool))
				}
				*errs = append(*errs, ValidationError{
					Path:    fmt.Sprintf("floor_tasks.%d", fc.Floor),
					Line:    pft.line,
					Col:     pft.col,
					Message: msg,
				})
				continue
			}
			quotas := make([]TaskQuota, 0, len(pft.tasks))
			for _, t := range pft.tasks {
				quotas = append(quotas, TaskQuota{
					Name:   t.name,
					Count:  t.count,
					IsAuto: false,
				})
			}
			fc.Tasks = quotas
		}
	}

	if len(*errs) > 0 {
		return nil, summaries, *errs
	}
	return cfg, summaries, nil
}

func formatFloorBreakdown(total, fac, vac, exclReg, exclFix, fixedEff, pool int) string {
	if exclReg+exclFix > 0 {
		return fmt.Sprintf("（総部屋数 %d室 = 施設 %d + 空室 %d + 一時除外 %d（通常対象から %d、固定役職上書き %d）+ 固定役職 %d + 通常割当対象 %d）",
			total, fac, vac, exclReg+exclFix, exclReg, exclFix, fixedEff, pool)
	}
	return fmt.Sprintf("（総部屋数 %d室 = 施設 %d + 空室 %d + 一時除外 0 + 固定役職 %d + 通常割当対象 %d）",
		total, fac, vac, fixedEff, pool)
}

func formatRoomList(rooms []int) string {
	if len(rooms) == 0 {
		return ""
	}
	parts := make([]string, len(rooms))
	for i, r := range rooms {
		parts[i] = strconv.Itoa(r)
	}
	return strings.Join(parts, ", ")
}
