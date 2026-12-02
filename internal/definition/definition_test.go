package definition

import "testing"

func TestParseKind(t *testing.T) {
	for _, k := range Kinds {
		got, err := ParseKind(string(k))
		if err != nil || got != k {
			t.Errorf("ParseKind(%q) = %q, %v", k, got, err)
		}
	}
	if len(Kinds) != 7 {
		t.Errorf("len(Kinds) = %d, want 7", len(Kinds))
	}
	if _, err := ParseKind("class"); err == nil {
		t.Error("ParseKind(class) succeeded")
	}
}

func TestQualifiedName(t *testing.T) {
	if got := (Definition{Name: "F"}).QualifiedName(); got != "F" {
		t.Errorf("got %q", got)
	}
	if got := (Definition{Name: "M", Container: "Outer.Inner"}).QualifiedName(); got != "Outer.Inner.M" {
		t.Errorf("got %q", got)
	}
}
