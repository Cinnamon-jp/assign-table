package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	// MaxConfigBytes caps input.yaml at 1 MiB.
	MaxConfigBytes = 1 << 20
	maxYAMLDepth   = 16
)

var yamlLineErrRe = regexp.MustCompile(`line (\d+)`)

type rawRoomEntry struct {
	room int
	line int
	col  int
	path string
}

type parsedFloor struct {
	floor int
	line  int
	col   int
	rooms []rawRoomEntry
}

type parsedFixedRole struct {
	name  string
	line  int
	col   int
	rooms []rawRoomEntry
}

type parsedTask struct {
	name   string
	count  int
	isAuto bool
	line   int
	col    int
}

type parsedFloorTasks struct {
	floor int
	line  int
	col   int
	tasks []parsedTask
}

type parsedInput struct {
	hasTitle      bool
	title         string
	hasFloors     bool
	floors        []parsedFloor
	facilities    []rawRoomEntry
	vacants       []rawRoomEntry
	excluded      []rawRoomEntry
	fixedRoles    []parsedFixedRole
	hasFloorTasks bool
	floorTasks    []parsedFloorTasks
}

// LoadFile reads and validates a configuration file at path.
func LoadFile(path string) (*ValidatedConfig, error) {
	cfg, _, err := LoadFileWithSummary(path)
	return cfg, err
}

// LoadFileWithSummary reads and validates a configuration file at path, returning
// per-floor summaries whenever floors could be parsed (including on validation errors).
func LoadFileWithSummary(path string) (*ValidatedConfig, []FloorSummary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
	if err != nil {
		return nil, nil, err
	}
	return LoadBytesWithSummary(raw)
}

// LoadBytes parses and validates YAML configuration bytes.
func LoadBytes(raw []byte) (*ValidatedConfig, error) {
	cfg, _, err := LoadBytesWithSummary(raw)
	return cfg, err
}

// LoadBytesWithSummary parses and validates YAML configuration bytes, returning
// per-floor summaries whenever floors could be parsed (including on validation errors).
func LoadBytesWithSummary(raw []byte) (*ValidatedConfig, []FloorSummary, error) {
	if len(raw) > MaxConfigBytes {
		return nil, nil, ValidationErrors{{
			Message: "input.yaml のサイズが上限（1 MiB）を超えています。不要な記述やコメントを減らしてください。",
		}}
	}

	if len(raw) >= 2 && ((raw[0] == 0xFF && raw[1] == 0xFE) || (raw[0] == 0xFE && raw[1] == 0xFF)) {
		return nil, nil, ValidationErrors{{
			Line:    1,
			Message: "文字コードが UTF-16 です。メモ帳などで「UTF-8」として保存し直してください。",
		}}
	}

	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	if !utf8.Valid(raw) {
		return nil, nil, ValidationErrors{{
			Message: "文字コードが UTF-8 ではありません。メモ帳などで「UTF-8」として保存し直してください。",
		}}
	}

	if strings.TrimSpace(string(raw)) == "" {
		return nil, nil, ValidationErrors{{
			Line:    1,
			Message: "input.yaml が空です。設定内容を記述してください。",
		}}
	}

	if indentErrs := checkLeadingWhitespace(string(raw)); len(indentErrs) > 0 {
		return nil, nil, indentErrs
	}

	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, ValidationErrors{{
				Line:    1,
				Message: "input.yaml に有効な設定内容がありません。",
			}}
		}
		line := extractYAMLErrorLine(err)
		return nil, nil, ValidationErrors{{
			Line:    line,
			Message: fmt.Sprintf("YAML の構文エラーです。コロン（:）の後ろの半角スペースやインデントを確認してください。（詳細: %v）", err),
		}}
	}

	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		line := extra.Line
		if err != nil && line == 0 {
			line = extractYAMLErrorLine(err)
		}
		return nil, nil, ValidationErrors{{
			Line:    line,
			Message: "複数の YAML ドキュメント（---）は使用できません。1つの設定にまとめてください。",
		}}
	}

	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil, ValidationErrors{{
			Line:    1,
			Message: "input.yaml に有効な設定内容がありません。",
		}}
	}

	root := doc.Content[0]
	var astErrs ValidationErrors
	checkASTSafety(root, 1, &astErrs)
	if len(astErrs) > 0 {
		return nil, nil, astErrs
	}

	parsed, errs := parseDocument(root)
	valCfg, summaries, valErrs := validateParsed(parsed, &errs)
	if len(valErrs) > 0 {
		return nil, summaries, valErrs
	}
	return valCfg, summaries, nil
}

