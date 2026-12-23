# go/ast: Reading and Rewriting Go Source Code

> Go version used: `go1.27.5` (module declares `go 1.26.3`). `go/token`, `go/parser`, `go/ast` and `go/format` exist since Go 1.0/1.1. `ast.Preorder` and `slices.Backward` are Go 1.23, `ast.PreorderStack` is Go 1.25. Everything runs on Windows with `go run .`; no external modules.

## Why learn this

- **Linters and vet-like checks**: `go vet`, `staticcheck`, `golangci-lint` analyzers all start from an AST.
- **Code generators**: `stringer`, `mockgen`, `sqlc`-style tools read your type and function declarations and generate code.
- **Refactoring tools**: `gofmt -r`, `gopls` rename, codemods that rewrite every call site.
- **Reading code as data**: list all exported functions, find every `TODO`, extract struct tags, build docs.

The previous topic `text_tabwriter` is what `go/printer` uses to align struct fields; this topic is the input side of that same toolchain.

Docs: https://pkg.go.dev/go/ast · https://pkg.go.dev/go/parser · https://pkg.go.dev/go/token · https://pkg.go.dev/go/format · https://pkg.go.dev/go/scanner · Spec (grammar the AST follows): https://go.dev/ref/spec

## Core concepts

### 1. The four packages

| Package | Role |
| --- | --- |
| `go/token` | Token kinds (`token.ADD`, `token.FUNC`...) and positions (`Pos`, `Position`, `FileSet`) |
| `go/scanner` | Source bytes -> tokens; its `ErrorList` is also the parser's error type |
| `go/parser` | Tokens -> `*ast.File` / `ast.Expr` |
| `go/ast` | Node types and traversal (`Inspect`, `Preorder`, `PreorderStack`, `Walk`) |
| `go/format` | AST -> gofmt-formatted source (`format.Node`, `format.Source`) |

```go
fset := token.NewFileSet()
file, err := parser.ParseFile(fset, "demo.go", src, parser.ParseComments)
```

`src` may be a `string`, `[]byte` or `io.Reader`; if it is `nil`, the file named by the second argument is read from disk.

### 2. `token.Pos` is an integer, `FileSet` gives it meaning

Every node has `Pos()` and `End()`, returning a `token.Pos`. A `Pos` is a single `int`: the file's **base** in the `FileSet` plus the byte offset. The first file gets base 1; the next file starts after the end of the previous one. So you always need the same `FileSet` to turn a `Pos` into `file:line:column` (`fset.Position(pos)`). `token.NoPos` (0) means "unknown" and prints as `-`.

Keeping positions as ints makes the AST small: there is one line table per file, not a line/column pair per node.

### 3. Node families

- `ast.Expr`: `Ident`, `BasicLit`, `BinaryExpr`, `CallExpr`, `SelectorExpr` (`fmt.Println`), `CompositeLit`, `FuncLit`...
- `ast.Stmt`: `AssignStmt`, `IfStmt`, `ForStmt`, `RangeStmt`, `ReturnStmt`, `BlockStmt`...
- `ast.Decl`: `FuncDecl` (functions and methods, `Recv != nil` for methods) and `GenDecl` (`import`, `const`, `type`, `var`, with `Specs`).
- `*ast.File`: `Name`, `Decls`, `Imports`, `Comments`.

Precedence is encoded in the shape of the tree: `a + b*2` is `BinaryExpr{+, a, BinaryExpr{*, b, 2}}`. Parentheses are kept as `ParenExpr` so the source can be printed back.

### 4. Traversal

| Function | Notes |
| --- | --- |
| `ast.Inspect(n, f)` | Depth first; return `false` to skip children. After the children it calls `f(nil)`, which you can use to pop a depth/stack counter. |
| `ast.Preorder(n)` (1.23) | `iter.Seq[ast.Node]`: `for n := range ast.Preorder(file)`. No pruning (but you can `break`). |
| `ast.PreorderStack(n, stack, f)` (1.25) | Like `Inspect`, plus the stack of enclosing nodes; no `f(nil)` call. Ideal for "which function am I in?". |
| `ast.Walk(v, n)` | The original `Visitor` interface API. |

### 5. Comments are opt-in

Without `parser.ParseComments`, comments are not stored at all: `FuncDecl.Doc` is `nil` and `file.Comments` is empty. Comments are kept in `file.Comments` and attached as `Doc`/`Comment` fields only by position, which is why moving nodes around can leave comments in odd places (`ast.CommentMap` helps with that).

### 6. Errors and partial ASTs

`ParseFile` returns **both** a (partial) AST and an error. The error is a `scanner.ErrorList` (sorted list of `*scanner.Error` with `Pos` and `Msg`). Without `parser.AllErrors`, the parser drops further errors on the same line as the previous one and bails out after more than 10 errors (see `(*parser).error` in `src/go/parser/parser.go`).

