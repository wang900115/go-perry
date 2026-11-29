# The `flag` Package: Building Command-Line Tools

> Go version used: `go1.26.3`. Everything here works on Go 1.21+ (`BoolFunc` was added in 1.21, `TextVar` in 1.19, `Func` in 1.16).

## Why learn this

Almost every Go program you ship has a command line: a server that needs `-addr` and `-config`, a migration tool with `up`/`down` subcommands, a benchmark harness with `-n` and `-duration`, a one-off data fixer you run on Windows and Linux. The standard `flag` package covers most of these without any dependency, and many popular tools (the `go` command itself, `gofmt`, `pprof`) are built on it.

Knowing its exact rules matters because its behavior differs from GNU-style parsers in ways that cause silent bugs: it stops at the first positional argument, and `-v false` does not mean what it looks like.

Docs: https://pkg.go.dev/flag

## Core concepts

### 1. FlagSet and the global CommandLine

`flag.String`, `flag.Int`, `flag.Parse()` and friends operate on a package-level `FlagSet` called `flag.CommandLine`, created with `ExitOnError` and parsing `os.Args[1:]`.

For anything larger than a toy, create your own:

```go
fs := flag.NewFlagSet("serve", flag.ContinueOnError)
fs.SetOutput(&buf)            // where errors and usage are printed (default os.Stderr)
port := fs.Int("port", 8080, "listen port")
err := fs.Parse(args)         // args is a []string you control
```

The error handling mode decides what `Parse` does on a bad argument:

| Mode | On error | On `-h` / `-help` |
| --- | --- | --- |
| `ContinueOnError` | returns the error | returns `flag.ErrHelp` |
| `ExitOnError` | `os.Exit(2)` | `os.Exit(0)` (since Go 1.15) |
| `PanicOnError` | panics | panics with `ErrHelp` |

`ContinueOnError` plus a `[]string` argument makes parsing deterministic and unit-testable: no `os.Args`, no process exit.

### 2. How Parse works (the source in one paragraph)

`FlagSet.Parse` loops calling `parseOne` (https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/flag/flag.go). For each argument:

1. If it does not start with `-`, or is exactly `-`, parsing **stops**; the rest goes to `fs.Args()`.
2. If it is `--`, parsing stops and `--` is consumed.
3. Strip one or two dashes (`-port` and `--port` are the same), split on `=`.
4. Look the name up in the set's map. Unknown name: error `flag provided but not defined`.
5. If the flag's `Value` has a method `IsBoolFlag() bool` returning true, the value is `true` unless `=value` was given. **It never consumes the next argument.**
6. Otherwise, if there was no `=`, consume the next argument as the value (`flag needs an argument` if none).
7. Call `Value.Set(string)`; a returned error becomes `invalid value "x" for flag -name: <err>`.
8. Record the flag in the `actual` map. That map is what `Visit` and `NFlag` read.

So every flag is just a `flag.Value`:

```go
type Value interface {
    String() string
    Set(string) error
}
```

`fs.Int`, `fs.Duration`, etc. are thin wrappers around built-in `Value` types. Integers are parsed with `strconv.ParseInt(s, 0, ...)`, so `0x10` works. Durations use `time.ParseDuration` (`1m30s`).

### 3. Custom values: Var, Func, BoolFunc, TextVar

- `fs.Var(v, name, usage)`: any type with `String`/`Set`. Because `Set` is called once per occurrence, appending in `Set` gives you a **repeatable** flag (`-tag a -tag b`).
- `fs.Func(name, usage, func(string) error)`: validate or transform inline, no new type.
- `fs.BoolFunc(name, usage, func(string) error)` (Go 1.21): like `Func`, but it is a boolean flag, so `-V` takes no argument. Counting `-V -V -V` is a common use.
- `fs.TextVar(p, name, default, usage)` (Go 1.19): `p` is any `encoding.TextUnmarshaler`. Many standard types qualify: `slog.Level`, `netip.Addr`, `big.Int`, `time.Time`.

### 4. Visit vs VisitAll

- `fs.VisitAll(fn)`: every defined flag, in lexicographical order.
- `fs.Visit(fn)`: only the flags that were **set during parsing**, even if set to the same value as the default.