func extractYAMLErrorLine(err error) int {
	if err == nil {
		return 0
	}
	m := yamlLineErrRe.FindStringSubmatch(err.Error())
	if len(m) != 2 {
		return 0
	}
	line, convErr := strconv.Atoi(m[1])
	if convErr != nil {
		return 0
	}
	return line
}

func checkLeadingWhitespace(s string) ValidationErrors {
	var errs ValidationErrors
	lines := strings.Split(s, "\n")
	for idx, line := range lines {
		hasTab := false
		hasFullWidth := false
		for i := 0; i < len(line); {
			r, size := utf8.DecodeRuneInString(line[i:])
			if r == ' ' {
				i += size
				continue
			}
			if r == '\t' {
				hasTab = true
				i += size
				continue
			}
			if r == '\u3000' {
				hasFullWidth = true
				i += size
				continue
			}
			break
		}
		if hasTab || hasFullWidth {
			lineNum := idx + 1
			var reasons []string
			if hasTab {
				reasons = append(reasons, "タブ文字（Tab）")
			}
			if hasFullWidth {
				reasons = append(reasons, "全角スペース")
			}
			errs = append(errs, ValidationError{
				Line:    lineNum,
				Message: fmt.Sprintf("行頭のインデントに%sが使われています。半角スペースに置き換えてください。", strings.Join(reasons, "と")),
			})
		}
	}
	return errs
}

func isAllowedYAMLTag(tag string) bool {
	switch tag {
	case "", "!!map", "!!seq", "!!str", "!!int", "!!float", "!!bool", "!!null", "!!timestamp":
		return true
	default:
		return false
	}
}

func checkASTSafety(node *yaml.Node, depth int, errs *ValidationErrors) {
	if node == nil {
		return
	}
	if depth > maxYAMLDepth {
		*errs = append(*errs, ValidationError{
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("YAML の階層が深すぎます（上限 %d 階層）。", maxYAMLDepth),
		})
		return
	}
	if node.Kind == yaml.AliasNode {
		*errs = append(*errs, ValidationError{
			Line:    node.Line,
			Col:     node.Column,
			Message: "YAML のエイリアス（*参照）は使用できません。直接値を記述してください。",
		})
		return
	}
	if node.Anchor != "" {
		*errs = append(*errs, ValidationError{
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("YAML のアンカー（&%s）は使用できません。直接値を記述してください。", node.Anchor),
		})
	}
	if node.Tag == "!!merge" {
		*errs = append(*errs, ValidationError{
			Line:    node.Line,
			Col:     node.Column,
			Message: "YAML のマージキー（<<）は使用できません。",
		})
	} else if !isAllowedYAMLTag(node.Tag) {
		*errs = append(*errs, ValidationError{
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("カスタムタグ %q は使用できません。", node.Tag),
		})
	}
	for _, child := range node.Content {
		checkASTSafety(child, depth+1, errs)
	}
}

func parseStrictString(node *yaml.Node, path string) (string, *ValidationError) {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		line, col := 0, 0
		if node != nil {
			line, col = node.Line, node.Column
		}
		return "", &ValidationError{
			Path:    path,
			Line:    line,
			Col:     col,
			Message: "文字列として解釈できる値（引用符で囲むか通常の文字列）を指定してください。",
		}
	}
	for _, r := range node.Value {
		if r < 0x20 || r == 0x7F {
			return "", &ValidationError{
				Path:    path,
				Line:    node.Line,
				Col:     node.Column,
				Message: "制御文字（改行やタブなど）は使用できません。",
			}
		}
	}
	trimmed := strings.TrimSpace(node.Value)
	if trimmed == "" {
		return "", &ValidationError{
			Path:    path,
			Line:    node.Line,
			Col:     node.Column,
			Message: "空文字は指定できません。",
		}
	}
	return trimmed, nil
}

