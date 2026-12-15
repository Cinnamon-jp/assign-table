package config

import (
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

func isStrictDecimalInt(node *yaml.Node) (int, bool) {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!int" || node.Style != 0 {
		return 0, false
	}
	v := node.Value
	if v == "0" {
		return 0, true
	}
	if len(v) == 0 || v[0] < '1' || v[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return n, true
}

func isValidRoomNumber(r int) bool {
	return r >= 101 && r <= 9999 && r%100 >= 1 && r%100 <= 99
}

func isStrictRangeLiteral(s string) (start, end int, ok bool) {
	idx := strings.Index(s, "..")
	if idx < 0 {
		return 0, 0, false
	}
	left := s[:idx]
	right := s[idx+2:]
	if strings.Contains(right, "..") {
		return 0, 0, false
	}
	if !isRoomToken(left) || !isRoomToken(right) {
		return 0, 0, false
	}
	var err error
	start, err = strconv.Atoi(left)
	if err != nil {
		return 0, 0, false
	}
	end, err = strconv.Atoi(right)
	if err != nil {
		return 0, 0, false
	}
	return start, end, true
}

func isRoomToken(s string) bool {
	if len(s) != 3 && len(s) != 4 {
		return false
	}
	if s[0] < '1' || s[0] > '9' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseRoomSpec parses either a single strict base-10 room integer or a bounded same-floor
// inclusive range literal ("101..149" / "1001..1049") from a yaml.Node.
func ParseRoomSpec(node *yaml.Node, basePath string) ([]int, []ValidationError) {
	if node == nil {
		return nil, []ValidationError{{
			Path:    basePath,
			Message: "部屋番号が未指定です。3桁または4桁の整数（例: 101）か範囲文字列（例: \"101..149\"）を指定してください。",
		}}
	}
	if node.Kind != yaml.ScalarNode {
		return nil, []ValidationError{{
			Path:    basePath,
			Line:    node.Line,
			Col:     node.Column,
			Message: "部屋番号は整数または \"101..149\" のような範囲文字列で指定してください。",
		}}
	}

	switch node.Tag {
	case "!!int":
		r, ok := isStrictDecimalInt(node)
		if !ok {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋番号 %q の書式が不正です。先頭0や符号・区切り記号・16進表記のない10進整数（例: 101）で指定してください。", node.Value),
			}}
		}
		if !isValidRoomNumber(r) {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋番号 %d は範囲外です。101〜9999（下2桁が01〜99）の範囲で指定してください。", r),
			}}
		}
		return []int{r}, nil

	case "!!str":
		start, end, ok := isStrictRangeLiteral(node.Value)
		if !ok {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋指定 %q の書式が不正です。単一の部屋番号は引用符なしの整数（例: 101）、範囲は \"101..149\" の形式で指定してください。", node.Value),
			}}
		}
		if !isValidRoomNumber(start) || !isValidRoomNumber(end) {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋範囲 %q に範囲外の部屋番号が含まれています（101〜9999、下2桁01〜99のみ有効）。", node.Value),
			}}
		}
		if start > end {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋範囲 %q の開始番号が終了番号より大きいです。", node.Value),
			}}
		}
		if start/100 != end/100 {
			return nil, []ValidationError{{
				Path:    basePath,
				Line:    node.Line,
				Col:     node.Column,
				Message: fmt.Sprintf("部屋範囲 %q は同じ階の中で指定してください。", node.Value),
			}}
		}
		rooms := make([]int, 0, end-start+1)
		for r := start; r <= end; r++ {
			rooms = append(rooms, r)
		}
		return rooms, nil

	default:
		return nil, []ValidationError{{
			Path:    basePath,
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("部屋番号の型が不正です（%q）。整数または \"101..149\" の範囲文字列を指定してください。", node.Value),
		}}
	}
}
