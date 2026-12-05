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
