package proxyserver

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProxyServerPureForwardingImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read proxyserver dir: %v", err)
	}
	allowed := map[string]bool{
		"bytes":         true,
		"context":       true,
		"encoding/json": true,
		"errors":        true,
		"fmt":           true,
		"io":            true,
		"mime":          true,
		"net":           true,
		"net/http":      true,
		"strings":       true,
		"time":          true,
		"github.com/xhd2015/browser-agent/browseragent/core": true,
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
			if !allowed[p] {
				t.Errorf("%s: forbidden import %q for pure proxyserver", name, p)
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
						if call, ok := n.(*ast.CallExpr); ok {
							sel, ok := call.Fun.(*ast.SelectorExpr)
							if ok {
								if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "time" {
									switch sel.Sel.Name {
									case "Now", "Since", "Until", "Sleep", "After", "AfterFunc", "NewTimer", "NewTicker":
										t.Errorf("%s: forbidden time side-effect call %s", name, sel.Sel.Name)
									}
								}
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
							if call, ok := n.(*ast.CallExpr); ok && !isTypeConversion(call) {
								t.Errorf("%s: forbidden call in package-level var initializer", name)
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
