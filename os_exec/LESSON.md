# os/exec: Running External Programs Safely and Portably

> Go version used: `go1.26.3`. Everything here works on Go 1.20+ (`Cmd.Cancel` and `Cmd.WaitDelay` were added in Go 1.20; `exec.ErrDot` in Go 1.19).

## Why learn this

Sooner or later a Go program has to start another program:

- CLI tools and build scripts that call `git`, `go`, `docker`, `ffmpeg`, `kubectl`
- Test helpers that build and run a binary, or re-execute the test binary itself (the standard library does this a lot)
- Services that shell out to a converter or a legacy tool with a timeout
- Supervisors that stream a child's log output line by line

Getting it "almost right" is easy and the bugs are nasty: command injection through a shell, deadlocks on pipes, timeouts that never fire because a grandchild keeps a pipe open, and lost error messages because stderr was thrown away.

Docs: https://pkg.go.dev/os/exec

## Core concepts

### 1. No shell, ever (unless you ask for one)

```go
cmd := exec.Command("git", "log", "--oneline", "-n", "5")
```

`exec.Command` starts the program **directly** (on Unix via `fork`/`exec`, on Windows via `CreateProcess`). There is no `sh -c` or `cmd /c` in between, so:

- `*.go` is not globbed, `$HOME` / `%PATH%` is not expanded, `|`, `>`, `&&` mean nothing.
- An argument containing spaces or quotes is passed as **one** argument. That is what makes it safe against command injection when arguments come from users.
- On Windows the arguments must still be joined into a single command line string; Go quotes them with `syscall.EscapeArg` and a Go (or MSVC-runtime) child parses them back. Programs with their own parsing (notably `cmd.exe`) may see them differently; see `SysProcAttr.CmdLine` if you need raw control.
- Shell built-ins (`cd`, Windows `dir`, `echo` on Windows) are not programs. If you really need a shell, say so explicitly: `exec.Command("sh", "-c", script)` or `exec.Command("cmd", "/C", script)`, and never interpolate untrusted input into `script`.

### 2. Finding the program: `LookPath`, `ErrNotFound`, `ErrDot`

If `name` contains no path separator, `Command` resolves it with `exec.LookPath` (searching `PATH`; on Windows also `PATHEXT`, so `"go"` finds `go.exe`). A missing program makes `Run`/`Start` fail with an error for which `errors.Is(err, exec.ErrNotFound)` is true.

Since Go 1.19, if the lookup would find the program in the **current directory** (because `.` is in `PATH`, or implicitly on Windows), it is refused with an error matching `exec.ErrDot`. This blocks a classic attack where a malicious `git.exe` sits in the directory you are working in. Use `./prog` (an explicit path) if you mean the local file. Background: https://go.dev/blog/path-security

### 3. Choosing how to collect output

| Method | stdout | stderr | Notes |
| --- | --- | --- | --- |
| `Run()` | `cmd.Stdout` (nil -> discarded to the null device) | `cmd.Stderr` (nil -> discarded) | Most flexible; set any `io.Writer`. |
| `Output()` | returned | captured into `(*ExitError).Stderr` if `cmd.Stderr` is nil | The usual "run and read" call. |
| `CombinedOutput()` | returned | merged into the same buffer | Good for logs; you lose which line came from where. |
| `StdoutPipe()` + `Start()` + `Wait()` | an `io.ReadCloser` you read while the child runs | as configured | For streaming / huge outputs. |

`Run` = `Start` + `Wait`. `Start` returns as soon as the process is created; `Wait` waits for it to exit **and** for the goroutines that copy its output to finish.

When `Stdout`/`Stderr` is an `*os.File`, the child writes to it directly. For any other `io.Writer` (like `bytes.Buffer`), `os/exec` creates an OS pipe and a goroutine that copies from it; that copy is what `Wait` waits for (relevant for pitfall 3).

### 4. Exit status and errors

A process that runs but exits non-zero gives an `*exec.ExitError`, which embeds `*os.ProcessState`:

```go
var ee *exec.ExitError
if errors.As(err, &ee) {
    code := ee.ExitCode()   // 3 for os.Exit(3); -1 if killed by a signal (Unix)
    msg  := ee.Stderr       // only filled by Output()
}
```

