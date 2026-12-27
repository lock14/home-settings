package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

type narrowTarget struct {
	maxConst string
	hexLit   string
	decLit   string
}

var narrowCastTargets = map[string]narrowTarget{
	"uint8":  {maxConst: "MaxUint8", hexLit: "0xff", decLit: "255"},
	"uint16": {maxConst: "MaxUint16", hexLit: "0xffff", decLit: "65535"},
	"uint32": {maxConst: "MaxUint32", hexLit: "0xffffffff", decLit: "4294967295"},
	"int8":   {maxConst: "MaxInt8", hexLit: "0x7f", decLit: "127"},
	"int16":  {maxConst: "MaxInt16", hexLit: "0x7fff", decLit: "32767"},
	"int32":  {maxConst: "MaxInt32", hexLit: "0x7fffffff", decLit: "2147483647"},
}

func isSafeNarrowCall(expr ast.Expr) bool {
	ce, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	if id, ok := ce.Fun.(*ast.Ident); ok {
		if _, narrow := narrowCastTargets[id.Name]; narrow || id.Name == "byte" {
			return true
		}
	}
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Sizeof", "Uint16", "Uint32":
		return true
	}
	return false
}

func isUpperBoundLit(expr ast.Expr, target narrowTarget) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	val := strings.ToLower(strings.ReplaceAll(lit.Value, "_", ""))
	return val == target.hexLit || val == target.decLit
}

func hasUpperBoundGuard(body *ast.BlockStmt, target narrowTarget) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch node := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := node.X.(*ast.Ident); ok && id.Name == "math" && node.Sel.Name == target.maxConst {
				found = true
				return false
			}
		case *ast.BinaryExpr:
			if node.Op == token.LEQ || node.Op == token.LSS || node.Op == token.GTR || node.Op == token.GEQ {
				if isUpperBoundLit(node.Y, target) || isUpperBoundLit(node.X, target) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

func isByteSliceType(expr ast.Expr) bool {
	at, ok := expr.(*ast.ArrayType)
	if !ok || at.Len != nil {
		return false
	}
	id, ok := at.Elt.(*ast.Ident)
	return ok && id.Name == "byte"
}

func collectSafeVars(ft *ast.FuncType, body *ast.BlockStmt) map[string]bool {
	safe := map[string]bool{}
	byteSlices := map[string]bool{}
	if ft != nil && ft.Params != nil {
		for _, field := range ft.Params.List {
			if id, ok := field.Type.(*ast.Ident); ok {
				if _, narrow := narrowCastTargets[id.Name]; narrow || id.Name == "byte" || id.Name == "uintptr" {
					for _, name := range field.Names {
						safe[name.Name] = true
					}
				}
			} else if isByteSliceType(field.Type) {
				for _, name := range field.Names {
					byteSlices[name.Name] = true
				}
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok && isByteSliceType(vs.Type) {
			for _, name := range vs.Names {
				byteSlices[name.Name] = true
			}
		}
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) == 0 || len(as.Rhs) == 0 {
			return true
		}
		if id, ok := as.Lhs[0].(*ast.Ident); ok {
			rhs := as.Rhs[0]
			if isSafeNarrowCall(rhs) {
				safe[id.Name] = true
			} else if idx, ok := rhs.(*ast.IndexExpr); ok {
				if sliceID, ok := idx.X.(*ast.Ident); ok && byteSlices[sliceID.Name] {
					safe[id.Name] = true
				}
			}
		}
		return true
	})
	return safe
}

func checkFuncBodyNarrowing(
	fset *token.FileSet,
	ft *ast.FuncType,
	body *ast.BlockStmt,
	relPath string,
) []string {
	if body == nil {
		return nil
	}
	safeVars := collectSafeVars(ft, body)
	var findings []string
	ast.Inspect(body, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok || len(ce.Args) != 1 {
			return true
		}
		id, ok := ce.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		target, isNarrow := narrowCastTargets[id.Name]
		if !isNarrow {
			return true
		}
		arg := ce.Args[0]
		if _, isLit := arg.(*ast.BasicLit); isLit {
			return true
		}
		if _, isIdx := arg.(*ast.IndexExpr); isIdx {
			return true
		}
		if isSafeNarrowCall(arg) {
			return true
		}
		if varID, ok := arg.(*ast.Ident); ok && safeVars[varID.Name] {
			return true
		}
		if hasUpperBoundGuard(body, target) {
			return true
		}
		pos := fset.Position(ce.Pos())
		findings = append(findings, fmt.Sprintf(
			"%s:%d: unguarded integer narrowing cast to %s without upper-bound guard",
			relPath, pos.Line, id.Name,
		))
		return true
	})
	return findings
}

func findUnguardedIntNarrowing(fset *token.FileSet, file *ast.File, relPath string) []string {
	var findings []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			findings = append(findings, checkFuncBodyNarrowing(fset, fn.Type, fn.Body, relPath)...)
		case *ast.FuncLit:
			findings = append(findings, checkFuncBodyNarrowing(fset, fn.Type, fn.Body, relPath)...)
		}
		return true
	})
	return findings
}

func TestNoUnguardedIntNarrowing(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	fset := token.NewFileSet()
	var findings []string
	for _, root := range []string{"cmd", "internal"} {
		walkErr := filepath.WalkDir(filepath.Join(repoRoot, root), func(path string, d fs.DirEntry, werr error) error {
			if werr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return werr
			}
			f, perr := parser.ParseFile(fset, path, nil, 0)
			if perr != nil {
				return perr
			}
			rel, _ := filepath.Rel(repoRoot, path)
			findings = append(findings, findUnguardedIntNarrowing(fset, f, filepath.ToSlash(rel))...)
			return nil
		})
		if walkErr != nil {
			t.Fatalf("walk %s: %v", root, walkErr)
		}
	}
	if len(findings) > 0 {
		t.Fatalf("found unguarded integer narrowing casts:\n%s", strings.Join(findings, "\n"))
	}
}

func TestSecurityASTDetectsUnguardedIntNarrowing(t *testing.T) {
	fset := token.NewFileSet()
	cases := []struct {
		name      string
		src       string
		wantCount int
	}{
		{
			name: "unguarded pid cast with lower bound only",
			src: `package sample
func f(pid int) uint32 {
	if pid <= 0 {
		return 0
	}
	return uint32(pid)
}`,
			wantCount: 1,
		},
		{
			name: "unrelated lower bound literal does not mask uint32",
			src: `package sample
func encodeLen(n int) uint32 {
	if n <= 0xFFFF {
		return 0
	}
	return uint32(n)
}`,
			wantCount: 1,
		},
		{
			name: "guarded with math.MaxUint32",
			src: `package sample
import "math"
func f(pid int) uint32 {
	if pid <= 0 || uint64(pid) > math.MaxUint32 {
		return 0
	}
	return uint32(pid)
}`,
			wantCount: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parser.ParseFile(fset, tc.name+".go", tc.src, 0)
			if err != nil {
				t.Fatalf("parse source: %v", err)
			}
			got := findUnguardedIntNarrowing(fset, parsed, tc.name+".go")
			if len(got) != tc.wantCount {
				t.Fatalf("got %d findings (%v), want %d", len(got), got, tc.wantCount)
			}
		})
	}
}
