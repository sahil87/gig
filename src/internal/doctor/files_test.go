package doctor

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLookupLoadersLeaveLinkProbesToDoctor(t *testing.T) {
	for _, pkg := range []string{"clis", "config", "hooks", "presets", "roles"} {
		t.Run(pkg, func(t *testing.T) {
			dir := filepath.Join("..", pkg)
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			positions := token.NewFileSet()
			for _, entry := range files {
				name := entry.Name()
				if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				file, err := parser.ParseFile(positions, filepath.Join(dir, name), nil, 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, decl := range file.Decls {
					// The repo search already used Lstat to locate the .git marker.
					if fn, ok := decl.(*ast.FuncDecl); ok && pkg == "presets" && fn.Name.Name == "gitTopLevel" {
						continue
					}
					for node := range ast.Preorder(decl) {
						selector, ok := node.(*ast.SelectorExpr)
						if !ok || selector.Sel.Name != "Lstat" {
							continue
						}
						if receiver, ok := selector.X.(*ast.Ident); ok && receiver.Name == "os" {
							t.Errorf("%s: os.Lstat in a lookup package adds a link probe outside doctor", positions.Position(selector.Pos()))
						}
					}
				}
			}
		})
	}
}