Any other error type means the program never ran (not found, permission denied, bad working directory) or an I/O problem happened. After `Wait`, `cmd.ProcessState` is also available directly.

### 5. Environment, working directory, stdin

- `cmd.Env == nil` -> the child inherits the parent's environment.
- `cmd.Env = []string{}` (non-nil, empty) -> the child gets an (almost) empty environment. On Windows, `SYSTEMROOT` is always added if missing, because many Windows programs cannot start without it.
- To add or override a variable: `cmd.Env = append(os.Environ(), "KEY=value")`. Duplicate keys are allowed; the **last** one wins.
- `cmd.Dir` sets the working directory (empty = the parent's).
- `cmd.Stdin` takes any `io.Reader`; nil means the null device. If it is not an `*os.File`, a goroutine copies it into a pipe.

### 6. Timeouts: `CommandContext`, `Cancel`, `WaitDelay`

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()
cmd := exec.CommandContext(ctx, "slow-tool")
cmd.WaitDelay = time.Second
err := cmd.Run()
```

- When `ctx` is done, `cmd.Cancel` is called. The default `Cancel` is `cmd.Process.Kill()` (`SIGKILL` on Unix, `TerminateProcess` on Windows). You can replace it, e.g. to send `os.Interrupt` for a graceful stop on Unix (Windows does not support sending `os.Interrupt` to another process this way).
- The child usually exits with a failure status, so `Run` returns **that** (`signal: killed` on Unix, `exit status 1` on Windows), not `context.DeadlineExceeded`. Check `ctx.Err()` to know whether the timeout caused it. The context error is returned only when the child still exits **successfully** after `Cancel`.
- `WaitDelay` (Go 1.20) bounds two kinds of hang in `Wait`: a child that ignores `Cancel`, and a child that exited but left its stdout/stderr pipes open because a **grandchild** inherited them. After the delay the process is killed and the pipes are closed. Without it, `Wait` reads until EOF, which may never come.

### 7. Re-executing yourself (the trick the example uses)

`os.Executable()` returns the path of the running binary. Starting it again with a marker environment variable gives you a child process whose behaviour you fully control, with no dependency on the OS's tools. The Go standard library tests use the same idea (`os.Args[0]` with `-test.run=TestHelperProcess`). Note that with `go run` the binary lives in a temporary build directory; that is fine because it exists until `main` returns.

## Complete example

`os_exec/main.go` (run with `go run .` inside the directory):

```go
// Package main demonstrates os/exec: running child processes without a shell,
// capturing output, exit codes, environment, stdin, streaming pipes, and
// timeouts with CommandContext and WaitDelay.
//
// To stay portable (Windows, Linux, macOS) the program re-executes itself as
// the child process. The child's behaviour is selected by an environment
// variable, so no external commands are needed.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const childEnv = "OS_EXEC_CHILD"

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

// child runs when this binary is started by itself with OS_EXEC_CHILD set.
func child(mode string) {
	switch mode {
	case "echo-args":
		for i, a := range os.Args[1:] {
			fmt.Printf("arg[%d]=%q\n", i, a)
		}
	case "fail":
		fmt.Println("partial stdout before failing")
		fmt.Fprintln(os.Stderr, "something went wrong")
		os.Exit(3)
	case "env":
		fmt.Printf("GREETING=%q\n", os.Getenv("GREETING"))
	case "upper":
		data, _ := io.ReadAll(os.Stdin)
		fmt.Print(strings.ToUpper(string(data)))
	case "stream":
		for i := 1; i <= 3; i++ {
			fmt.Printf("tick %d\n", i)
			time.Sleep(50 * time.Millisecond)
		}
	case "sleep":
		time.Sleep(10 * time.Second)
		fmt.Println("woke up (should not happen)")
	}
}

// self builds a command that runs this same binary in the given child mode.
func self(mode string, args ...string) *exec.Cmd {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), childEnv+"="+mode)
	return cmd
}

