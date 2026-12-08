package pyparse

import (
	"slices"
	"testing"
)

func TestIdentifierTokens(t *testing.T) {
	for _, tt := range []struct {
		src   string
		kinds []Kind
		text  []string
	}{
		{"変数 é e\u0301 ℘ a·b a\u0E33", []Kind{Name, Name, Name, Name, Name, Name}, []string{"変数", "é", "e\u0301", "℘", "a·b", "a\u0E33"}},
		{"€ x€ \xff \u037A \u0E33", []Kind{Error, Name, Error, Error, Error, Error}, []string{"€", "x", "€", "\xff", "\u037A", "\u0E33"}},
	} {
		f := lex([]byte(tt.src))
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
			f := Parse([]byte("X = " + tt.src))
			v := f.Root.Stmts[0].Assignment.Value
			if f.Malformed || v.Kind != StringValue || v.Tokens[0].Interp != tt.interp {
				t.Fatalf("value=%+v malformed=%t", v, f.Malformed)
			}
		})
	}
}

func TestLayoutAndStatements(t *testing.T) {
	src := "if enabled:\n\t@one\n\t# inside\n\t@two\n\tasync def f[T = int](x=(\n\t    1,\n\t)):\n\f\t\tpass\n\t# owned by if\n# outside\nmatch x:\n    case 1: A = 1; B = 2\nlazy = 1\ntype: int\nmatch = 2\n"
	f := Parse([]byte(src))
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
	f := Parse([]byte("X = \\\r\n    1\rY = 2\n"))
	if f.Malformed || len(f.Root.Stmts) != 2 || f.Line(f.Root.Stmts[1].Start) != 2 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
}

func TestTrailingBackslash(t *testing.T) {
	for _, tail := range []string{"\\", "\\\n", "\\\r\n"} {
		if f := Parse([]byte("X = 1" + tail)); !f.Malformed {
			t.Errorf("no error for trailing %q", tail)
		}
	}
}

func TestInterpolationRecovery(t *testing.T) {
	for _, literal := range []string{`f"{x:abc"`, `t'{value:{width'`, `f"{x`, `f"{x:abc`} {
		t.Run(literal, func(t *testing.T) {
			line := "X = " + literal
			f := Parse([]byte(line + "\r\ndef after(): pass\n"))
			if !f.Malformed || len(f.Root.Stmts) != 2 || f.Text(f.Root.Stmts[1].Name) != "after" {
				t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
			}
			token := f.Root.Stmts[0].Tokens[2]
			if token.Kind != Error || token.End != len(line) {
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
		f := Parse([]byte("def broken(\n" + tt.head + "\n"))
		if !f.Malformed || len(f.Root.Stmts) != 1 || f.Root.Stmts[0].Kind != tt.kind || f.Text(f.Root.Stmts[0].Name) != "after" {
			t.Errorf("%s: root=%+v malformed=%t", tt.head, f.Root, f.Malformed)
		}
	}
}

func TestDedentToUnknownLevel(t *testing.T) {
	f := Parse([]byte("if outer:\n    if inner:\n        A = 1\n      B = 2\nC = 3\n"))
	if !f.Malformed || len(f.Root.Stmts) != 2 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
	stmts := f.Root.Stmts[0].Body.Stmts
	if len(stmts) != 2 || stmts[0].Kind != Compound || f.Text(stmts[1].Tokens[0]) != "B" {
		t.Fatalf("outer suite=%+v", stmts)
	}
}

func TestMixedTabSpaceIndent(t *testing.T) {
	f := Parse([]byte("class C:\n \tA = 1\n        B = 2\n\tC = 3\nD = 4\n"))
	if f.Malformed || len(f.Root.Stmts) != 2 || len(f.Root.Stmts[0].Body.Stmts) != 3 {
		t.Fatalf("root=%+v malformed=%t", f.Root, f.Malformed)
	}
}

func TestTypeAliasOnSharedLine(t *testing.T) {
	f := Parse([]byte("if enabled: x = 1; type Alias[T = int] = T; y = 2\n"))
	body := f.Root.Stmts[0].Body
	if f.Malformed || len(body.Stmts) != 3 || body.Stmts[1].Kind != TypeAlias || f.Text(body.Stmts[1].Name) != "Alias" {
		t.Fatalf("body=%+v malformed=%t", body, f.Malformed)
	}
}

func FuzzParse(f *testing.F) {
	for _, src := range []string{"def f():\n    pass\n", "f\"{x:{width}}\"", "class C:\n    x = [\ndef after(): pass", "\xff\x00", "変数 = 1; é€ = 2; x\xff = 3", "Y = b\"\"\"bad\nZ = 2", "Y = f\"\"\"{x:\ndef f(): pass\n\"\"\"\ndef g(): pass"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		file := Parse([]byte(src))
		end := 0
		for _, token := range file.Tokens {
			if token.Start < end || token.End < token.Start || token.End > len(src) {
				t.Fatalf("bad span %+v after %d", token, end)
			}
			end = token.End
		}
	})
}
