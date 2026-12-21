package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorePackageIsPure enforces the core purity contract statically:
// no forbidden side-effect imports, no init(), no goroutines, no time-reading
// calls, and no function calls in package-level variable initializers.
func TestCorePackageIsPure(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read core dir: %v", err)
	}
	allowedImports := map[string]bool{
		"context":       true,
		"encoding/json": true,
		"errors":        true,
		"fmt":           true,
		"net/url":       true,
		"path/filepath": true,
		"regexp":        true,
		"sort":          true,
		"strconv":       true,
		"strings":       true,
		"time":          true,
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
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if !allowedImports[p] {
				t.Errorf("%s: forbidden import %q (core must not perform ambient side effects)", name, p)
			}
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.Name == "init" {
					t.Errorf("%s: forbidden init function", name)
				}
				if d.Body != nil {
					ast.Inspect(d.Body, func(n ast.Node) bool {
						switch x := n.(type) {
						case *ast.GoStmt:
							t.Errorf("%s: forbidden goroutine launch", name)
						case *ast.CallExpr:
							if bannedCall(x) {
								t.Errorf("%s: forbidden side-effect call", name)
							}
						}
						return true
					})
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
							if _, ok := n.(*ast.CallExpr); ok {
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

func bannedCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if ident.Name == "time" {
		switch sel.Sel.Name {
		case "Now", "Since", "Until", "Sleep", "After", "AfterFunc", "NewTimer", "NewTicker", "Tick":
			return true
		}
	}
	if ident.Name == "filepath" {
		switch sel.Sel.Name {
		case "Abs", "Walk", "WalkDir", "Glob", "EvalSymlinks":
			return true
		}
	}
	return false
}