func main() {
	if mode := os.Getenv(childEnv); mode != "" {
		child(mode)
		return
	}

	section("1. No shell: every argument is passed literally")
	out, err := self("echo-args", "hello world", "$HOME", "*.go", `a"b`).Output()
	fmt.Printf("err=%v\n%s", err, out)

	section("2. Non-zero exit: *exec.ExitError, ExitCode, Stderr")
	cmd := self("fail")
	out, err = cmd.Output() // Output captures stderr into ExitError.Stderr
	fmt.Printf("stdout=%q\n", out)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		fmt.Printf("ExitError: %v, ExitCode()=%d\n", exitErr, exitErr.ExitCode())
		fmt.Printf("Stderr=%q\n", exitErr.Stderr)
	}
	fmt.Printf("ProcessState.Success()=%v\n", cmd.ProcessState.Success())

	section("3. Separate vs combined output buffers")
	var stdout, stderr bytes.Buffer
	cmd = self("fail")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	fmt.Printf("Run err=%v\nstdout=%q\nstderr=%q\n", err, stdout.String(), stderr.String())
	combined, _ := self("fail").CombinedOutput()
	fmt.Printf("CombinedOutput=%q\n", combined)

	section("4. Environment: start from os.Environ() and append")
	cmd = self("env")
	cmd.Env = append(cmd.Env, "GREETING=hi from parent")
	out, _ = cmd.Output()
	fmt.Print(string(out))

	section("5. Stdin from a reader")
	cmd = self("upper")
	cmd.Stdin = strings.NewReader("feed me via stdin\n")
	out, _ = cmd.Output()
	fmt.Print(string(out))

	section("6. Streaming with StdoutPipe: read everything, then Wait")
	cmd = self("stream")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		panic(err)
	}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(pipe)
	for sc.Scan() {
		fmt.Printf("got line: %s\n", sc.Text())
	}
	fmt.Printf("Wait err=%v\n", cmd.Wait())

	section("7. Timeout: CommandContext kills the child, WaitDelay bounds Wait")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	exe, _ := os.Executable()
	cmd = exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), childEnv+"=sleep")
	cmd.WaitDelay = time.Second
	start := time.Now()
	err = cmd.Run()
	elapsed := time.Since(start)
	fmt.Printf("finished in under 2s: %v\n", elapsed < 2*time.Second)
	fmt.Printf("err != nil: %v, ctx.Err()=%v\n", err != nil, ctx.Err())
	fmt.Printf("errors.Is(err, context.DeadlineExceeded)=%v\n", errors.Is(err, context.DeadlineExceeded))

	section("8. Missing program: exec.ErrNotFound")
	_, err = exec.LookPath("definitely-not-a-real-command-xyz")
	fmt.Printf("LookPath: errors.Is(err, exec.ErrNotFound)=%v\n", errors.Is(err, exec.ErrNotFound))
	err = exec.Command("definitely-not-a-real-command-xyz").Run()
	fmt.Printf("Run:      errors.Is(err, exec.ErrNotFound)=%v\n", errors.Is(err, exec.ErrNotFound))

	section("9. A Cmd can only be run once")
	cmd = self("env")
	_ = cmd.Run()
	fmt.Printf("second Run: %v\n", cmd.Run())
}
```

Expected output (verified with `go1.26.3` on linux/amd64; section 7 prints only OS-independent values on purpose):

```text

== 1. No shell: every argument is passed literally ==
err=<nil>
arg[0]="hello world"
arg[1]="$HOME"
arg[2]="*.go"
arg[3]="a\"b"

== 2. Non-zero exit: *exec.ExitError, ExitCode, Stderr ==
stdout="partial stdout before failing\n"
ExitError: exit status 3, ExitCode()=3
Stderr="something went wrong\n"
ProcessState.Success()=false

== 3. Separate vs combined output buffers ==
Run err=exit status 3
stdout="partial stdout before failing\n"
stderr="something went wrong\n"
CombinedOutput="partial stdout before failing\nsomething went wrong\n"

== 4. Environment: start from os.Environ() and append ==
GREETING="hi from parent"

== 5. Stdin from a reader ==
FEED ME VIA STDIN

== 6. Streaming with StdoutPipe: read everything, then Wait ==
got line: tick 1
got line: tick 2
got line: tick 3
Wait err=<nil>

== 7. Timeout: CommandContext kills the child, WaitDelay bounds Wait ==
finished in under 2s: true
err != nil: true, ctx.Err()=context deadline exceeded
errors.Is(err, context.DeadlineExceeded)=false

== 8. Missing program: exec.ErrNotFound ==
LookPath: errors.Is(err, exec.ErrNotFound)=true
Run:      errors.Is(err, exec.ErrNotFound)=true