`Visit` is how you implement precedence rules like "flag beats environment variable beats config file": a flag equal to its default is not the same as a flag that was never given.

### 5. Usage and help

`fs.PrintDefaults()` prints every flag with its type and default. Two details:

- A back-quoted word in the usage string becomes the argument name: `"listen `host`"` prints `-addr host`.
- Defaults are printed using `Value.String()` on a zero value of your type, and only when non-zero, so custom types should handle a zero receiver.

Override `fs.Usage` to print a custom header (for example the subcommand list) before calling `fs.PrintDefaults()`.

### 6. Subcommands

The package has no built-in subcommands, but the pattern is simple: look at `args[0]`, create a `FlagSet` for that command, and parse `args[1:]`. Each command owns its flags, so `greet -n 2` and `sum -n 2` can mean different things.

## Complete example

`main.go` in this directory (`package main`, standard library only, runs on Windows/macOS/Linux):

```go
// Command flag_cli demonstrates the standard library flag package:
// FlagSet, parsing rules, custom flag.Value, Func/BoolFunc/TextVar,
// Visit vs VisitAll, ErrHelp, error handling, and subcommands.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// tagList is a custom flag.Value: each -tag occurrence appends a value.
type tagList []string

func (t *tagList) String() string { return strings.Join(*t, ",") }
func (t *tagList) Set(v string) error {
	if v == "" {
		return errors.New("empty tag")
	}
	*t = append(*t, v)
	return nil
}

// newServeFlags builds a fresh FlagSet each time so every demo starts clean.
type serveConfig struct {
	addr    string
	port    int
	verbose bool
	timeout time.Duration
	tags    tagList
	level   slog.Level
	mode    string
}

func newServeFlags(out *bytes.Buffer) (*flag.FlagSet, *serveConfig) {
	cfg := &serveConfig{mode: "dev"}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(out) // errors and usage go here instead of os.Stderr

	fs.StringVar(&cfg.addr, "addr", "127.0.0.1", "listen `host`")
	fs.IntVar(&cfg.port, "port", 8080, "listen port")
	fs.BoolVar(&cfg.verbose, "v", false, "verbose output")
	fs.DurationVar(&cfg.timeout, "timeout", 5*time.Second, "request timeout")
	fs.Var(&cfg.tags, "tag", "add a tag (repeatable)")
	// TextVar accepts any encoding.TextUnmarshaler; slog.Level is one.
	fs.TextVar(&cfg.level, "log-level", slog.LevelInfo, "log level (DEBUG, INFO, WARN, ERROR)")
	// Func: validate inline without writing a type.
	fs.Func("mode", "run mode: dev or prod (default dev)", func(s string) error {
		if s != "dev" && s != "prod" {
			return fmt.Errorf("must be dev or prod, got %q", s)
		}
		cfg.mode = s
		return nil
	})
	return fs, cfg
}

func section(title string) { fmt.Printf("\n=== %s ===\n", title) }

func main() {
	var out bytes.Buffer

	section("1. Basic parsing and accepted syntax")
	fs, cfg := newServeFlags(&out)
	args := []string{"-port=9000", "--addr", "0.0.0.0", "-v", "-timeout", "1m30s",
		"-tag", "api", "-tag=beta", "-log-level", "debug", "-mode", "prod", "a.txt", "b.txt"}
	if err := fs.Parse(args); err != nil {
		fmt.Println("error:", err)
	}
	fmt.Printf("addr=%s port=%d v=%t timeout=%s\n", cfg.addr, cfg.port, cfg.verbose, cfg.timeout)
	fmt.Printf("tags=%q level=%s mode=%s\n", cfg.tags, cfg.level, cfg.mode)
	fmt.Printf("NArg=%d Args=%q NFlag=%d\n", fs.NArg(), fs.Args(), fs.NFlag())

	section("2. Parsing stops at the first non-flag argument")
	fs, cfg = newServeFlags(&out)
	_ = fs.Parse([]string{"input.txt", "-v", "-port=1"})
	fmt.Printf("v=%t port=%d Args=%q\n", cfg.verbose, cfg.port, fs.Args())
	fs, cfg = newServeFlags(&out)
	_ = fs.Parse([]string{"-v", "--", "-port=1"})
	fmt.Printf("after --: v=%t port=%d Args=%q\n", cfg.verbose, cfg.port, fs.Args())

	section("3. Boolean flags: -v false is NOT -v=false")
	fs, cfg = newServeFlags(&out)
	_ = fs.Parse([]string{"-v", "false"})
	fmt.Printf("-v false  -> v=%t Args=%q\n", cfg.verbose, fs.Args())
	fs, cfg = newServeFlags(&out)
	_ = fs.Parse([]string{"-v=false"})
	fmt.Printf("-v=false  -> v=%t Args=%q\n", cfg.verbose, fs.Args())

	section("4. Visit (set flags only) vs VisitAll (every flag)")
	fs, _ = newServeFlags(&out)
	_ = fs.Parse([]string{"-port=8080", "-v"})
	var set []string
	fs.Visit(func(f *flag.Flag) { set = append(set, f.Name) })
	fmt.Printf("explicitly set: %v\n", set)
	fmt.Println("port equals its default, but Visit still reports it as set")
	n := 0
	fs.VisitAll(func(*flag.Flag) { n++ })
	fmt.Printf("VisitAll saw %d flags (sorted by name)\n", n)

	section("5. Errors with ContinueOnError")
	for _, bad := range [][]string{
		{"-port=abc"},
		{"-mode=staging"},
		{"-unknown"},
		{"-tag="},
		{"-addr"},
	} {
		fs, _ = newServeFlags(&out)
		out.Reset()
		err := fs.Parse(bad)
		fmt.Printf("%-15s -> %v\n", strings.Join(bad, " "), err)
	}

	section("6. -h returns flag.ErrHelp and prints usage to Output()")
	fs, _ = newServeFlags(&out)
	out.Reset()
	err := fs.Parse([]string{"-h"})
	fmt.Println("errors.Is(err, flag.ErrHelp):", errors.Is(err, flag.ErrHelp))
	fmt.Print(out.String())

	section("7. BoolFunc: a flag that runs code (Go 1.21+)")
	fs = flag.NewFlagSet("tool", flag.ContinueOnError)
	verbosity := 0
	fs.BoolFunc("V", "increase verbosity (repeatable)", func(string) error {
		verbosity++
		return nil
	})
	_ = fs.Parse([]string{"-V", "-V", "-V"})
	fmt.Println("verbosity:", verbosity)

	section("8. Subcommands: one FlagSet per command")
	for _, argv := range [][]string{
		{"app", "greet", "-name", "Perry", "-n", "2"},
		{"app", "sum", "1", "2", "3"},
		{"app", "deploy"},
	} {
		if err := run(argv[1:]); err != nil {
			fmt.Println("error:", err)
		}
	}

	// Real programs call fs.Parse(os.Args[1:]) or flag.Parse() for the global set.
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("missing subcommand")
	}
	switch args[0] {
	case "greet":
		fs := flag.NewFlagSet("greet", flag.ContinueOnError)
		name := fs.String("name", "world", "who to greet")
		count := fs.Int("n", 1, "repeat count")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		for range *count {
			fmt.Printf("hello, %s\n", *name)
		}
	case "sum":
		fs := flag.NewFlagSet("sum", flag.ContinueOnError)
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		total := 0
		for _, a := range fs.Args() {
			var v int
			if _, err := fmt.Sscan(a, &v); err != nil {
				return fmt.Errorf("sum: %q is not a number", a)
			}
			total += v
		}
		fmt.Println("sum =", total)
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
	return nil
}
```

