package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DekrovDev/runx/internal/detect"
)

const Version = "0.2.0"

// Deps holds injectable OS dependencies for testing.
type Deps struct {
	Exec     func(dir string, args []string, extraEnv map[string]string, stdout, stderr io.Writer) int
	LookPath func(file string) (string, error)
	Stdout   io.Writer
	Stderr   io.Writer
}

// DefaultDeps returns production OS dependencies.
func DefaultDeps() Deps {
	return Deps{
		Exec:     execCommand,
		LookPath: exec.LookPath,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
	}
}

func execCommand(dir string, args []string, extraEnv map[string]string, stdout, stderr io.Writer) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Stdin = os.Stdin
	if len(extraEnv) > 0 {
		env := os.Environ()
		for k, v := range extraEnv {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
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
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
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
	stack := fs.String("stack", "", "Filter by stack (node, go, python, rust, dotnet, java, php, ruby, docker, make, just, task, runx)")
	dry := fs.Bool("dry", false, "Print resolved command without executing")
	asJSON := fs.Bool("json", false, "Output JSON")
	envFile := fs.String("env-file", "", "Optional .env file to load before running")
	force := fs.Bool("force", false, "Overwrite existing .runx.json on init")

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

	var flagsOnly []string
	var positional []string
	for i := 0; i < len(flagAndTask); i++ {
		a := flagAndTask[i]
		if a == "--dir" || a == "-dir" || a == "--stack" || a == "-stack" || a == "--env-file" || a == "-env-file" {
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

	mergedEnv := mergeEnv(res.Dir, res.Env, *envFile)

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

	sub := positional[0]
	switch sub {
	case "doctor":
		return cmdDoctor(res, *asJSON, deps)
	case "init":
		return cmdInit(res, *force, deps)
	case "which":
		if len(positional) < 2 {
			fmt.Fprintln(deps.Stderr, "Usage: runx which <task> [--stack NAME]")
			return 2
		}
		return cmdWhich(res, positional[1], *stack, *asJSON, deps)
	case "auto", "go":
		task, ok := detect.PickAutoTask(res, *stack)
		if !ok {
			fmt.Fprintf(deps.Stderr, "runx: could not determine default task in %s\n", res.Dir)
			return 1
		}
		return executeTask(res.Dir, task, extraArgs, mergedEnv, *dry, *asJSON, deps)
	case "verify":
		if explicit, ok := detect.Resolve(res, "verify", *stack); ok {
			return executeTask(res.Dir, explicit, extraArgs, mergedEnv, *dry, *asJSON, deps)
		}
		return cmdVerify(res, *stack, mergedEnv, *dry, *asJSON, deps)
	}

	task, ok := detect.Resolve(res, sub, *stack)
	if !ok {
		fmt.Fprintf(deps.Stderr, "runx: no task %q found in %s\n", sub, res.Dir)
		return 1
	}
	return executeTask(res.Dir, task, extraArgs, mergedEnv, *dry, *asJSON, deps)
}

func executeTask(dir string, task detect.Task, extraArgs []string, env map[string]string, dry, asJSON bool, deps Deps) int {
	fullArgs := append(append([]string{}, task.Args...), extraArgs...)
	if asJSON {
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
		if dry {
			return 0
		}
	}

	if dry {
		if !asJSON {
			fmt.Fprintln(deps.Stdout, strings.Join(fullArgs, " "))
		}
		return 0
	}

	if !asJSON {
		fmt.Fprintf(deps.Stdout, "[runx:%s] %s\n", task.Stack, strings.Join(fullArgs, " "))
	}
	return deps.Exec(dir, fullArgs, env, deps.Stdout, deps.Stderr)
}

func cmdWhich(res detect.Result, taskName, stackFilter string, asJSON bool, deps Deps) int {
	task, ok := detect.Resolve(res, taskName, stackFilter)
	if !ok {
		fmt.Fprintf(deps.Stderr, "runx: no task %q found in %s\n", taskName, res.Dir)
		return 1
	}
	if asJSON {
		enc := json.NewEncoder(deps.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(task)
		return 0
	}
	fmt.Fprintf(deps.Stdout, "task:    %s\nstack:   %s\nsource:  %s\ncommand: %s\n", task.Name, task.Stack, task.Source, task.CommandString())
	return 0
}

func cmdVerify(res detect.Result, stackFilter string, env map[string]string, dry, asJSON bool, deps Deps) int {
	var pipeline []detect.Task
	seenCmd := make(map[string]bool)
	for _, step := range []string{"lint", "typecheck", "test", "build"} {
		if t, ok := detect.Resolve(res, step, stackFilter); ok {
			cmdStr := t.CommandString()
			if !seenCmd[cmdStr] {
				seenCmd[cmdStr] = true
				pipeline = append(pipeline, t)
			}
		}
	}
	if len(pipeline) == 0 {
		fmt.Fprintf(deps.Stderr, "runx: no lint/typecheck/test/build tasks found in %s\n", res.Dir)
		return 1
	}

	if dry && asJSON {
		enc := json.NewEncoder(deps.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(pipeline)
		return 0
	}

	for _, t := range pipeline {
		if code := executeTask(res.Dir, t, nil, env, dry, false, deps); code != 0 {
			return code
		}
	}
	return 0
}

func cmdDoctor(res detect.Result, asJSON bool, deps Deps) int {
	type toolCheck struct {
		Tool   string `json:"tool"`
		Status string `json:"status"`
		Path   string `json:"path,omitempty"`
	}

	toolSet := make(map[string]bool)
	for _, t := range res.Tasks {
		if len(t.Args) > 0 {
			toolSet[t.Args[0]] = true
		}
	}
	tools := make([]string, 0, len(toolSet))
	for k := range toolSet {
		tools = append(tools, k)
	}
	sort.Strings(tools)

	var checks []toolCheck
	missing := 0
	for _, tool := range tools {
		path, err := deps.LookPath(tool)
		if err != nil {
			// Also allow repo-local paths (e.g. .venv\Scripts\python.exe or ./gradlew)
			if _, statErr := os.Stat(tool); statErr == nil {
				checks = append(checks, toolCheck{Tool: tool, Status: "ok", Path: tool})
				continue
			}
			missing++
			checks = append(checks, toolCheck{Tool: tool, Status: "missing"})
			continue
		}
		checks = append(checks, toolCheck{Tool: tool, Status: "ok", Path: path})
	}

	if asJSON {
		enc := json.NewEncoder(deps.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(checks)
	} else {
		if len(checks) == 0 {
			fmt.Fprintln(deps.Stdout, "No project tools detected.")
			return 0
		}
		for _, c := range checks {
			if c.Status == "ok" {
				fmt.Fprintf(deps.Stdout, "[OK]      %s -> %s\n", c.Tool, c.Path)
			} else {
				fmt.Fprintf(deps.Stdout, "[MISSING] %s (not found in PATH)\n", c.Tool)
			}
		}
	}
	if missing > 0 {
		return 1
	}
	return 0
}

func cmdInit(res detect.Result, force bool, deps Deps) int {
	target := filepath.Join(res.Dir, ".runx.json")
	if !force {
		if _, err := os.Stat(target); err == nil {
			fmt.Fprintf(deps.Stderr, "runx: %s already exists (use --force to overwrite)\n", target)
			return 1
		}
	}

	tasksMap := make(map[string][]string)
	for _, name := range []string{"dev", "run", "test", "build", "lint", "fmt", "install"} {
		if t, ok := detect.Resolve(res, name, ""); ok {
			if _, exists := tasksMap[t.Name]; !exists {
				tasksMap[t.Name] = t.Args
			}
		}
	}
	defTask := ""
	if t, ok := detect.PickAutoTask(res, ""); ok {
		defTask = t.Name
	}

	payload := struct {
		Default string              `json:"default,omitempty"`
		Tasks   map[string][]string `json:"tasks"`
	}{
		Default: defTask,
		Tasks:   tasksMap,
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fmt.Fprintf(deps.Stderr, "runx: %v\n", err)
		return 1
	}
	if err := os.WriteFile(target, append(raw, '\n'), 0o644); err != nil {
		fmt.Fprintf(deps.Stderr, "runx: %v\n", err)
		return 1
	}
	fmt.Fprintf(deps.Stdout, "Created %s\n", target)
	return 0
}

func mergeEnv(dir string, cfgEnv map[string]string, envFile string) map[string]string {
	out := make(map[string]string)
	if envFile != "" {
		p := envFile
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if raw, err := os.ReadFile(p); err == nil {
			for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || strings.HasPrefix(trimmed, "#") {
					continue
				}
				trimmed = strings.TrimPrefix(trimmed, "export ")
				k, v, ok := strings.Cut(trimmed, "=")
				if !ok {
					continue
				}
				k = strings.TrimSpace(k)
				v = strings.Trim(strings.TrimSpace(v), `"'`)
				if k != "" {
					out[k] = v
				}
			}
		}
	}
	for k, v := range cfgEnv {
		out[k] = v
	}
	return out
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `runx - universal on-demand project runner across Node, Go, Python, Rust, .NET, Java, PHP, Ruby, Make, Just, Task, and Docker

Usage:
  runx [ls] [--dir PATH] [--stack NAME] [--json]
  runx auto [--dir PATH] [--stack NAME] [--dry]
  runx <task> [--dir PATH] [--stack NAME] [--dry] [--env-file .env] [--json] [-- <extra_args...>]
  runx verify [--dir PATH] [--stack NAME] [--dry]
  runx which <task> [--stack NAME] [--json]
  runx doctor [--dir PATH] [--json]
  runx init [--dir PATH] [--force]
  runx --version

Examples:
  runx              # list all detected stacks and tasks
  runx auto         # smart-pick and run the primary entrypoint (dev/start/run/test)
  runx verify       # run lint -> typecheck -> test -> build in sequence
  runx which dev    # show which command 'runx dev' resolves to
  runx doctor       # check that required runtimes are installed in PATH
  runx init         # generate a .runx.json from auto-detected tasks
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