== 9. A Cmd can only be run once ==
second Run: exec: already started
```

Things to notice:

- Section 1: `$HOME`, `*.go` and the embedded quote reached the child untouched. There was no shell to interpret them.
- Section 2: `Output()` returned the partial stdout **and** an error; the stderr text is inside `ExitError.Stderr`.
- Section 7: the run took ~200 ms instead of 10 s, `err` is non-nil, but `errors.Is(err, context.DeadlineExceeded)` is **false**. The raw `err` text would be `signal: killed` on Linux and `exit status 1` on Windows.
- Section 9: a `Cmd` is single-use; build a new one for every run.

## Common pitfalls

### 1. Expecting shell behaviour

```go
exec.Command("ls -la")                 // looks for a program literally named "ls -la"
exec.Command("grep", "foo", "*.log")   // grep gets the literal string "*.log"
exec.Command("echo", "hi", ">", "x")   // prints: hi > x
exec.Command("dir")                    // Windows: dir is a cmd.exe built-in, not found
```

Split the arguments yourself, expand globs with `filepath.Glob`, connect two commands with `a.Stdout, _ = ...; b.Stdin = pipe` (or an `io.Pipe`), and only use `sh -c` / `cmd /C` with trusted, constant scripts. Building `"sh -c " + userInput` is the textbook command injection.

### 2. Calling `Wait` before you finished reading a pipe (or mixing pipes with `Run`/`Output`)

The docs for `StdoutPipe` say: "Wait will close the pipe after seeing the command exit, so it is incorrect to call Wait before all reads from the pipe have completed" and "it is incorrect to call Run when using StdoutPipe" (https://pkg.go.dev/os/exec#Cmd.StdoutPipe). Typical symptoms:

- `Wait` first, read later: you read nothing or get `file already closed`.
- The child writes a lot to stdout and stderr, you only drain one pipe: the other pipe's OS buffer (often 64 KiB) fills up, the child blocks writing, you block reading: deadlock.

Read to EOF, then `Wait`. If you need both streams, read them concurrently or just use `bytes.Buffer`s with `Run`.

### 3. Timeouts that do not time out

`CommandContext` kills only the **direct** child. If that child started its own children (a shell script running `sleep`, a build tool spawning compilers) and they inherited stdout/stderr pipes, the pipes stay open and `Wait` keeps waiting for EOF long after the deadline. Set `cmd.WaitDelay`. Also remember the returned error is the exit status, not the context error: decide "was it a timeout?" from `ctx.Err()`.

Bonus: `Run` with neither `Stdout` nor `Stderr` set discards both. When a command fails you get only `exit status 1`; capture stderr (or use `Output()`, which puts it into `ExitError.Stderr`) so you can log why.

## Exercise (no answer given)

Write `os_exec/exercise/main.go`, a tiny "pipeline runner" that re-executes itself like the example:

1. Child mode `gen`: prints the numbers 1 to 100000, one per line (that is far more than one pipe buffer).
2. Child mode `filter`: reads lines from stdin and prints only the numbers divisible by 7.
3. The parent starts both children and connects `gen`'s stdout to `filter`'s stdin **without** buffering the whole output in memory (hint: `StdoutPipe`, or an `*os.File` from `os.Pipe`). It streams `filter`'s output, counts the lines and prints the count.
4. Add a `-timeout` flag. Run everything under one `context.WithTimeout`; when the timeout fires both children must die and the program must print `timed out` (decide this from `ctx.Err()`, not from the error text) and exit with code 2.
5. Make sure a failing child (make `filter` exit with code 4 if it sees the line `50000` and an env var `FAIL=1` is set) is reported with its exit code and its stderr message.

Questions to answer in your own words:

- In which order must you call `Start` and `Wait` on the two commands, and why can the wrong order deadlock?
- What happens if you forget to close the parent's copy of the write end when using `os.Pipe`?

## Suggested directory

`os_exec`

## References

- Package docs: https://pkg.go.dev/os/exec
- `Cmd.WaitDelay` / `Cmd.Cancel`: https://pkg.go.dev/os/exec#Cmd
- Go 1.20 release notes (Cancel, WaitDelay): https://go.dev/doc/go1.20
- Go 1.19 release notes (ErrDot): https://go.dev/doc/go1.19
- Command PATH security in Go: https://go.dev/blog/path-security
