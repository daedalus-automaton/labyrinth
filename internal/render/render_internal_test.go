package render

import (
	"testing"
)

func TestRuneLen(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"", 0},
		{"hello", 5},
		{"hello world", 11},
		{"测试", 2},
		{"hello 测试", 8},
		{"🎉", 1},
		{"a🎉b", 3},
	}

	for _, tc := range tests {
		result := runeLen(tc.input)
		if result != tc.expected {
			t.Errorf("runeLen(%q) = %d, want %d", tc.input, result, tc.expected)
		}
	}
}

func TestRuneTruncate(t *testing.T) {
	tests := []struct {
		input    string
		maxRunes int
		expected string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hell…"},
		{"hello world", 6, "hello…"},
		{"测试", 1, "测"},
		{"🎉🎊", 1, "🎉"},
		{"a", 1, "a"},
		{"", 5, ""},
	}

	for _, tc := range tests {
		result := runeTruncate(tc.input, tc.maxRunes)
		if result != tc.expected {
			t.Errorf("runeTruncate(%q, %d) = %q, want %q", tc.input, tc.maxRunes, result, tc.expected)
		}
	}
}

func TestPadRightRunes(t *testing.T) {
	tests := []struct {
		input  string
		width  int
		expect string
	}{
		{"hi", 5, "hi   "},
		{"hello", 5, "hello"},
		{"测试", 6, "测试    "},
		{"🎉", 3, "🎉  "},
		{"", 3, "   "},
	}

	for _, tc := range tests {
		result := padRightRunes(tc.input, tc.width)
		if result != tc.expect {
			t.Errorf("padRightRunes(%q, %d) = %q, want %q", tc.input, tc.width, result, tc.expect)
		}
	}
}

func TestPadRight(t *testing.T) {
	tests := []struct {
		input  string
		width  int
		expect string
	}{
		{"hi", 5, "hi   "},
		{"hello", 5, "hello"},
		{"", 3, "   "},
	}

	for _, tc := range tests {
		result := padRight(tc.input, tc.width)
		if result != tc.expect {
			t.Errorf("padRight(%q, %d) = %q, want %q", tc.input, tc.width, result, tc.expect)
		}
	}
}
