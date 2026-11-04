package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Flat feature modules keep HTTP, business rules and persistence in separate files.
func TestFeatureModuleBoundaries(t *testing.T) {
	root := filepath.Join("..", "..", "internal", "modules")
	features, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range features {
		if !feature.IsDir() {
			continue
		}
		t.Run(
			feature.Name(),
			func(t *testing.T) { checkFeature(t, filepath.Join(root, feature.Name()), feature.Name()) },
		)
	}
}

func checkFeature(t *testing.T, root, feature string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		filename := filepath.Join(root, entry.Name())
		source, err := parser.ParseFile(token.NewFileSet(), filename, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		persistence := strings.Contains(entry.Name(), "repository")
		httpFile := strings.Contains(entry.Name(), "controller") || strings.HasSuffix(
			entry.Name(),
			"routes.go",
		) || entry.Name() == "dependencies.go" || (feature == "identity" && entry.Name() == "account_validation.go")
		crossImports := map[string]bool{}
		for _, imp := range source.Imports {
			value, _ := strconv.Unquote(imp.Path.Value)
			crossFeature := strings.HasPrefix(value, "catalog-desk/internal/modules/")
			allowedInventory := feature == "orders" && entry.Name() == "service.go" &&
				value == "catalog-desk/internal/modules/inventory"
			if value == "catalog-desk/internal/server" || value == "catalog-desk/internal/service" ||
				(crossFeature && !allowedInventory) {
				t.Errorf("forbidden feature dependency in %s: %s", filename, value)
			}
			if allowedInventory {
				name := "inventory"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				crossImports[name] = true
			}
			presentationMapping := feature == "catalog" && entry.Name() == "catalog_mapping.go" &&
				value == "catalog-desk/internal/web/shared"
			if !httpFile && !presentationMapping && (value == "net/http" || strings.HasPrefix(
				value,
				"catalog-desk/internal/web/",
			)) {
				t.Errorf("HTTP dependency outside controller/routes in %s", filename)
			}
		}
		ast.Inspect(
			source, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if ok {
					if qualifier, ok := selector.X.(*ast.Ident); ok && crossImports[qualifier.Name] &&
						selector.Sel.Name != "Transaction" {
						t.Errorf(
							"orders may only use inventory.Transaction; found %s in %s",
							selector.Sel.Name,
							filename,
						)
					}
				}
				return true
			},
		)
		ast.Inspect(
			source, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				// net/url's URL.Query() is not a database query.
				if selector.Sel.Name == "Query" {
					if receiver, ok := selector.X.(*ast.SelectorExpr); ok && receiver.Sel.Name == "URL" {
						return true
					}
				}
				switch selector.Sel.Name {
				case "QueryContext", "QueryRowContext", "ExecContext", "QueryRow", "Query", "Exec":
					if !persistence {
						t.Errorf("SQL outside a repository file in %s", filename)
					}
				}
				return true
			},
		)
	}
}
