package app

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

const module = "github.com/lin-snow/ech0"

func TestMain(m *testing.M) {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("go.mod not found")
		}
		dir = parent
	}
	if err := os.Chdir(dir); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestWireTypesStayAtTheEdge(t *testing.T) {
	wire := module + "/proto/gen/ech0/api/v1"
	for _, rel := range goFiles(t) {
		if !imports(rel)[wire] {
			continue
		}
		if !edgeFileAllowed(rel) {
			t.Errorf("%s imports %s; wire types belong to the transport edge", rel, wire)
		}
	}
}

func edgeFileAllowed(rel string) bool {
	switch {
	case strings.HasPrefix(rel, "internal/server/"),
		strings.HasPrefix(rel, "internal/pagination/cursor/"):
		return true
	}
	if !strings.HasPrefix(rel, "internal/features/") {
		return false
	}
	base := filepath.Base(rel)
	// handler.go holds the proto server embedding; converter.go and controller*.go hold
	// the request/response projections. Service files never see wire types.
	return base == "handler.go" || base == "converter.go" || strings.HasPrefix(base, "controller")
}

// layerDirs are the internal/ entries that are layers rather than mechanisms.
// Everything else at internal/<p> is a mechanism and must stay below the
// features and the storage edge.
var layerDirs = map[string]bool{
	"app":        true,
	"db":         true,
	"features":   true,
	"entity":     true,
	"repository": true,
	"server":     true,
}

func TestMechanismsStayUnderFeatures(t *testing.T) {
	for _, rel := range goFiles(t) {
		rest, ok := strings.CutPrefix(rel, "internal/")
		if !ok {
			continue
		}
		top, _, _ := strings.Cut(rest, "/")
		if layerDirs[top] {
			continue
		}
		for imp := range imports(rel) {
			if strings.HasPrefix(imp, module+"/internal/features") || strings.HasPrefix(imp, module+"/internal/repository") {
				t.Errorf("%s must not import %s: features and storage depend on mechanisms, not the reverse", rel, imp)
			}
		}
	}
}

// TestMiddlewareStaysInServer keeps handler composition inside the transport
// layer: mechanisms parse requests, they never wrap handlers.
func TestMiddlewareStaysInServer(t *testing.T) {
	for _, rel := range goFiles(t) {
		if strings.HasPrefix(rel, "internal/server/") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), rel, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if signatureWrapsHandler(d.Type) {
					t.Errorf("%s: %s wraps an HTTP handler; middleware belongs to internal/server/middleware", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == "Middleware" {
						t.Errorf("%s: declares a Middleware type; only internal/server/middleware may", rel)
					}
				}
			}
		}
	}
}

func signatureWrapsHandler(sig *ast.FuncType) bool {
	return mentionsHandler(sig.Params) || mentionsHandler(sig.Results)
}

func mentionsHandler(fields *ast.FieldList) bool {
	if fields == nil {
		return false
	}
	for _, field := range fields.List {
		switch typ := field.Type.(type) {
		case *ast.Ident:
			if typ.Name == "Middleware" {
				return true
			}
		case *ast.SelectorExpr:
			if pkg, ok := typ.X.(*ast.Ident); ok && pkg.Name == "http" && typ.Sel.Name == "Handler" {
				return true
			}
		}
	}
	return false
}

func TestEntityStaysDependencyFree(t *testing.T) {
	for _, rel := range goFiles(t) {
		if !strings.HasPrefix(rel, "internal/entity/") {
			continue
		}
		for imp := range imports(rel) {
			if strings.HasPrefix(imp, module+"/internal/") {
				t.Errorf("%s imports %s; the entity package depends only on the standard library and pkg", rel, imp)
			}
		}
	}
}

func TestFeaturesStayIndependent(t *testing.T) {
	for _, rel := range goFiles(t) {
		if !strings.HasPrefix(rel, "internal/features/") {
			continue
		}
		owner := featureOf(rel)
		for imp := range imports(rel) {
			if strings.HasPrefix(imp, module+"/internal/features/") && featureOfImport(imp) != owner {
				t.Errorf("%s imports sibling feature %s; share a port or move the shared piece down", rel, imp)
			}
			if strings.HasPrefix(imp, module+"/internal/server") || strings.HasPrefix(imp, module+"/internal/app") {
				t.Errorf("%s imports %s; features never reach up into assembly or protocol adapters", rel, imp)
			}
		}
	}
}

func TestFeatureShape(t *testing.T) {
	entries, err := os.ReadDir("internal/features")
	if err != nil {
		t.Fatalf("features: %v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join("internal/features", e.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		hasUseCase := false
		for _, f := range files {
			switch f.Name() {
			case "service.go", "controller.go":
				hasUseCase = true
			}
		}
		if !hasUseCase {
			t.Errorf("%s has no service.go or controller.go; a feature without either is a library pretending to be one", dir)
		}
	}
}

func TestFeaturesDoNotImportRepository(t *testing.T) {
	for _, rel := range goFiles(t) {
		if !strings.HasPrefix(rel, "internal/features/") {
			continue
		}
		for imp := range imports(rel) {
			if imp == module+"/internal/repository" {
				t.Errorf("%s imports the repository adapter; depend on the feature's own store contract", rel)
			}
		}
	}
}

func featureOf(rel string) string {
	rest, ok := strings.CutPrefix(rel, "internal/features/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

func featureOfImport(imp string) string {
	rest := strings.TrimPrefix(imp, module+"/internal/features/")
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// goFiles lists non-test Go files under internal/, module-relative.
func goFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch path {
			case ".", "proto", "web", "data", "build", "resources", "scripts", "node_modules", "vendor":
				if path != "." {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, "./"))
		if strings.HasPrefix(rel, "internal/") {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return files
}

// imports parses one file and returns its import path set.
func imports(rel string) map[string]bool {
	file, err := parser.ParseFile(token.NewFileSet(), rel, nil, parser.ImportsOnly)
	if err != nil {
		return nil
	}
	set := make(map[string]bool, len(file.Imports))
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		set[path] = true
	}
	return set
}
