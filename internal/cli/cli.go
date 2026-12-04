package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/DekrovDev/runx/internal/detect"
)

const Version = "0.1.0"

// Deps holds injectable OS dependencies for testing.
type Deps struct {
	Exec   func(dir string, args []string, stdout, stderr io.Writer) int
	Stdout io.Writer
	Stderr io.Writer
}

// DefaultDeps returns production OS dependencies.
func DefaultDeps() Deps {
	return Deps{
		Exec:   execCommand,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

func execCommand(dir string, args []string, stdout, stderr io.Writer) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(stderr, "runx: failed to run %q: %v\n", strings.Join(args, " "), err)
		return 1
	}
	return 0
}

// Run executes the CLI and returns an exit code.
func Run(args []string, deps Deps) int {
	if deps.Stdout == nil {
		deps.Stdout = os.Stdout
	}
	if deps.Stderr == nil {
		deps.Stderr = os.Stderr
	}
	if deps.Exec == nil {
		deps.Exec = execCommand
	}

	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			printUsage(deps.Stdout)
			return 0
		case "-v", "--version", "version":
			fmt.Fprintf(deps.Stdout, "runx %s\n", Version)
			return 0
		}
	}

	fs := flag.NewFlagSet("runx", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	dir := fs.String("dir", ".", "Target project directory")
	stack := fs.String("stack", "", "Filter by stack (node, go, python, rust, make, runx)")
	dry := fs.Bool("dry", false, "Print resolved command without executing")
	asJSON := fs.Bool("json", false, "Output JSON")

	// Split at `--` if present so extra args pass straight to the target command
	var flagAndTask []string
	var extraArgs []string
	for i, a := range args {
		if a == "--" {
			flagAndTask = args[:i]
			extraArgs = args[i+1:]
			break
		}
	}
	if flagAndTask == nil {
		flagAndTask = args
	}

	// Separate flags from positional task name so `runx test --dry` works too
	var flagsOnly []string
	var positional []string
	for i := 0; i < len(flagAndTask); i++ {
		a := flagAndTask[i]
		if a == "--dir" || a == "-dir" || a == "--stack" || a == "-stack" {
			flagsOnly = append(flagsOnly, a)
			if i+1 < len(flagAndTask) {
				i++
				flagsOnly = append(flagsOnly, flagAndTask[i])
			}
		} else if strings.HasPrefix(a, "-") {
			flagsOnly = append(flagsOnly, a)
		} else {
			positional = append(positional, a)
		}
	}

	if err := fs.Parse(flagsOnly); err != nil {
		return 2
	}

	res, err := detect.Scan(*dir)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "runx: %v\n", err)
		return 1
	}

	if len(positional) == 0 || positional[0] == "ls" || positional[0] == "list" {
		if *asJSON {
			enc := json.NewEncoder(deps.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(res)
			return 0
		}
		printTaskList(deps.Stdout, res, *stack)
		return 0
	}

	taskName := positional[0]
	task, ok := detect.Resolve(res, taskName, *stack)
	if !ok {
		fmt.Fprintf(deps.Stderr, "runx: no task %q found in %s\n", taskName, res.Dir)
		return 1
	}

	fullArgs := append(append([]string{}, task.Args...), extraArgs...)
	if *asJSON {
		payload := struct {
			Task    detect.Task `json:"task"`
			Command string      `json:"command"`
			Args    []string    `json:"args"`
		}{
			Task:    task,
			Command: strings.Join(fullArgs, " "),
			Args:    fullArgs,
		}
		enc := json.NewEncoder(deps.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		if *dry {
			return 0
		}
	}

	if *dry {
		if !*asJSON {
			fmt.Fprintln(deps.Stdout, strings.Join(fullArgs, " "))
		}
		return 0
	}

	if !*asJSON {
		fmt.Fprintf(deps.Stdout, "[runx:%s] %s\n", task.Stack, strings.Join(fullArgs, " "))
	}
	return deps.Exec(res.Dir, fullArgs, deps.Stdout, deps.Stderr)
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `runx - universal on-demand project runner across Node, Go, Python, Rust, and Make

Usage:
  runx [ls] [--dir PATH] [--stack NAME] [--json]
  runx <task> [--dir PATH] [--stack NAME] [--dry] [--json] [-- <extra_args...>]
  runx --version

Examples:
  runx              # list detected stacks and tasks
  runx dev          # run dev/start/run for the current project
  runx test --dry   # print the test command without running it
  runx build --stack go
`)
}

func printTaskList(w io.Writer, res detect.Result, stackFilter string) {
	if len(res.Tasks) == 0 {
		fmt.Fprintf(w, "No supported project manifests found in %s\n", res.Dir)
		return
	}

	filtered := make([]detect.Task, 0, len(res.Tasks))
	for _, t := range res.Tasks {
		if stackFilter != "" && !strings.EqualFold(t.Stack, stackFilter) {
			continue
		}
		filtered = append(filtered, t)
	}
	if len(filtered) == 0 {
		fmt.Fprintf(w, "No tasks for stack %q in %s\n", stackFilter, res.Dir)
		return
	}

	wTask, wStack, wSource := len("TASK"), len("STACK"), len("SOURCE")
	for _, t := range filtered {
		if len(t.Name) > wTask {
			wTask = len(t.Name)
		}
		if len(t.Stack) > wStack {
			wStack = len(t.Stack)
		}
		if len(t.Source) > wSource {
			wSource = len(t.Source)
		}
	}

	pad := func(s string, width int) string {
		return s + strings.Repeat(" ", width-len(s))
	}
	fmt.Fprintf(w, "%s  %s  %s  %s\n", pad("TASK", wTask), pad("STACK", wStack), pad("SOURCE", wSource), "COMMAND")
	fmt.Fprintf(w, "%s  %s  %s  %s\n", strings.Repeat("-", wTask), strings.Repeat("-", wStack), strings.Repeat("-", wSource), "-------")
	for _, t := range filtered {
		fmt.Fprintf(w, "%s  %s  %s  %s\n", pad(t.Name, wTask), pad(t.Stack, wStack), pad(t.Source, wSource), t.CommandString())
	}
}
