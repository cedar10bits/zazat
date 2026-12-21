package pyparse

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/cedar10bits/zazat/internal/definition"
)

func mustParse(t *testing.T, src []byte) *File {
	t.Helper()
	f, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTokenSetEnd(t *testing.T) {
	token := newToken(String, 2, 4)
	token.Interp, token.Aborted, token.Recovered = true, true, true
	token.setEnd(6)
	if token.Start() != 2 || token.End() != 6 || token.Kind != String || !token.Interp || !token.Aborted || !token.Recovered {
		t.Fatalf("unexpected token after setEnd: %+v", token)
	}
}

func TestIdentifierTokens(t *testing.T) {
	for _, tt := range []struct {
		src   string
		kinds []Kind
		text  []string
	}{
		{"変数 é e\u0301 ℘ a·b a\u0E33", []Kind{Name, Name, Name, Name, Name, Name}, []string{"変数", "é", "e\u0301", "℘", "a·b", "a\u0E33"}},
		{"€ x€ \xff \u037A \u0E33", []Kind{Error, Name, Error, Error, Error, Error}, []string{"€", "x", "€", "\xff", "\u037A", "\u0E33"}},
		{"\uFC5E", []Kind{Error}, []string{"\uFC5E"}},
	} {
		f := new(Parser).lex([]byte(tt.src))
		var kinds []Kind
		var text []string
		for _, tok := range f.Tokens {
			if tok.Kind < Newline {
				kinds = append(kinds, tok.Kind)
				text = append(text, f.Text(tok))
			}
		}
		if !slices.Equal(kinds, tt.kinds) || !slices.Equal(text, tt.text) || f.Malformed != slices.Contains(tt.kinds, Error) {
			t.Errorf("%q: kinds=%v text=%q malformed=%t", tt.src, kinds, text, f.Malformed)
		}
	}
}

func TestLexicalForms(t *testing.T) {
	for _, tt := range []struct {
		src    string
		interp bool
	}{
		{`R"raw\"quote"`, false},
		{`bR'raw'`, false},
		{`Rb'raw'`, false},
		{`U'unicode'`, false},
		{`Fr'{{literal}}'`, false},
		{`rF"{f"{x}"!r:{width}.{precision}}"`, true},
		{`tR"{value}"`, true},
		{`Rt"{value}"`, true},
		{`f"\N{EM DASH}"`, false},
		{`t"\N{EM DASH}"`, false},
		{`rf"\N{name}"`, true},
		{`f"\N{EM DASH}{value}"`, true},
		{"'''one\ntwo'''", false},
		{"\"one\\\r\ntwo\"", false},
		{"f\"{value # comment\n}\"", true},
	} {
		t.Run(tt.src, func(t *testing.T) {
			f := mustParse(t, []byte("X = "+tt.src))
			v := f.Root.Stmts[0].Assignment.Value
			if f.Malformed || v.Kind != StringValue || v.Tokens[0].Interp != tt.interp {
				t.Fatalf("value=%+v malformed=%t", v, f.Malformed)
			}
		})
	}
}

func TestLayoutAndStatements(t *testing.T) {
	src := "if enabled:\n\t@one\n\t# inside\n\t@two\n\tasync def f[T = int](x=(\n\t    1,\n\t)):\n\f\t\tpass\n\t# owned by if\n# outside\nmatch x:\n    case 1: A = 1; B = 2\nlazy = 1\ntype: int\nmatch = 2\n"
	f := mustParse(t, []byte(src))
	if f.Malformed || len(f.Root.Stmts) != 5 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
	b := f.Root.Stmts[0].Body
	d := b.Stmts[0]
	if d.Kind != Def || len(d.Decorators) != 2 || f.Line(d.End-1) != 8 || f.Line(b.End) != 10 {
		t.Fatalf("definition=%+v block=%+v", d, b)
	}
	c := f.Root.Stmts[1].Body.Stmts[0]
	if c.Kind != Compound || len(c.Body.Stmts) != 2 {
		t.Fatalf("case=%+v", c)
	}
}

func TestPhysicalContinuations(t *testing.T) {
	f := mustParse(t, []byte("X = \\\r\n    1\rY = 2\n"))
	if f.Malformed || len(f.Root.Stmts) != 2 || f.Line(f.Root.Stmts[1].Start) != 2 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
}

func TestTrailingBackslash(t *testing.T) {
	for _, tail := range []string{"\\", "\\\n", "\\\r\n"} {
		if f := mustParse(t, []byte("X = 1"+tail)); !f.Malformed {
			t.Errorf("no error for trailing %q", tail)
		}
	}
}

func TestInterpolationRecovery(t *testing.T) {
	for _, literal := range []string{`f"{x:abc"`, `t'{value:{width'`, `f"{x`, `f"{x:abc`} {
		t.Run(literal, func(t *testing.T) {
			line := "X = " + literal
			f := mustParse(t, []byte(line+"\r\ndef after(): pass\n"))
			if !f.Malformed || len(f.Root.Stmts) != 2 || f.Text(f.Root.Stmts[1].Name) != "after" {
				t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
			}
			token := f.Root.Stmts[0].Tokens[2]
			if token.Kind != Error || token.End() != len(line) {
				t.Fatalf("error token=%+v, want end=%d", token, len(line))
			}
		})
	}
}

func TestBracketResync(t *testing.T) {
	for _, tt := range []struct {
		head string
		kind StmtKind
	}{
		{"def after(): pass", Def},
		{"class after: pass", Class},
		{"async def after(): pass", Def},
	} {
		f := mustParse(t, []byte("def broken(\n"+tt.head+"\n"))
		if !f.Malformed || len(f.Root.Stmts) != 1 || f.Root.Stmts[0].Kind != tt.kind || f.Text(f.Root.Stmts[0].Name) != "after" {
			t.Errorf("%s: root=%+v malformed=%t", tt.head, f.Root, f.Malformed)
		}
	}
}

func TestDedentToUnknownLevel(t *testing.T) {
	f := mustParse(t, []byte("if outer:\n    if inner:\n        A = 1\n      B = 2\nC = 3\n"))
	if !f.Malformed || len(f.Root.Stmts) != 2 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
	stmts := f.Root.Stmts[0].Body.Stmts
	if len(stmts) != 2 || stmts[0].Kind != Compound || f.Text(stmts[1].Tokens[0]) != "B" {
		t.Fatalf("outer suite=%+v", stmts)
	}
}

func TestMixedTabSpaceIndent(t *testing.T) {
	f := mustParse(t, []byte("class C:\n \tA = 1\n        B = 2\n\tC = 3\nD = 4\n"))
	if f.Malformed || len(f.Root.Stmts) != 2 || len(f.Root.Stmts[0].Body.Stmts) != 3 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
}

func TestTypeAliasOnSharedLine(t *testing.T) {
	f := mustParse(t, []byte("if enabled: x = 1; type Alias[T = int] = T; y = 2\n"))
	body := f.Root.Stmts[0].Body
	if f.Malformed || len(body.Stmts) != 3 || body.Stmts[1].Kind != TypeAlias || f.Text(body.Stmts[1].Name) != "Alias" {
		t.Fatalf("body=%+v malformed=%t", body, f.Malformed)
	}
}

func TestDeepSuiteRecovery(t *testing.T) {
	var src strings.Builder
	for i := range 515 {
		src.WriteString(strings.Repeat(" ", i) + "if x:\n")
	}
	src.WriteString(strings.Repeat(" ", 515) + "hidden = 1\nafter = 2\n")
	f := mustParse(t, []byte(src.String()))
	if !f.Malformed || len(f.Root.Stmts) != 2 || f.Text(f.Root.Stmts[1].Tokens[0]) != "after" {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
}

func TestMalformedAssignmentAndInlineSuite(t *testing.T) {
	for _, src := range []string{"a, *b, *c = values\n", "(a, b): int = values\n", "if x: def f(): pass\n", "type Alias[T]\n"} {
		if f := mustParse(t, []byte(src)); !f.Malformed {
			t.Errorf("expected malformed input: %q", src)
		}
	}
}

func TestInterpolationEscapesAndBrackets(t *testing.T) {
	for _, tc := range []struct {
		src       string
		malformed bool
	}{{"f\"{(x]}\"", true}, {"f\"{x + \\\n 1}\"", false}, {`f"\N{unfinished"`, true}} {
		f := mustParse(t, []byte("x = "+tc.src+"\n"))
		if len(f.Root.Stmts) != 1 || f.Malformed != tc.malformed {
			t.Errorf("%q: root=%+v malformed=%t", tc.src, f.Root, f.Malformed)
		}
	}
}

func TestInvalidStringPrefixTokens(t *testing.T) {
	f := mustParse(t, []byte("x = q'hello'\n"))
	ts := f.Root.Stmts[0].Tokens
	if len(ts) != 4 || ts[2].Kind != Name || f.Text(ts[2]) != "q" || ts[3].Kind != String || f.Text(ts[3]) != "'hello'" {
		t.Fatalf("tokens=%+v", ts)
	}
}

func TestParenthesizedAndInvalidAssignmentTargets(t *testing.T) {
	for _, tc := range []struct {
		src       string
		malformed bool
	}{
		{"(name) = 1\n", false}, {"(name, 1) = values\n", true},
	} {
		f := mustParse(t, []byte(tc.src))
		if f.Malformed != tc.malformed {
			t.Errorf("%q: malformed=%t", tc.src, f.Malformed)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, src := range []string{"def f():\n    pass\n", "f\"{x:{width}}\"", "class C:\n    x = [\ndef after(): pass", "\xff\x00", "変数 = 1; é€ = 2; x\xff = 3", "Y = b\"\"\"bad\nZ = 2", "Y = f\"\"\"{x:\ndef f(): pass\n\"\"\"\ndef g(): pass"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		file := mustParse(t, []byte(src))
		end := 0
		for _, token := range file.Tokens {
			if token.Start() < end || token.End() < token.Start() || token.End() > len(src) {
				t.Fatalf("bad span %+v after %d", token, end)
			}
			end = token.End()
		}
	})
}

func TestTokenStorage(t *testing.T) {
	if size := unsafe.Sizeof(Token{}); size != 12 {
		t.Fatalf("Token size = %d, want 12", size)
	}
	if text := (&File{}).Text(Token{}); text != "" {
		t.Fatalf("zero token text = %q", text)
	}
}

func TestParseLimited(t *testing.T) {
	if file, err := new(Parser).parseLimited([]byte("x = 1"), 4); file != nil || !errors.Is(err, ErrTooLarge) || errors.Is(err, definition.ErrSyntax) {
		t.Fatalf("file=%v error=%v", file, err)
	}
	if file, err := new(Parser).parseLimited([]byte("x = 1"), 5); file == nil || err != nil {
		t.Fatalf("file=%v error=%v", file, err)
	}
}

func TestParserReuse(t *testing.T) {
	var p Parser
	large := strings.Repeat("# comment\nif ready:\n    A, *B = [1, 2]; C = (3,)\n", 24000) + "broken = ["
	file, err := p.Parse([]byte(large))
	if err != nil || !file.Malformed {
		t.Fatalf("large parse: malformed=%v, error=%v", file != nil && file.Malformed, err)
	}
	small := []byte("# comment\n@decorator\ndef f():\n    a, (b, *c) = [1, [2, 3]]; d = 4\n")
	got, err := p.Parse(small)
	want := mustParse(t, small)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reused parse differs from fresh parse: %v", err)
	}
}

func TestReleaseRetainsScratch(t *testing.T) {
	var p Parser
	src := []byte(strings.Repeat("x = 1\n", 6000))
	file, err := p.Parse(src)
	if err != nil || len(file.Root.Stmts) != 6000 {
		t.Fatalf("Parse: %v", err)
	}
	stack, tokens := cap(p.stmts.stack), cap(p.tokens)
	p.Release()
	if stack == 0 || cap(p.stmts.stack) != stack || tokens == 0 || cap(p.tokens) != tokens {
		t.Fatal("Release discarded reusable scratch")
	}
	if len(p.stmts.stack) != 0 || p.stmts.stack[:1][0].Tokens != nil {
		t.Fatal("Release kept stale statement references")
	}
	small := []byte("def f():\n    return 1\n")
	got, err := p.Parse(small)
	if err != nil || !reflect.DeepEqual(got, mustParse(t, small)) {
		t.Fatalf("parse after Release differs from fresh parse: %v", err)
	}
}

func TestParserReuseAfterPanic(t *testing.T) {
	var p Parser
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic from incomplete token stream")
			}
		}()
		state := parser{File: p.lex([]byte("x = 1\n")), Parser: &p}
		state.Tokens = state.Tokens[:len(state.Tokens)-1]
		state.block(false, 0)
	}()
	src := []byte("def f(): return 1\n")
	got, err := p.Parse(src)
	if err != nil || !reflect.DeepEqual(got, mustParse(t, src)) {
		t.Fatalf("parse after panic differs from fresh parse: %v", err)
	}
}

func TestCoalesceOperator(t *testing.T) {
	for _, src := range []string{"X = a ?? b ?? c", `f"{a ?? b}"`, `t"{a ?? b}"`} {
		f := mustParse(t, []byte(src))
		if f.Malformed {
			t.Errorf("%q: malformed", src)
		}
	}
	f := mustParse(t, []byte("X = a ?? b ?? c"))
	var ops []string
	for _, tok := range f.Tokens {
		if tok.Kind == Op {
			ops = append(ops, f.Text(tok))
		}
	}
	if !slices.Equal(ops, []string{"=", "??", "??"}) {
		t.Errorf("operators=%q", ops)
	}
	for _, src := range []string{"a ??= b", "X = a?.b", "X = a?[b]", "X = a ? b", "X = a ???b"} {
		if !mustParse(t, []byte(src)).Malformed {
			t.Errorf("%q: expected malformed", src)
		}
	}
}
