// Pattern cases adapted from github.com/go-git/go-git/v5 v5.19.3, licensed under Apache-2.0.
package gitignore

import "testing"

func TestPattern(t *testing.T) {
	cases := []struct {
		pattern       string
		domain, parts []string
		dir           bool
		want          MatchResult
	}{
		{"!vul?ano", nil, []string{"value", "vulkano", "tail"}, false, Include},
		{"value", []string{"head", "middle", "tail"}, []string{"head", "middle"}, false, NoMatch},
		{"value", []string{"head", "middle", "tail"}, []string{"head", "middle", "tail"}, false, NoMatch},
		{"value", []string{"head", "middle", "tail"}, []string{"head", "middle", "_tail_", "value"}, false, NoMatch},
		{"middle/", []string{"value", "volcano"}, []string{"value", "volcano", "middle", "tail"}, false, Exclude},
		{"volcano/", []string{"value", "volcano"}, []string{"value", "volcano", "tail"}, true, NoMatch},
		{"value", nil, []string{"value", "tail"}, false, Exclude},
		{"value", nil, []string{"head", "value", "tail"}, false, Exclude},
		{"value", nil, []string{"head", "value"}, false, Exclude},
		{"value/", nil, []string{"value", "tail"}, false, Exclude},
		{"value/", nil, []string{"head", "value", "tail"}, false, Exclude},
		{"value/", nil, []string{"head", "value"}, true, Exclude},
		{"value/", nil, []string{"head", "value"}, false, NoMatch},
		{"value", nil, []string{"head", "val", "tail"}, false, NoMatch},
		{"val", nil, []string{"head", "value", "tail"}, false, NoMatch},
		{"v*o", nil, []string{"value", "vulkano", "tail"}, false, Exclude},
		{"vul?ano", nil, []string{"value", "vulkano", "tail"}, false, Exclude},
		{"v[ou]l[kc]ano", nil, []string{"value", "volcano"}, false, Exclude},
		{"v[ou]l[", nil, []string{"value", "vol["}, false, NoMatch},
		{"/value/vul?ano", nil, []string{"value", "vulkano", "tail"}, false, Exclude},
		{"middle/tail/", []string{"value", "volcano"}, []string{"value", "volcano", "middle", "tail"}, true, Exclude},
		{"volcano/tail", []string{"value", "volcano"}, []string{"value", "volcano", "tail"}, false, NoMatch},
		{"value/vul?ano", nil, []string{"value", "vulkano", "tail"}, false, Exclude},
		{"value/vulkano", nil, []string{"value", "volcano"}, false, NoMatch},
		{"value/vul?ano", nil, []string{"value"}, false, NoMatch},
		{"/value/volcano", nil, []string{"value", "value", "volcano"}, false, NoMatch},
		{"**/*lue/vol?ano", nil, []string{"value", "volcano", "tail"}, false, Exclude},
		{"**/*lue/vol?ano", nil, []string{"head", "value", "volcano", "tail"}, false, Exclude},
		{"**/*lue/vol?ano", nil, []string{"head", "value", "Volcano", "tail"}, false, NoMatch},
		{"**/*lue/vol?ano/", nil, []string{"head", "value", "volcano", "tail"}, false, Exclude},
		{"**/*lue/vol?ano/", nil, []string{"head", "value", "volcano"}, true, Exclude},
		{"**/*lue/vol?ano/", nil, []string{"head", "value", "Colcano"}, true, NoMatch},
		{"**/*lue/vol?ano/", nil, []string{"head", "value", "volcano"}, false, NoMatch},
		{"/*lue/vol?ano/**", nil, []string{"value", "volcano", "tail", "moretail"}, false, Exclude},
		{"/*lue/vol?ano/**", nil, []string{"value", "volcano"}, false, Exclude},
		{"/*lue/**/vol?ano", nil, []string{"value", "volcano"}, false, Exclude},
		{"/*lue/**/vol?ano", nil, []string{"value", "middle", "volcano"}, false, Exclude},
		{"/*lue/**/vol?ano", nil, []string{"value", "middle1", "middle2", "volcano"}, false, Exclude},
		{"/*lue/**/vol?ano/", nil, []string{"value", "middle1", "middle2", "volcano"}, true, Exclude},
		{"/*lue/**/vol?ano/", nil, []string{"value", "middle1", "middle2", "volcano"}, false, NoMatch},
		{"/*lue/**/vol?ano/", nil, []string{"value", "middle1", "middle2", "volcano", "tail"}, false, Exclude},
		{"/*lue/**foo/vol?ano", nil, []string{"value", "foo", "volcano", "tail"}, false, NoMatch},
		{"**/head/v[ou]l[kc]ano", nil, []string{"value", "head", "volcano"}, false, Exclude},
		{"**/head/v[ou]l[", nil, []string{"value", "head", "vol["}, false, NoMatch},
		{"/value/**/v[ou]l[", nil, []string{"value", "head", "vol["}, false, NoMatch},
		{"**/android/**/GeneratedPluginRegistrant.java", nil, []string{"packages", "flutter_tools", "lib", "src", "android", "gradle.dart"}, false, NoMatch},
		{`\#hash.go`, nil, []string{"#hash.go"}, false, Exclude},
		{`\!keep`, nil, []string{"!keep"}, false, Exclude},
		{`name\ `, nil, []string{"name "}, false, Exclude},
		{`name\ `, nil, []string{"name"}, false, NoMatch},
		{"foo**", nil, []string{"foobar"}, false, Exclude},
		{"dir/foo**", nil, []string{"dir", "foobar"}, false, NoMatch},
	}
	for _, tc := range cases {
		if got := ParsePattern(tc.pattern, tc.domain).Match(tc.parts, tc.dir); got != tc.want {
			t.Errorf("pattern %q in %q against %q (dir=%t): got %v, want %v", tc.pattern, tc.domain, tc.parts, tc.dir, got, tc.want)
		}
	}
}
