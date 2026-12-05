# os_exec

Running external programs with `os/exec`, portably (the example re-executes itself as the child, so it runs the same on Windows, Linux and macOS).

- `exec.Command(name, args...)` does **not** use a shell: no globbing, no `$VAR` expansion, no pipes; each argument arrives as-is.
- `Output()` returns stdout and, on failure, fills `(*exec.ExitError).Stderr`; `CombinedOutput()` merges both streams; `Run()` with `cmd.Stdout`/`cmd.Stderr` buffers keeps them separate.
- A non-zero exit is an `*exec.ExitError`; use `errors.As` and `ExitCode()`.
- `cmd.Env == nil` inherits the parent environment; to add a variable, start from `os.Environ()` and append (last duplicate wins).
- `cmd.Stdin` takes any `io.Reader`.
- `StdoutPipe` + `Start` lets you stream output; read until EOF **before** calling `Wait`.
- `CommandContext` kills the child when the context is done; the error is the exit status (`signal: killed` on Unix, `exit status 1` on Windows), not `context.DeadlineExceeded`, so check `ctx.Err()`.
- `WaitDelay` (Go 1.20) bounds how long `Wait` blocks after cancellation or on pipes held open by grandchildren.
- Missing programs give an error matching `exec.ErrNotFound`; Go 1.19+ refuses programs found via `.` in `PATH` (`exec.ErrDot`).
- A `Cmd` can be run only once.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