### 7. Syntax only, no types

The parser does not know what an identifier refers to. `fmt.Println` where `fmt` is a local variable is the same `SelectorExpr` as a call into the `fmt` package. Renaming every `Ident` called `add` also renames an unrelated method `calc.add`. For meaning (which object, which type) use `go/types`, or `golang.org/x/tools/go/packages` + `go/analysis` for real tools. `ast.Object` / `Ident.Obj` is deprecated; pass `parser.SkipObjectResolution` if you do not use it.

## Full example (`go_ast/main.go`)

```go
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
```

## Expected output

Run with `go1.27.5` (`go run .`); output is deterministic.

```text

== 1. top-level declarations ==
package: demo
demo.go:4:1 GenDecl  import
demo.go:7:1 FuncDecl func add, 2 params, doc="add returns a+b."
demo.go:9:1 GenDecl  type
demo.go:11:1 FuncDecl method add, 1 params, doc=""
demo.go:13:1 FuncDecl func main, 0 params, doc=""

== 2. token.Pos vs token.Position ==
raw Pos of "demo": 50
Position:        demo.go:2:9
file base=1 size=316 lines=19
raw Pos of "other": 326 -> other.go:1:9
token.NoPos valid=false, Position="-"

== 3. expression tree (ast.Inspect) ==
a + b*2
  BinaryExpr +
    Ident a
    BinaryExpr *
      Ident b
      BasicLit INT 2
(a + b) * 2
  BinaryExpr *
    ParenExpr
      BinaryExpr +
        Ident a
        Ident b
    BasicLit INT 2

== 4. counting nodes (ast.Preorder) ==
BasicLit      4
BlockStmt     4
CallExpr      3
Field         7
FieldList     9
FuncDecl      3
FuncType      4
Ident         24

== 5. mini linter (ast.PreorderStack) ==
demo.go:14:2: fmt.Println in func main (depth 4, 1 args)
demo.go:17:3: fmt.Println in func main (depth 5, 1 args)
-> line 17 is a false positive: that fmt is a local variable

== 6. comments need parser.ParseComments ==
ParseComments=false Doc==nil=true  len(file.Comments)=0
ParseComments=true  Doc==nil=false len(file.Comments)=2

== 7. syntax errors (scanner.ErrorList) ==
AllErrors=false: 2 error(s)
  bad.go:2:19: unexpected comma; expecting ]
  bad.go:3:15: missing condition in if statement
  partial AST still has funcs [f g h]
AllErrors=true: 4 error(s)
  bad.go:2:19: unexpected comma; expecting ]
  bad.go:2:21: expected ']', found 2
  bad.go:2:23: expected type, found '}'
  bad.go:3:15: missing condition in if statement
  partial AST still has funcs [f g h]

== 8. rewrite + go/format ==
renamed 3 identifiers (calc.add too; the doc comment is unchanged)
// Package demo is parsed, not compiled.
package demo

import "fmt"

// add returns a+b.
func sum(a, b int) int { return a + b }

type calc struct{}

func (calc) sum(x int) int { return x }

func main() {
	fmt.Println(sum(1, 2))
	{
		fmt := struct{ Println func(...any) }{}
		fmt.Println("not the fmt package")
	}
}
```

## Common pitfalls

1. **Forgetting `parser.ParseComments`**: doc comments and `//go:generate`-style directives silently disappear; `Doc` is `nil` and `format.Node` prints the file without comments.
2. **Treating the AST as if it had types**: matching `sel.X.(*ast.Ident).Name == "fmt"` gives false positives (shadowed names, an import renamed `f "fmt"`) and false negatives (dot imports). Renaming by name changes unrelated identifiers. Use `go/types` when the answer depends on what a name refers to.
3. **Mixing `FileSet`s or ignoring the partial AST**: a `Pos` from one `FileSet` is meaningless in another; and on syntax errors `ParseFile` still returns a usable partial tree, so do not assume `file == nil` when `err != nil` (or vice versa). Use `errors.As(err, &scanner.ErrorList{})` style handling to report every error with its position.

## Exercise

Write `funcstats`: given a Go source string, print one line per function or method with

1. `file:line`, name (`Type.Method` for methods, including pointer receivers `*T`),
2. number of parameters and results (`a, b int` counts as 2),
3. number of `return` statements, **not** counting returns inside nested function literals,
4. whether it has a doc comment.

Then add a `-rename old=new` mode that renames only the top-level **function** `old` and its call sites `old(...)`, but not methods or fields with the same name, and prints the result with `go/format`. In a comment, explain a case your syntactic approach still gets wrong.
