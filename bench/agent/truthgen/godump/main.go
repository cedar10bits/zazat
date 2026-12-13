package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type def struct {
	File, Kind, Recv, Name, Type string
	Start, End                   int
	Body                         []string `json:",omitempty"`
}

func recvName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return "?"
		}
	}
}

func main() {
	uses := flag.String("uses", "", "emit function names using this identifier in the specified directory")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: godump [-uses NAME] ROOT")
	}
	root := filepath.Clean(flag.Arg(0))
	enc := json.NewEncoder(os.Stdout)
	fset := token.NewFileSet()
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if *uses != "" && p != root && info.IsDir() {
			return filepath.SkipDir
		}
		if info.IsDir() && strings.HasPrefix(info.Name(), ".") && p != root {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, ".go") || (*uses != "" && strings.HasSuffix(p, "_test.go")) {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		ln := func(pos token.Pos) int { return fset.Position(pos).Line }
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				x := def{File: rel, Kind: "func", Name: d.Name.Name, Start: ln(d.Pos()), End: ln(d.End())}
				if d.Recv != nil && len(d.Recv.List) > 0 {
					x.Kind, x.Recv = "method", recvName(d.Recv.List[0].Type)
				}
				if *uses != "" {
					if refersTo(d, *uses) {
						name := x.Name
						if x.Recv != "" {
							name = x.Recv + "." + name
						}
						fmt.Println(name)
					}
					continue
				}
				var stmts []string
				ast.Inspect(d, func(n ast.Node) bool {
					switch n.(type) {
					case *ast.SelectStmt:
						stmts = append(stmts, "select")
					case *ast.GoStmt:
						stmts = append(stmts, "go")
					}
					return true
				})
				x.Body = stmts
				enc.Encode(x)
			case *ast.GenDecl:
				if *uses != "" {
					continue
				}
				for _, s := range d.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok {
						continue
					}
					enc.Encode(def{File: rel, Kind: "type", Name: ts.Name.Name, Start: ln(ts.Pos()), End: ln(ts.End())})
					if st, ok := ts.Type.(*ast.StructType); ok {
						for _, fl := range st.Fields.List {
							typ := strings.TrimSpace(string(must(os.ReadFile(p))[fset.Position(fl.Type.Pos()).Offset:fset.Position(fl.Type.End()).Offset]))
							for _, n := range fl.Names {
								enc.Encode(def{File: rel, Kind: "field", Recv: ts.Name.Name, Name: n.Name, Type: typ, Start: ln(n.Pos()), End: ln(fl.End())})
							}
							if len(fl.Names) == 0 {
								enc.Encode(def{File: rel, Kind: "embed", Recv: ts.Name.Name, Name: typ, Type: typ, Start: ln(fl.Pos()), End: ln(fl.End())})
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func refersTo(decl *ast.FuncDecl, name string) bool {
	found := false
	ast.Inspect(decl, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok && id != decl.Name && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}
