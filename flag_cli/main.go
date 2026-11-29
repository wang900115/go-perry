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
