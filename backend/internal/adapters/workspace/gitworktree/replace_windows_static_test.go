package gitworktree

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestWindowsAtomicReplaceFileKeepsSyscallPointersAlive(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "replace_windows.go", nil, 0)
	if err != nil {
		t.Fatalf("parse replace_windows.go: %v", err)
	}

	var keepAliveCalls int
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "KeepAlive" {
			return true
		}
		ident, ok := selector.X.(*ast.Ident)
		if !ok || ident.Name != "runtime" {
			return true
		}
		keepAliveCalls++
		return true
	})

	if keepAliveCalls != 2 {
		t.Fatalf("expected two runtime.KeepAlive calls in replace_windows.go, got %d", keepAliveCalls)
	}
}
