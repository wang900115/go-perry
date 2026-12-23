// Reading and rewriting Go source code with go/token, go/parser, go/ast
// and go/format. Everything here is standard library: no go/types, no
// golang.org/x/tools.
//
// Run: go run .
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// src is parsed, never compiled or executed.
const src = `// Package demo is parsed, not compiled.
package demo

import "fmt"

// add returns a+b.
func add(a, b int) int { return a + b }

type calc struct{}

func (calc) add(x int) int { return x }

func main() {
	fmt.Println(add(1, 2))
	{
		fmt := struct{ Println func(...any) }{}
		fmt.Println("not the fmt package")
	}
}
`

func main() {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "demo.go", src, parser.ParseComments)
	if err != nil {
		panic(err)
	}

	topLevelDecls(fset, file)
	positions(fset, file)
	exprTree()
	countNodes(file)
	findPrintln(fset, file)
	commentsNeedAFlag()
	syntaxErrors()
	rewriteAndFormat(fset, file)
}

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

// 1. A *ast.File has a list of top-level declarations: GenDecl (import,
// const, type, var) and FuncDecl (functions and methods).
func topLevelDecls(fset *token.FileSet, file *ast.File) {
	section("1. top-level declarations")
	fmt.Println("package:", file.Name.Name)
	for _, decl := range file.Decls {
		pos := fset.Position(decl.Pos())
		switch d := decl.(type) {
		case *ast.GenDecl:
			fmt.Printf("%-8s GenDecl  %s\n", pos, d.Tok)
		case *ast.FuncDecl:
			kind := "func"
			if d.Recv != nil {
				kind = "method"
			}
			fmt.Printf("%-8s FuncDecl %s %s, %d params, doc=%q\n",
				pos, kind, d.Name.Name, d.Type.Params.NumFields(), strings.TrimSpace(d.Doc.Text()))
		}
	}
}

// 2. token.Pos is a compact int: file base + byte offset. Only the FileSet
// can turn it into file:line:column.
func positions(fset *token.FileSet, file *ast.File) {
	section("2. token.Pos vs token.Position")
	name := file.Name
	fmt.Printf("raw Pos of %q: %d\n", name.Name, name.Pos())
	fmt.Printf("Position:        %s\n", fset.Position(name.Pos()))
	tf := fset.File(name.Pos())
	fmt.Printf("file base=%d size=%d lines=%d\n", tf.Base(), tf.Size(), tf.LineCount())

	// A second file in the same FileSet starts after the first one.
	other, _ := parser.ParseFile(fset, "other.go", "package other\n", 0)
	fmt.Printf("raw Pos of %q: %d -> %s\n", other.Name.Name, other.Name.Pos(), fset.Position(other.Name.Pos()))

	// Pos 0 means "no position".
	fmt.Printf("token.NoPos valid=%v, Position=%q\n", token.NoPos.IsValid(), fset.Position(token.NoPos).String())
}

// 3. ParseExpr builds the tree for an expression. Operator precedence is
// in the tree shape, not in parentheses. Inspect calls f(nil) after the
// children of a node, which is how we track depth.
func exprTree() {
	section("3. expression tree (ast.Inspect)")
	for _, s := range []string{"a + b*2", "(a + b) * 2"} {
		expr, err := parser.ParseExpr(s)
		if err != nil {
			panic(err)
		}
		fmt.Println(s)
		depth := 0
		ast.Inspect(expr, func(n ast.Node) bool {
			if n == nil { // leaving a node
				depth--
				return false
			}
			fmt.Printf("%s%s\n", strings.Repeat("  ", depth+1), describe(n))
			depth++
			return true
		})
	}
}

func describe(n ast.Node) string {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		return fmt.Sprintf("BinaryExpr %s", x.Op)
	case *ast.Ident:
		return fmt.Sprintf("Ident %s", x.Name)
	case *ast.BasicLit:
		return fmt.Sprintf("BasicLit %s %s", x.Kind, x.Value)
	case *ast.ParenExpr:
		return "ParenExpr"
	}
	return reflect.TypeOf(n).Elem().Name()
}

