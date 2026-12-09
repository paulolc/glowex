package utils

import (
	"os"
	"path/filepath"
	"testing"
)

// Tests for HeadingUpperFlags (design B1, v1.9.2): the flags
// mirror glamour's heading-style cascade — the per-level
// block's `upper` wins over the base heading block's.

func writeStyle(t *testing.T, json string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "style.json")
	if err := os.WriteFile(path, []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHeadingUpperFlagsBaseUppercasesAllLevels(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t, `{"heading": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if !flags[level] {
			t.Errorf("level %d: upper = false, want true (base heading upper)", level)
		}
	}
}

func TestHeadingUpperFlagsPerLevelOverrideWins(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t,
		`{"heading": {"upper": true}, "h2": {"upper": false}, "h4": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	if flags[2] {
		t.Error("level 2: the per-level upper:false must win over the base upper:true")
	}
	for _, level := range []int{1, 3, 4, 5, 6} {
		if !flags[level] {
			t.Errorf("level %d: upper = false, want true", level)
		}
	}
}

func TestHeadingUpperFlagsSingleLevelOnly(t *testing.T) {
	flags, err := HeadingUpperFlags(writeStyle(t, `{"h3": {"upper": true}}`))
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if got := flags[level]; got != (level == 3) {
			t.Errorf("level %d: upper = %v, want %v", level, got, level == 3)
		}
	}
}

func TestHeadingUpperFlagsBuiltinStyles(t *testing.T) {
	// The built-in styles set no heading `upper`; the pager's
	// H1 uppercase comes from the renderer option, not the
	// style, and is modelled by the caller.
	flags, err := HeadingUpperFlags("dark")
	if err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 6; level++ {
		if flags[level] {
			t.Errorf("level %d: dark style upper = true, want false", level)
		}
	}
}
