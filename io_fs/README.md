# io_fs

The `io/fs` abstraction for read-only file trees: `fs.FS` and its optional
interfaces (`ReadFileFS`, `ReadDirFS`, `StatFS`, `SubFS`, `GlobFS`), the
slash-separated path rules of `fs.ValidPath`, `*fs.PathError` with
`fs.ErrNotExist`/`fs.ErrInvalid`, `fs.WalkDir` with `fs.SkipDir`, `fs.Glob`
(no recursive `**`), `fs.Sub`, why embedding `fs.FS` in a wrapper hides the fast
paths, `os.DirFS`/`os.CopyFS` (Go 1.23), and `testing/fstest.MapFS` plus
`fstest.TestFS` conformance checks.

See [LESSON.md](LESSON.md) for the full lesson.

## Run

```bash
go run .
```

No external services are needed. Works on Windows, Linux and macOS
(Go 1.24 or newer; verified with go1.26.3).

## Expected output

```text
== Part 1: fs.ReadFile, fs.ReadDir, fs.Stat ==
ReadFile docs/intro.md: "intro" err=<nil>
ReadDir . (sorted by name): [README.md config.json docs/ static/]
Stat docs: IsDir=true (directory synthesized by MapFS)
Open+ReadAll config.json: {"debug":true}

== Part 2: fs.ValidPath (always '/', never OS-specific) ==
"."        valid=true
"a/b.txt"  valid=true
""         valid=false
"/a"       valid=false
"./a"      valid=false
"a/"       valid=false
"a//b"     valid=false
"a/../b"   valid=false
".."       valid=false
"a\\b"     valid=true
"C:/x"     valid=true

== Part 3: errors are *fs.PathError wrapping sentinels ==
missing: open nope.txt: file does not exist
  errors.Is(err, fs.ErrNotExist): true
  PathError{Op:"open" Path:"nope.txt"}
MapFS leading slash: open /README.md: file does not exist
  errors.Is(err, fs.ErrInvalid): false
read a directory: read docs: invalid argument

== Part 4: fs.WalkDir, fs.Glob, fs.Sub ==
  file   README.md
  file   config.json
  dir    docs
  skip   docs/api/
  file   docs/intro.md
  dir    static
  file   static/app.js
walk err: <nil>
Glob docs/*/*.md: [docs/api/orders.md docs/api/users.md]
Glob **/*.md:     [docs/intro.md] (no recursive **)
Sub(docs) ReadFile api/users.md: "users api"
Sub(docs) ReadFile ../README.md: read ../README.md: invalid argument

== Part 5: optional interfaces (the upgrade pattern) ==
MapFS implements fs.ReadFileFS: true
wrapper with embedded fs.FS implements fs.ReadFileFS: false
plain wrapper: Open calls=1 ReadFile calls=0 (fallback: Open+Stat+Read)
fast wrapper:  Open calls=0 ReadFile calls=1 (fast path)

== Part 6: os.CopyFS and os.DirFS (same code, real disk) ==
markdown files: MapFS=4 DirFS=4
DirFS ReadFile docs/api/orders.md: "orders api" err=<nil>
os.Stat via filepath.FromSlash: err = <nil>
DirFS leading slash: errors.Is(err, fs.ErrInvalid) = true
DirFS with backslashes: rejected = true

== Part 7: fstest.TestFS conformance check ==
TestFS(sample): <nil>
TestFS(sample, missing.md) failed: true
TestFS(brokenFS) failed: true
  report: expected but not found: ghost.txt
```
