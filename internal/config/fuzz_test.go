package config

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

func FuzzParseRoomSpec(f *testing.F) {
	seeds := []string{"101", "101..149", "1001..1060", "100..200", "9999", "0101", "101..101..102", "abc"}
	for _, s := range seeds {
		f.Add(s, true)
		f.Add(s, false)
	}
	f.Fuzz(func(t *testing.T, val string, asInt bool) {
		tag := "!!str"
		if asInt {
			tag = "!!int"
		}
		node := &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   tag,
			Value: val,
			Line:  1,
			Column: 1,
		}
		rooms, errs := ParseRoomSpec(node, "fuzz")
		if len(errs) == 0 && len(rooms) > 99 {
			t.Fatalf("ParseRoomSpec returned %d rooms (> 99) for %q", len(rooms), val)
		}
	})
}

func FuzzLoadConfig(f *testing.F) {
	f.Add([]byte("title: \"test\"\nfloors:\n  1: [\"101..105\"]\nfloor_tasks:\n  1:\n    t: auto\n"))
	f.Add([]byte("title: 123\nfloors: {}\n"))
	f.Add([]byte("\xef\xbb\xbf---\n\tbad: 1\n"))
	f.Add([]byte("title: \"test\"\nfloors:\n  1: [\"101..105\"]\nexcluded_rooms: [101, \"102..103\"]\nfixed_roles:\n  r1: [102]\nfloor_tasks:\n  1:\n    t: auto\n"))
	f.Add([]byte("title: \"test\"\nfloors:\n  1: [101]\nexcluded_rooms: bad\nfloor_tasks:\n  1:\n    t: 1\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		cfg, err := LoadBytes(raw)
		if err == nil && cfg == nil {
			t.Fatal("LoadBytes returned nil config with nil error")
		}
	})
}