func parseFloorKey(node *yaml.Node, path string) (int, *ValidationError) {
	if node == nil || node.Kind != yaml.ScalarNode {
		return 0, &ValidationError{
			Path:    path,
			Message: "階キーは 1〜99 の整数で指定してください。",
		}
	}
	n, ok := isStrictDecimalInt(node)
	if !ok || n < 1 || n > 99 {
		return 0, &ValidationError{
			Path:    path,
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("階キー %q が不正です。引用符なしの整数（1〜99）で指定してください。", node.Value),
		}
	}
	return n, nil
}

func parseDocument(root *yaml.Node) (*parsedInput, ValidationErrors) {
	out := &parsedInput{}
	var errs ValidationErrors

	if root == nil || root.Kind != yaml.MappingNode {
		line, col := 0, 0
		if root != nil {
			line, col = root.Line, root.Column
		}
		errs = append(errs, ValidationError{
			Path:    "(root)",
			Line:    line,
			Col:     col,
			Message: "input.yaml の最上位はキーと値のマッピング形式である必要があります。",
		})
		return out, errs
	}

	seenTop := make(map[string]bool, 7)
	for i := 0; i+1 < len(root.Content); i += 2 {
		kNode := root.Content[i]
		vNode := root.Content[i+1]
		if kNode.Kind != yaml.ScalarNode || kNode.Tag != "!!str" {
			errs = append(errs, ValidationError{
				Path:    "(root)",
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("最上位キー %q は文字列で指定してください。", kNode.Value),
			})
			continue
		}
		key := kNode.Value
		if seenTop[key] {
			errs = append(errs, ValidationError{
				Path:    key,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("キー %q が重複しています。", key),
			})
			continue
		}
		seenTop[key] = true

		switch key {
		case "title":
			out.hasTitle = true
			title, err := parseStrictString(vNode, "title")
			if err != nil {
				errs = append(errs, *err)
			} else {
				out.title = title
			}
		case "floors":
			out.hasFloors = true
			out.floors = parseFloorsSection(vNode, &errs)
		case "facilities":
			out.facilities = parseRoomListSection(vNode, "facilities", &errs)
		case "vacant_rooms":
			out.vacants = parseRoomListSection(vNode, "vacant_rooms", &errs)
		case "excluded_rooms":
			out.excluded = parseRoomListSection(vNode, "excluded_rooms", &errs)
		case "fixed_roles":
			out.fixedRoles = parseFixedRolesSection(vNode, &errs)
		case "floor_tasks":
			out.hasFloorTasks = true
			out.floorTasks = parseFloorTasksSection(vNode, &errs)
		default:
			errs = append(errs, ValidationError{
				Path:    key,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("未定義のキー %q です。使用できる最上位キーは title, floors, facilities, vacant_rooms, excluded_rooms, fixed_roles, floor_tasks のみです。", key),
			})
		}
	}

	return out, errs
}

func isNullScalar(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.ScalarNode && node.Tag == "!!null"
}

func parseRoomList(node *yaml.Node, basePath string, errs *ValidationErrors) []rawRoomEntry {
	var out []rawRoomEntry
	for idx, item := range node.Content {
		itemPath := fmt.Sprintf("%s[%d]", basePath, idx)
		rooms, parseErrs := ParseRoomSpec(item, itemPath)
		if len(parseErrs) > 0 {
			*errs = append(*errs, parseErrs...)
			continue
		}
		for _, r := range rooms {
			out = append(out, rawRoomEntry{
				room: r,
				line: item.Line,
				col:  item.Column,
				path: itemPath,
			})
		}
	}
	return out
}

