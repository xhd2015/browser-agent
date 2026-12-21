package local

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocalNoInitOrPackageLevelSideEffects permits side-effect imports (local is
// where side effects live) but forbids init functions and function calls in
// package-level variable initializers.
func TestLocalNoInitOrPackageLevelSideEffects(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read local dir: %v", err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(".", name)
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.Name == "init" {
					t.Errorf("%s: forbidden init function", name)
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, v := range vs.Values {
						ast.Inspect(v, func(n ast.Node) bool {
							if call, ok := n.(*ast.CallExpr); ok {
								if isTypeConversion(call) {
									return true
								}
								t.Errorf("%s: forbidden function call in package-level var initializer", name)
							}
							if _, ok := n.(*ast.FuncLit); ok {
								t.Errorf("%s: forbidden func literal in package-level var initializer", name)
							}
							return true
						})
					}
				}
			}
		}
	}
}

func isTypeConversion(call *ast.CallExpr) bool {
	switch call.Fun.(type) {
	case *ast.ParenExpr, *ast.StarExpr:
		return true
	}
	return false
}