Run it:

```bash
go run .
```

Expected output:

```text

=== 1. Basic parsing and accepted syntax ===
addr=0.0.0.0 port=9000 v=true timeout=1m30s
tags=["api" "beta"] level=DEBUG mode=prod
NArg=2 Args=["a.txt" "b.txt"] NFlag=7

=== 2. Parsing stops at the first non-flag argument ===
v=false port=8080 Args=["input.txt" "-v" "-port=1"]
after --: v=true port=8080 Args=["-port=1"]

=== 3. Boolean flags: -v false is NOT -v=false ===
-v false  -> v=true Args=["false"]
-v=false  -> v=false Args=[]

=== 4. Visit (set flags only) vs VisitAll (every flag) ===
explicitly set: [port v]
port equals its default, but Visit still reports it as set
VisitAll saw 7 flags (sorted by name)

=== 5. Errors with ContinueOnError ===
-port=abc       -> invalid value "abc" for flag -port: parse error
-mode=staging   -> invalid value "staging" for flag -mode: must be dev or prod, got "staging"
-unknown        -> flag provided but not defined: -unknown
-tag=           -> invalid value "" for flag -tag: empty tag
-addr           -> flag needs an argument: -addr

=== 6. -h returns flag.ErrHelp and prints usage to Output() ===
errors.Is(err, flag.ErrHelp): true
Usage of serve:
  -addr host
    	listen host (default "127.0.0.1")
  -log-level value
    	log level (DEBUG, INFO, WARN, ERROR) (default INFO)
  -mode value
    	run mode: dev or prod (default dev)
  -port int
    	listen port (default 8080)
  -tag value
    	add a tag (repeatable)
  -timeout duration
    	request timeout (default 5s)
  -v	verbose output

=== 7. BoolFunc: a flag that runs code (Go 1.21+) ===
verbosity: 3

=== 8. Subcommands: one FlagSet per command ===
hello, Perry
hello, Perry
sum = 6
error: unknown subcommand "deploy"
```