func parseFloorsSection(node *yaml.Node, errs *ValidationErrors) []parsedFloor {
	if node == nil || node.Kind != yaml.MappingNode {
		line, col := 0, 0
		if node != nil {
			line, col = node.Line, node.Column
		}
		*errs = append(*errs, ValidationError{
			Path:    "floors",
			Line:    line,
			Col:     col,
			Message: "floors は階番号（整数）をキーとするマッピング形式で指定してください。",
		})
		return nil
	}
	if len(node.Content) == 0 {
		*errs = append(*errs, ValidationError{
			Path:    "floors",
			Line:    node.Line,
			Col:     node.Column,
			Message: "floors には少なくとも1つの階を指定してください。",
		})
		return nil
	}

	var floors []parsedFloor
	seenFloors := make(map[int]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode := node.Content[i]
		vNode := node.Content[i+1]
		fPath := fmt.Sprintf("floors.%s", kNode.Value)
		fNum, kErr := parseFloorKey(kNode, fPath)
		if kErr != nil {
			*errs = append(*errs, *kErr)
			continue
		}
		fPath = fmt.Sprintf("floors.%d", fNum)
		if seenFloors[fNum] {
			*errs = append(*errs, ValidationError{
				Path:    fPath,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("%d階が重複しています。", fNum),
			})
			continue
		}
		seenFloors[fNum] = true

		if vNode.Kind != yaml.SequenceNode {
			*errs = append(*errs, ValidationError{
				Path:    fPath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: "各階の部屋指定は配列（[...] または - で始まるリスト）で指定してください。",
			})
			continue
		}
		if len(vNode.Content) == 0 {
			*errs = append(*errs, ValidationError{
				Path:    fPath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: fmt.Sprintf("%d階の部屋リストが空です。少なくとも1部屋を指定してください。", fNum),
			})
			continue
		}

		rooms := parseRoomList(vNode, fPath, errs)
		floors = append(floors, parsedFloor{
			floor: fNum,
			line:  kNode.Line,
			col:   kNode.Column,
			rooms: rooms,
		})
	}
	return floors
}

func parseRoomListSection(node *yaml.Node, section string, errs *ValidationErrors) []rawRoomEntry {
	if node == nil || isNullScalar(node) {
		return nil
	}
	if node.Kind != yaml.SequenceNode {
		*errs = append(*errs, ValidationError{
			Path:    section,
			Line:    node.Line,
			Col:     node.Column,
			Message: fmt.Sprintf("%s は配列（[...] または - で始まるリスト）で指定してください。", section),
		})
		return nil
	}
	return parseRoomList(node, section, errs)
}

func parseFixedRolesSection(node *yaml.Node, errs *ValidationErrors) []parsedFixedRole {
	if node == nil || isNullScalar(node) {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		*errs = append(*errs, ValidationError{
			Path:    "fixed_roles",
			Line:    node.Line,
			Col:     node.Column,
			Message: "fixed_roles は役職名をキー、部屋リストを値とするマッピング形式で指定してください。",
		})
		return nil
	}

	var roles []parsedFixedRole
	seenRoles := make(map[string]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode := node.Content[i]
		vNode := node.Content[i+1]
		rawPath := fmt.Sprintf("fixed_roles.%s", kNode.Value)
		name, kErr := parseStrictString(kNode, rawPath)
		if kErr != nil {
			*errs = append(*errs, *kErr)
			continue
		}
		rolePath := fmt.Sprintf("fixed_roles.%s", name)
		if seenRoles[name] {
			*errs = append(*errs, ValidationError{
				Path:    rolePath,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("役職名 %q が重複しています。", name),
			})
			continue
		}
		seenRoles[name] = true

		if vNode.Kind != yaml.SequenceNode {
			*errs = append(*errs, ValidationError{
				Path:    rolePath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: fmt.Sprintf("役職 %q の値は配列（[...] または []）で指定してください。", name),
			})
			continue
		}
		rooms := parseRoomList(vNode, rolePath, errs)
		roles = append(roles, parsedFixedRole{
			name:  name,
			line:  kNode.Line,
			col:   kNode.Column,
			rooms: rooms,
		})
	}
	return roles
}

