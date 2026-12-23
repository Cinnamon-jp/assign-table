package config

import (
	"fmt"
	"strings"
)

// ValidatedConfig represents a fully validated, deterministic dormitory configuration.
type ValidatedConfig struct {
	Title                string
	Floors               []FloorConfig
	FixedRoles           []FixedRole
	FacilityRooms        []int
	VacantRooms          []int
	ExcludedRooms        []int
	OverriddenFixedRoles []OverriddenFixedRole
}

// OverriddenFixedRole records rooms from a fixed_roles entry that were temporarily
// excluded via excluded_rooms.
type OverriddenFixedRole struct {
	RoleName string
	Rooms    []int
}

// FloorConfig holds sorted room numbers and YAML-ordered task quotas for one floor.
type FloorConfig struct {
	Floor int
	Rooms []int
	Tasks []TaskQuota
}

// FixedRole holds a fixed committee/officer role name and its sorted room numbers.
type FixedRole struct {
	Name  string
	Rooms []int
}

// TaskQuota represents a single task quota on a floor.
type TaskQuota struct {
	Name   string
	Count  int
	IsAuto bool
}

// FloorSummary captures per-floor room pool and task/auto allocation counts,
// populated even when validation fails so CLI diagnostics can report all floors.
type FloorSummary struct {
	Floor                int
	TotalRooms           int
	FacilityCount        int
	VacantCount          int
	ExcludedRegularCount int
	ExcludedFixedCount   int
	FixedRoleCount       int
	PoolCount            int
	HasPartitionErr      bool
	HasFloorTasks        bool
	ExplicitSum          int
	HasAuto              bool
	MultipleAuto         bool
	AutoTaskName         string
	AutoCount            int
}

// ValidationError records a structured configuration error with YAML path and source location.
type ValidationError struct {
	Path    string
	Line    int
	Col     int
	Message string
}

func (e ValidationError) Error() string {
	switch {
	case e.Path != "" && e.Line > 0 && e.Col > 0:
		return fmt.Sprintf("%s (%d行目:%d列目): %s", e.Path, e.Line, e.Col, e.Message)
	case e.Path != "" && e.Line > 0:
		return fmt.Sprintf("%s (%d行目): %s", e.Path, e.Line, e.Message)
	case e.Path != "":
		return fmt.Sprintf("%s: %s", e.Path, e.Message)
	case e.Line > 0 && e.Col > 0:
		return fmt.Sprintf("%d行目:%d列目: %s", e.Line, e.Col, e.Message)
	case e.Line > 0:
		return fmt.Sprintf("%d行目: %s", e.Line, e.Message)
	default:
		return e.Message
	}
}

// ValidationErrors aggregates multiple ValidationError items into a single error.
type ValidationErrors []ValidationError

func (errs ValidationErrors) Error() string {
	if len(errs) == 0 {
		return ""
	}
	var b strings.Builder
	for i, e := range errs {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(e.Error())
	}
	return b.String()
}

// AllRooms returns the set of all declared rooms across every floor.
func (c *ValidatedConfig) AllRooms() map[int]bool {
	total := 0
	for _, f := range c.Floors {
		total += len(f.Rooms)
	}
	out := make(map[int]bool, total)
	for _, f := range c.Floors {
		for _, r := range f.Rooms {
			out[r] = true
		}
	}
	return out
}

// AllExcludedRooms returns a fresh set containing the union of FacilityRooms,
// VacantRooms, and ExcludedRooms, safe for caller mutation.
func (c *ValidatedConfig) AllExcludedRooms() map[int]bool {
	out := make(map[int]bool, len(c.FacilityRooms)+len(c.VacantRooms)+len(c.ExcludedRooms))
	for _, r := range c.FacilityRooms {
		out[r] = true
	}
	for _, r := range c.VacantRooms {
		out[r] = true
	}
	for _, r := range c.ExcludedRooms {
		out[r] = true
	}
	return out
}

// PoolRooms returns the sorted list of assignable rooms on the given floor
// (excluding FacilityRooms, VacantRooms, ExcludedRooms, and all effective FixedRoles rooms).
func (c *ValidatedConfig) PoolRooms(floor int) []int {
	var floorRooms []int
	for _, f := range c.Floors {
		if f.Floor == floor {
			floorRooms = f.Rooms
			break
		}
	}
	if len(floorRooms) == 0 {
		return nil
	}

	excluded := c.AllExcludedRooms()
	for _, role := range c.FixedRoles {
		for _, r := range role.Rooms {
			excluded[r] = true
		}
	}

	pool := make([]int, 0, len(floorRooms))
	for _, r := range floorRooms {
		if !excluded[r] {
			pool = append(pool, r)
		}
	}
	return pool
}