## Common pitfalls

### 1. Flags after a positional argument are silently ignored

```text
mytool input.txt -v      # -v is NOT parsed; fs.Args() == ["input.txt", "-v"]
mytool -v input.txt      # correct
```

Unlike GNU `getopt_long`, `flag` stops at the first non-flag argument. If users will mix them, document "flags first", or parse in a loop: after `Parse`, take `fs.Arg(0)` as a positional and call `fs.Parse(fs.Args()[1:])` again.

### 2. `-v false` sets `v` to true

Boolean flags never consume the next argument. `-v false` means "`v` is true, and `"false"` is the first positional argument", which then also stops further flag parsing. Always write `-v=false`. The same applies to your own `flag.Value` types that implement `IsBoolFlag() bool`, and to `BoolFunc`.

### 3. Global state: `flag.Parse` in `init`, tests, and redefinition panics

- Reading `*port` before `Parse` gives the default, not the user's value.
- Calling `flag.Parse()` in `init()` or at package level breaks `go test`, because the testing package registers its own `-test.*` flags on `flag.CommandLine` and parses them later.
- Defining the same name twice on one `FlagSet` panics (`flag redefined: port`). This often appears when two packages both register flags on the global `CommandLine`.
- `ExitOnError` calls `os.Exit`, which skips deferred functions.

Prefer a `NewFlagSet` built inside a `run(args []string) error` function, called from `main` with `os.Args[1:]`.

## Exercise (no solution given)

Build a small CLI `kv` with two subcommands, using only `flag`:

1. `kv set -ttl 30s -tag a -tag b <key> <value>`: `-ttl` is a `time.Duration` (default `0` = no expiry), `-tag` is repeatable. Reject a missing key or value with a clear error.
2. `kv get [-format text|json] <key>`: `-format` is validated with `fs.Func`.
3. Global precedence for `-ttl`: if the flag was **explicitly given** use it; otherwise use the environment variable `KV_TTL` if set; otherwise the default. Use `fs.Visit` to tell "given" from "default" (test with `-ttl 0s` and `KV_TTL=1m`).
4. Write a table-driven test that calls your `run(args []string, stdout io.Writer) error` with different argument lists and checks the output and errors, without ever calling `os.Exit`.
5. Bonus: allow flags after positionals (`kv set mykey myvalue -ttl 5s`) by re-parsing `fs.Args()` in a loop.

## References

- Package docs: https://pkg.go.dev/flag
- Command-line flag syntax: https://pkg.go.dev/flag#hdr-Command_line_flag_syntax
- Source: https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/flag/flag.go
- Go 1.21 release notes (`BoolFunc`): https://go.dev/doc/go1.21#flag
- Go 1.19 release notes (`TextVar`): https://go.dev/doc/go1.19#minor_library_changes
