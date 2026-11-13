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
		checkFeatureSource(t, source, filename, feature, entry.Name())
	}
}

func checkFeatureSource(t *testing.T, source *ast.File, filename, feature, name string) {
	t.Helper()
	crossImports := checkFeatureImports(t, source, filename, feature, name)
	checkInventoryTransactions(t, source, filename, crossImports)
	checkFeatureSQLBoundary(t, source, filename, strings.Contains(name, "repository"))
}

func checkFeatureImports(t *testing.T, source *ast.File, filename, feature, name string) map[string]bool {
	t.Helper()
	httpFile := isFeatureHTTPFile(feature, name)
	crossImports := map[string]bool{}
	for _, imp := range source.Imports {
		value, _ := strconv.Unquote(imp.Path.Value)
		allowedInventory := feature == "orders" && name == "service.go" && value == "catalog-desk/internal/modules/inventory"
		if isForbiddenFeatureImport(value, allowedInventory) {
			t.Errorf("forbidden feature dependency in %s: %s", filename, value)
		}
		if allowedInventory {
			alias := "inventory"
			if imp.Name != nil {
				alias = imp.Name.Name
			}
			crossImports[alias] = true
		}
		if isForbiddenFeatureHTTPImport(value, feature, name, httpFile) {
			t.Errorf("HTTP dependency outside controller/routes in %s", filename)
		}
	}
	return crossImports
}

func isFeatureHTTPFile(feature, name string) bool {
	return strings.Contains(name, "controller") || strings.HasSuffix(name, "routes.go") || name == "dependencies.go" ||
		(feature == "identity" && name == "account_validation.go")
}

func isForbiddenFeatureImport(value string, allowedInventory bool) bool {
	return value == "catalog-desk/internal/server" || value == "catalog-desk/internal/service" ||
		(strings.HasPrefix(value, "catalog-desk/internal/modules/") && !allowedInventory)
}

func isForbiddenFeatureHTTPImport(value, feature, name string, httpFile bool) bool {
	presentationMapping := feature == "catalog" && name == "catalog_mapping.go" && value == "catalog-desk/internal/web/shared"
	return !httpFile && !presentationMapping &&
		(value == "net/http" || strings.HasPrefix(value, "catalog-desk/internal/web/"))
}

func checkInventoryTransactions(t *testing.T, source *ast.File, filename string, imports map[string]bool) {
	t.Helper()
	ast.Inspect(source, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		qualifier, ok := selector.X.(*ast.Ident)
		if ok && imports[qualifier.Name] && selector.Sel.Name != "Transaction" {
			t.Errorf("orders may only use inventory.Transaction; found %s in %s", selector.Sel.Name, filename)
		}
		return true
	})
}

func checkFeatureSQLBoundary(t *testing.T, source *ast.File, filename string, persistence bool) {
	t.Helper()
	ast.Inspect(source, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || isURLQuery(selector) {
			return true
		}
		switch selector.Sel.Name {
		case "QueryContext", "QueryRowContext", "ExecContext", "QueryRow", "Query", "Exec":
			if !persistence {
				t.Errorf("SQL outside a repository file in %s", filename)
			}
		}
		return true
	})
}

func isURLQuery(selector *ast.SelectorExpr) bool {
	if selector.Sel.Name != "Query" {
		return false
	}
	receiver, ok := selector.X.(*ast.SelectorExpr)
	return ok && receiver.Sel.Name == "URL"
}
