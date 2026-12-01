# flag_cli

Command-line parsing with the standard library `flag` package.

- `flag.NewFlagSet(name, flag.ContinueOnError)` + `SetOutput` gives testable parsing that returns errors instead of calling `os.Exit`.
- `-x`, `--x`, `-x=v`, `-x v` are all accepted; one and two dashes are equivalent.
- Parsing stops at the first non-flag argument or at `--`; everything after is in `fs.Args()`.
- Boolean flags must use `-v=false`; `-v false` sets `v=true` and leaves `"false"` as a positional argument.
- Custom types via `flag.Value` (repeatable flags), `fs.Func`, `fs.BoolFunc` (Go 1.21), and `fs.TextVar` (Go 1.19, any `encoding.TextUnmarshaler` such as `slog.Level`).
- `fs.Visit` reports only flags that were set on the command line; `fs.VisitAll` reports every flag.
- `-h`/`-help` returns `flag.ErrHelp`; a back-quoted word in the usage string becomes the argument name in `PrintDefaults`.
- Subcommands: one `FlagSet` per command, dispatched on `args[0]`.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