// 4. Go 1.23 ast.Preorder is an iterator over every node.
func countNodes(file *ast.File) {
	section("4. counting nodes (ast.Preorder)")
	counts := map[string]int{}
	for n := range ast.Preorder(file) {
		counts[reflect.TypeOf(n).Elem().Name()]++
	}
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		if counts[k] >= 3 {
			fmt.Printf("%-13s %d\n", k, counts[k])
		}
	}
}

// 5. A tiny linter: find fmt.Println calls and the enclosing function.
// Go 1.25 ast.PreorderStack gives the stack of parent nodes.
// The AST is purely syntactic: it cannot tell that the second "fmt" is a
// local variable. That needs go/types.
func findPrintln(fset *token.FileSet, file *ast.File) {
	section("5. mini linter (ast.PreorderStack)")
	ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Println" {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "fmt" {
			return true
		}
		fn := "?"
		for _, p := range slices.Backward(stack) {
			if fd, ok := p.(*ast.FuncDecl); ok {
				fn = fd.Name.Name
				break
			}
		}
		fmt.Printf("%s: fmt.Println in func %s (depth %d, %d args)\n",
			fset.Position(call.Pos()), fn, len(stack), len(call.Args))
		return true
	})
	fmt.Println("-> line 17 is a false positive: that fmt is a local variable")
}

// 6. Without parser.ParseComments, comments are dropped: Doc is nil.
func commentsNeedAFlag() {
	section("6. comments need parser.ParseComments")
	for _, mode := range []parser.Mode{0, parser.ParseComments} {
		f, _ := parser.ParseFile(token.NewFileSet(), "demo.go", src, mode)
		fd := f.Decls[1].(*ast.FuncDecl)
		fmt.Printf("ParseComments=%-5v Doc==nil=%-5v len(file.Comments)=%d\n",
			mode&parser.ParseComments != 0, fd.Doc == nil, len(f.Comments))
	}
}

// 7. Syntax errors come back as scanner.ErrorList, together with a partial
// AST. By default only the first error per line is kept and parsing stops
// after more than 10 errors; parser.AllErrors reports all of them.
func syntaxErrors() {
	section("7. syntax errors (scanner.ErrorList)")
	bad := "package p\nfunc f() { a := [1, 2 }\nfunc g() { if {} }\nfunc h() {}\n"
	for _, mode := range []parser.Mode{0, parser.AllErrors} {
		f, err := parser.ParseFile(token.NewFileSet(), "bad.go", bad, mode)
		var list scanner.ErrorList
		if errors.As(err, &list) {
			fmt.Printf("AllErrors=%v: %d error(s)\n", mode == parser.AllErrors, len(list))
			for _, e := range list {
				fmt.Printf("  %s: %s\n", e.Pos, e.Msg)
			}
		}
		var names []string
		for _, d := range f.Decls {
			names = append(names, d.(*ast.FuncDecl).Name.Name)
		}
		fmt.Printf("  partial AST still has funcs %v\n", names)
	}
}

// 8. Rewrite: rename "add" to "sum" and print with go/format.
// Renaming by name alone also renames the unrelated method calc.add, and
// comments are not identifiers, so the doc comment still says "add".
func rewriteAndFormat(fset *token.FileSet, file *ast.File) {
	section("8. rewrite + go/format")
	renamed := 0
	for n := range ast.Preorder(file) {
		if id, ok := n.(*ast.Ident); ok && id.Name == "add" {
			id.Name = "sum"
			renamed++
		}
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		panic(err)
	}
	fmt.Printf("renamed %d identifiers (calc.add too; the doc comment is unchanged)\n", renamed)
	fmt.Print(buf.String())
}
