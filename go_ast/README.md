# go_ast

Reading and rewriting Go source code with `go/token`, `go/parser`, `go/ast` and `go/format` (standard library only).

- `token.FileSet` owns all position info; a `token.Pos` is just `file base + byte offset`, and `fset.Position(pos)` turns it into `file:line:col`. `token.NoPos` (0) means "no position".
- `parser.ParseFile(fset, name, src, mode)` accepts source as a string/`[]byte`/`io.Reader`, so no file I/O is needed; `parser.ParseExpr` parses a single expression.
- Operator precedence lives in the tree shape (`a + b*2` vs `(a + b) * 2` with a `ParenExpr`).
- Traversal: `ast.Inspect` (calls `f(nil)` after the children), Go 1.23 `ast.Preorder` (iterator), Go 1.25 `ast.PreorderStack` (parent stack, no `nil` call).
- **Comments are dropped unless you pass `parser.ParseComments`**: `FuncDecl.Doc` is `nil` and `file.Comments` is empty.
- Syntax errors come back as `scanner.ErrorList` **together with a partial AST**. Without `parser.AllErrors` only the first error per line is kept and parsing stops after about 10 errors.
- The AST is purely syntactic: a local variable named `fmt` looks exactly like the `fmt` package, and renaming by `Ident.Name` also renames unrelated methods. Use `go/types` (or `golang.org/x/tools/go/packages`) when you need meaning.
- Modify the tree, then print it with `format.Node(w, fset, node)`; comments are not identifiers and are not updated.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