func parseFloorTasksSection(node *yaml.Node, errs *ValidationErrors) []parsedFloorTasks {
	if node == nil || isNullScalar(node) {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		*errs = append(*errs, ValidationError{
			Path:    "floor_tasks",
			Line:    node.Line,
			Col:     node.Column,
			Message: "floor_tasks は階番号（整数）をキーとするマッピング形式で指定してください。",
		})
		return nil
	}

	var out []parsedFloorTasks
	seenFloors := make(map[int]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode := node.Content[i]
		vNode := node.Content[i+1]
		fPath := fmt.Sprintf("floor_tasks.%s", kNode.Value)
		fNum, kErr := parseFloorKey(kNode, fPath)
		if kErr != nil {
			*errs = append(*errs, *kErr)
			continue
		}
		fPath = fmt.Sprintf("floor_tasks.%d", fNum)
		if seenFloors[fNum] {
			*errs = append(*errs, ValidationError{
				Path:    fPath,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("floor_tasks に %d階が重複しています。", fNum),
			})
			continue
		}
		seenFloors[fNum] = true

		if isNullScalar(vNode) {
			out = append(out, parsedFloorTasks{
				floor: fNum,
				line:  kNode.Line,
				col:   kNode.Column,
			})
			continue
		}
		if vNode.Kind != yaml.MappingNode {
			*errs = append(*errs, ValidationError{
				Path:    fPath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: fmt.Sprintf("%d階のタスク定義はマッピング形式で指定してください。", fNum),
			})
			continue
		}

		tasks := parseSingleFloorTasks(vNode, fPath, errs)
		out = append(out, parsedFloorTasks{
			floor: fNum,
			line:  kNode.Line,
			col:   kNode.Column,
			tasks: tasks,
		})
	}
	return out
}

func parseSingleFloorTasks(node *yaml.Node, basePath string, errs *ValidationErrors) []parsedTask {
	var tasks []parsedTask
	seenTasks := make(map[string]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode := node.Content[i]
		vNode := node.Content[i+1]
		rawPath := fmt.Sprintf("%s.%s", basePath, kNode.Value)
		name, kErr := parseStrictString(kNode, rawPath)
		if kErr != nil {
			*errs = append(*errs, *kErr)
			continue
		}
		taskPath := fmt.Sprintf("%s.%s", basePath, name)
		if seenTasks[name] {
			*errs = append(*errs, ValidationError{
				Path:    taskPath,
				Line:    kNode.Line,
				Col:     kNode.Column,
				Message: fmt.Sprintf("タスク名 %q が同じ階内で重複しています。", name),
			})
			continue
		}
		seenTasks[name] = true

		if vNode.Kind != yaml.ScalarNode {
			*errs = append(*errs, ValidationError{
				Path:    taskPath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: fmt.Sprintf("タスク %q の人数は 0 以上の整数または auto で指定してください。", name),
			})
			continue
		}

		switch vNode.Tag {
		case "!!int":
			n, ok := isStrictDecimalInt(vNode)
			if !ok {
				*errs = append(*errs, ValidationError{
					Path:    taskPath,
					Line:    vNode.Line,
					Col:     vNode.Column,
					Message: fmt.Sprintf("タスク %q の人数 %q が不正です。引用符なしの 0 以上の10進整数（例: 3）を指定してください。", name, vNode.Value),
				})
				continue
			}
			tasks = append(tasks, parsedTask{
				name:  name,
				count: n,
				line:  vNode.Line,
				col:   vNode.Column,
			})
		case "!!str":
			if vNode.Value != "auto" {
				*errs = append(*errs, ValidationError{
					Path:    taskPath,
					Line:    vNode.Line,
					Col:     vNode.Column,
					Message: fmt.Sprintf("タスク %q の人数 %q が不正です。引用符なしの整数または auto を指定してください。", name, vNode.Value),
				})
				continue
			}
			tasks = append(tasks, parsedTask{
				name:   name,
				isAuto: true,
				line:   vNode.Line,
				col:    vNode.Column,
			})
		default:
			*errs = append(*errs, ValidationError{
				Path:    taskPath,
				Line:    vNode.Line,
				Col:     vNode.Column,
				Message: fmt.Sprintf("タスク %q の人数 %q が不正です。0 以上の整数または auto を指定してください。", name, vNode.Value),
			})
		}
	}
	return tasks
}
