package cli

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipLine(t *testing.T) {
	a := func(n int) string { return strings.Repeat("a", n) }
	for _, tc := range []struct {
		name       string
		line       string
		start, end int
		want       string
		omitted    int
	}{
		{"at limit", a(1000), 0, 0, a(1000), 0},
		{"saving below marker", a(1039), 0, 0, a(1039), 0},
		{"saving equal to marker", a(1040), 0, 0, a(1040), 0},
		{"saving above marker", a(1041), 0, 0, a(1000) + "[... 41 bytes omitted (--max-columns 0)]", 41},
		{"two markers exceed saving", a(520) + "M" + a(519), 520, 521, a(520) + "M" + a(519), 0},
		{"singular", a(3000), 498, 503, "[... 1 byte omitted (--max-columns 0)]" + a(1000) + "[... 1999 bytes omitted (--max-columns 0)]", 2000},
		{"head", a(1500), 0, 0, a(1000) + "[... 500 bytes omitted (--max-columns 0)]", 500},
		{"centred", a(1500) + "MATCH" + a(1495), 1500, 1505, "[... 1003 bytes omitted (--max-columns 0)]" + a(497) + "MATCH" + a(498) + "[... 997 bytes omitted (--max-columns 0)]", 2000},
		{"at end", a(2995) + "MATCH", 2995, 3000, "[... 2000 bytes omitted (--max-columns 0)]" + a(995) + "MATCH", 2000},
		{"at start", "MATCH" + a(2995), 0, 5, "MATCH" + a(995) + "[... 2000 bytes omitted (--max-columns 0)]", 2000},
		{"empty match", a(3000), 1500, 1500, "[... 1000 bytes omitted (--max-columns 0)]" + a(1000) + "[... 1000 bytes omitted (--max-columns 0)]", 2000},
		{"small limit, no saving", a(45), 0, 0, a(45), 0},
		{"small limit, saving", a(46), 0, 0, a(5) + "[... 41 bytes omitted (--max-columns 0)]", 41},
		{"long match", a(100) + strings.Repeat("M", 1200) + a(100), 100, 1300, "[... 100 bytes omitted (--max-columns 0)]" + strings.Repeat("M", 1000) + "[... 300 bytes omitted (--max-columns 0)]", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limit := 1000
			if strings.HasPrefix(tc.name, "small limit") {
				limit = 5
			}
			got, omitted := clipLine(tc.line, tc.start, tc.end, limit)
			if got != tc.want || omitted != tc.omitted {
				t.Errorf("got %q (%d), want %q (%d)", got, omitted, tc.want, tc.omitted)
			}
		})
	}
}

var marker = regexp.MustCompile(`\[\.\.\. \d+ bytes? omitted \(--max-columns 0\)\]`)

func TestClipLineRuneBoundaries(t *testing.T) {
	line := strings.Repeat("あ", 1000)
	for _, span := range [][2]int{{0, 0}, {1501, 1504}, {2997, 3000}} {
		got, omitted := clipLine(line, span[0], span[1], 1000)
		kept := marker.ReplaceAllString(got, "")
		if !utf8.ValidString(got) || len(kept)%3 != 0 || len(kept)+omitted != len(line) || len(kept) > 1000 {
			t.Errorf("%v: kept %d bytes, omitted %d: %q", span, len(kept), omitted, got)
		}
	}
}

func TestClipLineInvalidUTF8(t *testing.T) {
	line := strings.Repeat("\x80", 3000)
	for _, tc := range []struct{ start, end, kept int }{{0, 0, 997}, {1500, 1500, 994}, {2999, 3000, 997}} {
		got, omitted := clipLine(line, tc.start, tc.end, 1000)
		if kept := len(marker.ReplaceAllString(got, "")); kept != tc.kept || kept+omitted != len(line) {
			t.Errorf("%d-%d: kept %d, omitted %d", tc.start, tc.end, kept, omitted)
		}
	}
}
