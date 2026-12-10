package spectest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ValidateConfig runs while a reference is still unknown. An if that adds a
// diagnostic because the value is unknown fails every plan that uses one.
// Apply-time checks are allowed when the function returns first if allowUnknown
// is set and the value is unknown.
func TestValidateConfigDoesNotRejectUnknown(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "service")
	var hits []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name == nil || !checksPlan(fn.Name.Name) || hasUnknownEscape(fn.Body) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				ifs, ok := n.(*ast.IfStmt)
				if !ok || !positiveUnknown(ifs.Cond) || !addsDiag(ifs.Body) {
					return true
				}
				pos := fset.Position(ifs.Pos())
				hits = append(hits, fmt.Sprintf("%s:%d %s", filepath.ToSlash(path), pos.Line, fn.Name.Name))
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("validation rejects an unknown value, so a plan reference fails:\n%s", strings.Join(hits, "\n"))
	}
}

func checksPlan(name string) bool {
	return name == "ValidateConfig" || strings.HasPrefix(name, "validate") || strings.HasPrefix(name, "require")
}

func hasUnknownEscape(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || ifs.Body == nil || len(ifs.Body.List) != 1 {
			return true
		}
		if _, ok := ifs.Body.List[0].(*ast.ReturnStmt); !ok {
			return true
		}
		bin, ok := ifs.Cond.(*ast.BinaryExpr)
		if !ok || bin.Op != token.LAND {
			return true
		}
		if (isAllowUnknown(bin.X) && isUnknownCall(bin.Y)) || (isAllowUnknown(bin.Y) && isUnknownCall(bin.X)) {
			found = true
		}
		return true
	})
	return found
}

func isAllowUnknown(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "allowUnknown"
}

func isUnknownCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "IsUnknown"
}

func positiveUnknown(e ast.Expr) bool {
	switch n := e.(type) {
	case *ast.UnaryExpr:
		if n.Op == token.NOT {
			return false
		}
		return positiveUnknown(n.X)
	case *ast.BinaryExpr:
		return positiveUnknown(n.X) || positiveUnknown(n.Y)
	case *ast.ParenExpr:
		return positiveUnknown(n.X)
	case *ast.CallExpr:
		return isUnknownCall(n)
	default:
		return false
	}
}

func addsDiag(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if ok && (sel.Sel.Name == "AddError" || sel.Sel.Name == "AddAttributeError") {
			found = true
			return false
		}
		return true
	})
	return found
}
