package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every apperror of the hub has a code of its own within its service: errors.Is tells apperrors
// apart by service and code, so two errors of one code are one error to it.
func TestErrorCodesAreUnique(t *testing.T) {
	t.Parallel()

	seen := map[string]string{}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "New" || !isIdent(sel.X, "apperror") {
				return true
			}

			service, code := literal(call.Args[0]), literal(call.Args[1])
			if code == "" {
				return true // a code the station sends, not one of the hub's
			}

			key := service + " " + code

			if where, dup := seen[key]; dup {
				assert.Failf(t, "a code used twice", "%s: %s and %s", key, where, path)
			}

			seen[key] = path

			return true
		})

		return nil
	})
	require.NoError(t, err)
	assert.NotEmpty(t, seen)
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func literal(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return ""
	}

	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}

	return s
}
