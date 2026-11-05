package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep persistence and HTTP concerns from leaking back into models and services.
func TestMVCLayerBoundaries(t *testing.T) {
	root := filepath.Join("..", "..", "internal")
	allowed := map[string]map[string]bool{
		"config": {}, "logger": {"config": true}, "database": {"config": true},
		"server":        {"config": true, "web": true, "modules": true, "authorization": true, "cache": true},
		"authorization": {"config": true, "model": true, "repository": true},
		"model":         {}, "security": {},
		"cache":      {"config": true},
		"repository": {"model": true, "security": true, "cache": true},
		"modules":    {"cache": true, "model": true, "repository": true, "security": true, "i18n": true, "web": true, "modules": true},
	}
	for _, layer := range []string{
		"config",
		"database",
		"logger",
		"server",
		"authorization",
		"cache",
		"model",
		"security",
		"repository",
		"modules",
		"web",
	} {
		var files []string
		err := filepath.WalkDir(
			filepath.Join(root, layer), func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !entry.IsDir() && strings.HasSuffix(path, ".go") {
					files = append(files, path)
				}
				return nil
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range files {
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range file.Imports {
				value, _ := strconv.Unquote(imp.Path.Value)
				if deps, check := allowed[layer]; check && strings.HasPrefix(value, "catalog-desk/internal/") {
					dep := strings.Split(strings.TrimPrefix(value, "catalog-desk/internal/"), "/")[0]
					if !deps[dep] {
						t.Errorf("%s imports forbidden layer %s", path, dep)
					}
				}
				if (layer == "model" || layer == "security") && (value == "database/sql" || value == "net/http") {
					t.Errorf("%s mixes domain/security with %s", path, value)
				}
			}
			if layer == "web" || (layer == "modules" && !strings.Contains(filepath.Base(path), "repository")) {
				ast.Inspect(
					file, func(n ast.Node) bool {
						call, ok := n.(*ast.CallExpr)
						if !ok {
							return true
						}
						sel, ok := call.Fun.(*ast.SelectorExpr)
						if !ok {
							return true
						}
						// URL.Query parses HTTP query parameters, not database rows.
						if sel.Sel.Name == "Query" {
							if receiver, ok := sel.X.(*ast.SelectorExpr); ok && receiver.Sel.Name == "URL" {
								return true
							}
						}
						switch sel.Sel.Name {
						case "QueryContext", "QueryRowContext", "ExecContext", "QueryRow", "Query", "Exec":
							t.Errorf("SQL call outside repository in %s: %s", path, sel.Sel.Name)
						}
						return true
					},
				)
			}
		}
	}
}
