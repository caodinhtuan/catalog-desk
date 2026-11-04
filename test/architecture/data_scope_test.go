package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestProductionCodeCannotUseTrustedFixtureScope(t *testing.T) {
	err := filepath.WalkDir(
		filepath.Join("..", "..", "internal"), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || filepath.Ext(path) != ".go" {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(
				file, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					selector, ok := call.Fun.(*ast.SelectorExpr)
					if ok && selector.Sel.Name == "SystemContext" {
						t.Errorf("trusted fixture scope in production: %s", path)
					}
					return true
				},
			)
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
}
