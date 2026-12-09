package srctext

import "testing"

func TestJoin(t *testing.T) {
	src := []byte("[\n x,\n /* comment */ y,\n] [z, ]")
	tokens := []Token{
		{"[", 0, 1},
		{"x", 3, 4},
		{",", 4, 5},
		{"y", 21, 22},
		{",", 22, 23},
		{"]", 24, 25},
		{"[", 26, 27},
		{"z", 27, 28},
		{",", 28, 29},
		{"]", 30, 31},
	}
	if got, want := Join(src, tokens, "()[]"), "[x, y] [z, ]"; got != want {
		t.Errorf("Join = %q, want %q", got, want)
	}
}

func TestBlank(t *testing.T) {
	for _, tc := range []struct {
		gap  string
		max  int
		want bool
	}{
		{" \t\r\n\f", 1, true},
		{"\n\n", 1, false},
		{"\n\n", -1, true},
		{" /* comment */ ", -1, false},
	} {
		if got := Blank([]byte(tc.gap), tc.max); got != tc.want {
			t.Errorf("Blank(%q, %d) = %t, want %t", tc.gap, tc.max, got, tc.want)
		}
	}
}

func TestStartsOwnLine(t *testing.T) {
	src := []byte("  a b\r\n\tc")
	for _, tc := range []struct {
		offset int
		want   bool
	}{{2, true}, {4, false}, {8, true}} {
		if got := StartsOwnLine(src, tc.offset); got != tc.want {
			t.Errorf("StartsOwnLine(%q, %d) = %t, want %t", src, tc.offset, got, tc.want)
		}
	}
}

func TestJoinReplacementText(t *testing.T) {
	src := []byte("f(\n value,\n)")
	tokens := []Token{{"f", 0, 1}, {"(", 1, 2}, {"…", 4, 9}, {",", 9, 10}, {")", 11, 12}}
	if got := Join(src, tokens, "()"); got != "f(…)" {
		t.Errorf("Join = %q, want %q", got, "f(…)")
	}
}
