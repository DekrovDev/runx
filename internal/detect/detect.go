package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Task represents a single runnable command for a detected ecosystem.
type Task struct {
	Name   string   `json:"name"`
	Stack  string   `json:"stack"`
	Source string   `json:"source"`
	Args   []string `json:"args"`
}

// CommandString returns the shell-friendly representation of Args.
func (t Task) CommandString() string {
	return strings.Join(t.Args, " ")
}

// Result holds all detected stacks and tasks for a directory.
type Result struct {
	Dir    string   `json:"dir"`
	Stacks []string `json:"stacks"`
	Tasks  []Task   `json:"tasks"`
}

var makeTargetRe = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*:([^=]|$)`)

// Scan inspects dir and returns all detected stacks and runnable tasks.
func Scan(dir string) (Result, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	res := Result{Dir: absDir}
	addStack := func(name string) {
		for _, s := range res.Stacks {
			if s == name {
				return
			}
		}
		res.Stacks = append(res.Stacks, name)
	}

	if tasks, ok := detectRunxConfig(absDir); ok {
		addStack("runx")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, stack, ok := detectNode(absDir); ok {
		addStack(stack)
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectGo(absDir); ok {
		addStack("go")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectPython(absDir); ok {
		addStack("python")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectRust(absDir); ok {
		addStack("rust")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectMakefile(absDir); ok {
		addStack("make")
		res.Tasks = append(res.Tasks, tasks...)
	}

	return res, nil
}

// Resolve finds the best matching task for taskName (optionally filtered by stack).
func Resolve(res Result, taskName, stackFilter string) (Task, bool) {
	needle := strings.ToLower(strings.TrimSpace(taskName))
	stackNeedle := strings.ToLower(strings.TrimSpace(stackFilter))

	for _, t := range res.Tasks {
		if stackNeedle != "" && strings.ToLower(t.Stack) != stackNeedle {
			continue
		}
		if strings.ToLower(t.Name) == needle {
			return t, true
		}
	}

	// Common aliases: `dev` <-> `run` <-> `start`, `lint` <-> `check`
	aliases := map[string][]string{
		"dev":   {"start", "run", "serve"},
		"run":   {"dev", "start"},
		"start": {"dev", "run"},
		"lint":  {"check", "vet"},
		"check": {"lint", "vet"},
	}
	for _, alt := range aliases[needle] {
		for _, t := range res.Tasks {
			if stackNeedle != "" && strings.ToLower(t.Stack) != stackNeedle {
				continue
			}
			if strings.ToLower(t.Name) == alt {
				return t, true
			}
		}
	}

	return Task{}, false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func detectRunxConfig(dir string) ([]Task, bool) {
	for _, name := range []string{".runx.json", "runx.json"} {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(data, &raw) != nil {
			continue
		}
		var keys []string
		for k := range raw {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		var tasks []Task
		for _, k := range keys {
			var arr []string
			if json.Unmarshal(raw[k], &arr) == nil && len(arr) > 0 {
				tasks = append(tasks, Task{Name: k, Stack: "runx", Source: name, Args: arr})
				continue
			}
			var str string
			if json.Unmarshal(raw[k], &str) == nil && strings.TrimSpace(str) != "" {
				tasks = append(tasks, Task{Name: k, Stack: "runx", Source: name, Args: strings.Fields(str)})
			}
		}
		if len(tasks) > 0 {
			return tasks, true
		}
	}
	return nil, false
}

func detectNode(dir string) ([]Task, string, bool) {
	pkgPath := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return nil, "", false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil, "", false
	}

	pm := "npm"
	if fileExists(filepath.Join(dir, "pnpm-lock.yaml")) {
		pm = "pnpm"
	} else if fileExists(filepath.Join(dir, "yarn.lock")) {
		pm = "yarn"
	} else if fileExists(filepath.Join(dir, "bun.lockb")) || fileExists(filepath.Join(dir, "bun.lock")) {
		pm = "bun"
	}

	keys := make([]string, 0, len(pkg.Scripts))
	for k := range pkg.Scripts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	tasks := make([]Task, 0, len(keys))
	for _, name := range keys {
		var args []string
		switch pm {
		case "npm":
			if name == "test" || name == "start" {
				args = []string{"npm", name}
			} else {
				args = []string{"npm", "run", name}
			}
		default:
			args = []string{pm, "run", name}
		}
		tasks = append(tasks, Task{
			Name:   name,
			Stack:  "node",
			Source: "package.json (" + pm + ")",
			Args:   args,
		})
	}
	return tasks, "node", true
}

func detectGo(dir string) ([]Task, bool) {
	if !fileExists(filepath.Join(dir, "go.mod")) {
		return nil, false
	}
	runTarget := "."
	if entries, err := os.ReadDir(filepath.Join(dir, "cmd")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				runTarget = "./cmd/" + e.Name()
				break
			}
		}
	}
	return []Task{
		{Name: "run", Stack: "go", Source: "go.mod", Args: []string{"go", "run", runTarget}},
		{Name: "test", Stack: "go", Source: "go.mod", Args: []string{"go", "test", "./..."}},
		{Name: "build", Stack: "go", Source: "go.mod", Args: []string{"go", "build", "./..."}},
		{Name: "lint", Stack: "go", Source: "go.mod", Args: []string{"go", "vet", "./..."}},
		{Name: "fmt", Stack: "go", Source: "go.mod", Args: []string{"gofmt", "-w", "."}},
	}, true
}

func detectPython(dir string) ([]Task, bool) {
	hasPyproject := fileExists(filepath.Join(dir, "pyproject.toml"))
	hasReqs := fileExists(filepath.Join(dir, "requirements.txt"))
	if !hasPyproject && !hasReqs {
		return nil, false
	}

	source := "pyproject.toml"
	if !hasPyproject {
		source = "requirements.txt"
	}

	prefix := []string{"python", "-m"}
	if fileExists(filepath.Join(dir, "uv.lock")) {
		prefix = []string{"uv", "run"}
	} else if fileExists(filepath.Join(dir, "poetry.lock")) {
		prefix = []string{"poetry", "run"}
	}

	makeArgs := func(tool string, rest ...string) []string {
		out := make([]string, 0, len(prefix)+1+len(rest))
		out = append(out, prefix...)
		out = append(out, tool)
		out = append(out, rest...)
		return out
	}

	tasks := []Task{
		{Name: "test", Stack: "python", Source: source, Args: makeArgs("pytest")},
		{Name: "lint", Stack: "python", Source: source, Args: makeArgs("ruff", "check", ".")},
		{Name: "fmt", Stack: "python", Source: source, Args: makeArgs("ruff", "format", ".")},
	}

	if hasPyproject {
		if raw, err := os.ReadFile(filepath.Join(dir, "pyproject.toml")); err == nil {
			content := string(raw)
			if strings.Contains(content, "fastapi") || strings.Contains(content, "uvicorn") {
				tasks = append([]Task{{Name: "dev", Stack: "python", Source: source, Args: makeArgs("uvicorn", "main:app", "--reload")}}, tasks...)
			}
		}
	}

	return tasks, true
}

func detectRust(dir string) ([]Task, bool) {
	if !fileExists(filepath.Join(dir, "Cargo.toml")) {
		return nil, false
	}
	return []Task{
		{Name: "run", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "run"}},
		{Name: "test", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "test"}},
		{Name: "build", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "build"}},
		{Name: "check", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "check"}},
		{Name: "lint", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "clippy"}},
		{Name: "fmt", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "fmt"}},
	}, true
}

func detectMakefile(dir string) ([]Task, bool) {
	var mkName string
	for _, candidate := range []string{"Makefile", "makefile", "GNUmakefile"} {
		if fileExists(filepath.Join(dir, candidate)) {
			mkName = candidate
			break
		}
	}
	if mkName == "" {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, mkName))
	if err != nil {
		return nil, false
	}

	seen := make(map[string]bool)
	var tasks []Task
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ".") {
			continue
		}
		m := makeTargetRe.FindStringSubmatch(line)
		if len(m) < 2 {
			continue
		}
		target := m[1]
		if seen[target] {
			continue
		}
		seen[target] = true
		tasks = append(tasks, Task{
			Name:   target,
			Stack:  "make",
			Source: mkName,
			Args:   []string{"make", target},
		})
	}
	return tasks, len(tasks) > 0
}
