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
		checkMVCLayer(t, root, layer, allowed[layer])
	}
}

func checkMVCLayer(t *testing.T, root, layer string, allowed map[string]bool) {
	t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(root, layer), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checkMVCLayerImports(t, file, path, layer, allowed)
		if layerOwnsSQLChecks(layer, path) {
			checkMVCNoSQLCalls(t, file, path)
		}
	}
}

func checkMVCLayerImports(t *testing.T, file *ast.File, path, layer string, allowed map[string]bool) {
	t.Helper()
	for _, imp := range file.Imports {
		value, _ := strconv.Unquote(imp.Path.Value)
		checkMVCInternalDependency(t, value, path, allowed)
		if (layer == "model" || layer == "security") && (value == "database/sql" || value == "net/http") {
			t.Errorf("%s mixes domain/security with %s", path, value)
		}
	}
}

func checkMVCInternalDependency(t *testing.T, value, path string, allowed map[string]bool) {
	t.Helper()
	if allowed == nil || !strings.HasPrefix(value, "catalog-desk/internal/") {
		return
	}
	dep := strings.Split(strings.TrimPrefix(value, "catalog-desk/internal/"), "/")[0]
	if !allowed[dep] {
		t.Errorf("%s imports forbidden layer %s", path, dep)
	}
}

func layerOwnsSQLChecks(layer, path string) bool {
	return layer == "web" || (layer == "modules" && !strings.Contains(filepath.Base(path), "repository"))
}

func checkMVCNoSQLCalls(t *testing.T, file *ast.File, path string) {
	t.Helper()
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || isMVCURLQuery(selector) {
			return true
		}
		switch selector.Sel.Name {
		case "QueryContext", "QueryRowContext", "ExecContext", "QueryRow", "Query", "Exec":
			t.Errorf("SQL call outside repository in %s: %s", path, selector.Sel.Name)
		}
		return true
	})
}

func isMVCURLQuery(selector *ast.SelectorExpr) bool {
	if selector.Sel.Name != "Query" {
		return false
	}
	receiver, ok := selector.X.(*ast.SelectorExpr)
	return ok && receiver.Sel.Name == "URL"
}
