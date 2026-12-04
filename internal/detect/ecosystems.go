package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type runxFile struct {
	Default string            `json:"default"`
	Env     map[string]string `json:"env"`
	Tasks   map[string]any    `json:"tasks"`
}

func detectRunxConfig(dir string) (runxFile, []Task, bool) {
	for _, name := range []string{".runx.json", "runx.json"} {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}

		// Support structured format {"default": "...", "env": {...}, "tasks": {...}}
		// as well as flat format {"dev": "...", "test": ["go", "test", "./..."]}
		var structured runxFile
		if json.Unmarshal(data, &structured) == nil && len(structured.Tasks) > 0 {
			tasks := parseTaskMap(structured.Tasks, name, 100)
			if len(tasks) > 0 {
				return structured, tasks, true
			}
		}

		var flat map[string]any
		if json.Unmarshal(data, &flat) == nil && len(flat) > 0 {
			delete(flat, "default")
			delete(flat, "env")
			delete(flat, "tasks")
			tasks := parseTaskMap(flat, name, 100)
			if len(tasks) > 0 {
				return structured, tasks, true
			}
		}
	}
	return runxFile{}, nil, false
}

func parseTaskMap(raw map[string]any, source string, prio int) []Task {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var tasks []Task
	for _, k := range keys {
		switch v := raw[k].(type) {
		case string:
			if fields := strings.Fields(v); len(fields) > 0 {
				tasks = append(tasks, Task{Name: k, Stack: "runx", Source: source, Args: fields, Priority: prio})
			}
		case []any:
			var arr []string
			for _, item := range v {
				if s, ok := item.(string); ok && s != "" {
					arr = append(arr, s)
				}
			}
			if len(arr) > 0 {
				tasks = append(tasks, Task{Name: k, Stack: "runx", Source: source, Args: arr, Priority: prio})
			}
		}
	}
	return tasks
}

func detectNode(dir string) ([]Task, bool) {
	pkgPath := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return nil, false
	}
	var pkg struct {
		PackageManager  string            `json:"packageManager"`
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil, false
	}

	pm := "npm"
	switch {
	case strings.HasPrefix(pkg.PackageManager, "pnpm@") || fileExists(filepath.Join(dir, "pnpm-lock.yaml")):
		pm = "pnpm"
	case strings.HasPrefix(pkg.PackageManager, "yarn@") || fileExists(filepath.Join(dir, "yarn.lock")):
		pm = "yarn"
	case strings.HasPrefix(pkg.PackageManager, "bun@") || fileExists(filepath.Join(dir, "bun.lockb")) || fileExists(filepath.Join(dir, "bun.lock")):
		pm = "bun"
	}

	var tasks []Task
	seen := make(map[string]bool)

	keys := make([]string, 0, len(pkg.Scripts))
	for k := range pkg.Scripts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, name := range keys {
		seen[name] = true
		var args []string
		if pm == "npm" && (name == "test" || name == "start") {
			args = []string{"npm", name}
		} else {
			args = []string{pm, "run", name}
		}
		tasks = append(tasks, Task{
			Name:     name,
			Stack:    "node",
			Source:   "package.json (" + pm + ")",
			Args:     args,
			Priority: 60,
		})
	}

	hasDep := func(name string) bool {
		_, a := pkg.Dependencies[name]
		_, b := pkg.DevDependencies[name]
		return a || b
	}

	npx := "npx"
	if pm == "pnpm" {
		npx = "pnpm"
	} else if pm == "bun" {
		npx = "bunx"
	}

	// Smart fallbacks if package.json scripts didn't define them
	if !seen["install"] {
		installArgs := []string{pm, "install"}
		if pm == "npm" && fileExists(filepath.Join(dir, "package-lock.json")) {
			installArgs = []string{"npm", "ci"}
		}
		tasks = append(tasks, Task{Name: "install", Stack: "node", Source: "package.json (" + pm + ")", Args: installArgs, Priority: 50})
	}
	if !seen["typecheck"] && (hasDep("typescript") || fileExists(filepath.Join(dir, "tsconfig.json"))) {
		tasks = append(tasks, Task{Name: "typecheck", Stack: "node", Source: "tsconfig.json", Args: []string{npx, "tsc", "--noEmit"}, Priority: 50})
	}
	if !seen["dev"] && !seen["start"] {
		switch {
		case hasDep("next"):
			tasks = append(tasks, Task{Name: "dev", Stack: "node", Source: "package.json (next)", Args: []string{npx, "next", "dev"}, Priority: 50})
		case hasDep("vite"):
			tasks = append(tasks, Task{Name: "dev", Stack: "node", Source: "package.json (vite)", Args: []string{npx, "vite"}, Priority: 50})
		case hasDep("astro"):
			tasks = append(tasks, Task{Name: "dev", Stack: "node", Source: "package.json (astro)", Args: []string{npx, "astro", "dev"}, Priority: 50})
		}
	}
	if !seen["lint"] && fileExists(filepath.Join(dir, "biome.json")) {
		tasks = append(tasks, Task{Name: "lint", Stack: "node", Source: "biome.json", Args: []string{npx, "biome", "check", "."}, Priority: 50})
	}
	if !seen["test"] {
		if hasDep("vitest") {
			tasks = append(tasks, Task{Name: "test", Stack: "node", Source: "package.json (vitest)", Args: []string{npx, "vitest", "run"}, Priority: 50})
		} else if hasDep("jest") {
			tasks = append(tasks, Task{Name: "test", Stack: "node", Source: "package.json (jest)", Args: []string{npx, "jest"}, Priority: 50})
		}
	}

	return tasks, true
}

func detectGo(dir string) ([]Task, bool) {
	if !fileExists(filepath.Join(dir, "go.mod")) {
		return nil, false
	}

	runTarget := ""
	if fileExists(filepath.Join(dir, "main.go")) {
		runTarget = "."
	}
	var cmdBins []string
	if entries, err := os.ReadDir(filepath.Join(dir, "cmd")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				cmdBins = append(cmdBins, e.Name())
			}
		}
	}
	sort.Strings(cmdBins)

	folderName := filepath.Base(dir)
	if runTarget == "" && len(cmdBins) > 0 {
		runTarget = "./cmd/" + cmdBins[0]
		for _, bin := range cmdBins {
			if strings.EqualFold(bin, folderName) {
				runTarget = "./cmd/" + bin
				break
			}
		}
	}

	var tasks []Task
	if runTarget != "" {
		tasks = append(tasks, Task{Name: "run", Stack: "go", Source: "go.mod", Args: []string{"go", "run", runTarget}, Priority: 60})
	}
	for _, bin := range cmdBins {
		if len(cmdBins) > 1 {
			tasks = append(tasks, Task{Name: "run:" + bin, Stack: "go", Source: "cmd/" + bin, Args: []string{"go", "run", "./cmd/" + bin}, Priority: 55})
		}
	}

	tasks = append(tasks,
		Task{Name: "test", Stack: "go", Source: "go.mod", Args: []string{"go", "test", "./..."}, Priority: 60},
		Task{Name: "race", Stack: "go", Source: "go.mod", Args: []string{"go", "test", "-race", "./..."}, Priority: 55},
		Task{Name: "build", Stack: "go", Source: "go.mod", Args: []string{"go", "build", "./..."}, Priority: 60},
		Task{Name: "fmt", Stack: "go", Source: "go.mod", Args: []string{"gofmt", "-w", "."}, Priority: 60},
		Task{Name: "install", Stack: "go", Source: "go.mod", Args: []string{"go", "mod", "download"}, Priority: 55},
		Task{Name: "tidy", Stack: "go", Source: "go.mod", Args: []string{"go", "mod", "tidy"}, Priority: 55},
		Task{Name: "clean", Stack: "go", Source: "go.mod", Args: []string{"go", "clean"}, Priority: 55},
	)

	if fileExists(filepath.Join(dir, ".golangci.yml")) || fileExists(filepath.Join(dir, ".golangci.yaml")) {
		tasks = append(tasks, Task{Name: "lint", Stack: "go", Source: ".golangci.yml", Args: []string{"golangci-lint", "run"}, Priority: 62})
	} else {
		tasks = append(tasks, Task{Name: "lint", Stack: "go", Source: "go.mod", Args: []string{"go", "vet", "./..."}, Priority: 60})
	}

	return tasks, true
}

var fastapiRe = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*FastAPI\s*\(`)

func detectPython(dir string) ([]Task, bool) {
	hasPyproject := fileExists(filepath.Join(dir, "pyproject.toml"))
	hasReqs := fileExists(filepath.Join(dir, "requirements.txt"))
	hasManage := fileExists(filepath.Join(dir, "manage.py"))
	if !hasPyproject && !hasReqs && !hasManage {
		return nil, false
	}

	source := "pyproject.toml"
	if !hasPyproject && hasReqs {
		source = "requirements.txt"
	} else if !hasPyproject && hasManage {
		source = "manage.py"
	}

	pyExe := "python"
	for _, venvDir := range []string{".venv", "venv"} {
		candidate := filepath.Join(dir, venvDir, "bin", "python")
		if runtime.GOOS == "windows" {
			candidate = filepath.Join(dir, venvDir, "Scripts", "python.exe")
		}
		if fileExists(candidate) {
			pyExe = candidate
			break
		}
	}

	var prefix []string
	var installArgs []string
	switch {
	case fileExists(filepath.Join(dir, "uv.lock")):
		prefix = []string{"uv", "run"}
		installArgs = []string{"uv", "sync"}
	case fileExists(filepath.Join(dir, "poetry.lock")):
		prefix = []string{"poetry", "run"}
		installArgs = []string{"poetry", "install"}
	default:
		prefix = []string{pyExe, "-m"}
		if hasReqs {
			installArgs = []string{pyExe, "-m", "pip", "install", "-r", "requirements.txt"}
		} else if hasPyproject {
			installArgs = []string{pyExe, "-m", "pip", "install", "-e", "."}
		}
	}

	makeArgs := func(tool string, rest ...string) []string {
		out := make([]string, 0, len(prefix)+1+len(rest))
		out = append(out, prefix...)
		out = append(out, tool)
		out = append(out, rest...)
		return out
	}

	var tasks []Task
	if hasManage {
		tasks = append(tasks,
			Task{Name: "dev", Stack: "python", Source: "manage.py", Args: []string{pyExe, "manage.py", "runserver"}, Priority: 65},
			Task{Name: "test", Stack: "python", Source: "manage.py", Args: []string{pyExe, "manage.py", "test"}, Priority: 62},
		)
	}

	pyprojectText := ""
	if hasPyproject {
		if raw, err := os.ReadFile(filepath.Join(dir, "pyproject.toml")); err == nil {
			pyprojectText = string(raw)
		}
	}

	if strings.Contains(pyprojectText, "fastapi") || strings.Contains(pyprojectText, "uvicorn") {
		if modApp := findFastAPIEntrypoint(dir); modApp != "" {
			tasks = append(tasks, Task{Name: "dev", Stack: "python", Source: source, Args: makeArgs("uvicorn", modApp, "--reload"), Priority: 60})
		}
	} else if strings.Contains(pyprojectText, "streamlit") {
		for _, cand := range []string{"app.py", "main.py", "streamlit_app.py"} {
			if fileExists(filepath.Join(dir, cand)) {
				tasks = append(tasks, Task{Name: "dev", Stack: "python", Source: cand, Args: makeArgs("streamlit", "run", cand), Priority: 60})
				break
			}
		}
	} else {
		for _, cand := range []string{"main.py", "app.py", "run.py"} {
			if fileExists(filepath.Join(dir, cand)) {
				tasks = append(tasks, Task{Name: "run", Stack: "python", Source: cand, Args: []string{pyExe, cand}, Priority: 55})
				break
			}
		}
	}

	if dirExists(filepath.Join(dir, "tests")) || strings.Contains(pyprojectText, "pytest") {
		tasks = append(tasks, Task{Name: "test", Stack: "python", Source: source, Args: makeArgs("pytest"), Priority: 60})
	} else {
		tasks = append(tasks, Task{Name: "test", Stack: "python", Source: source, Args: []string{pyExe, "-m", "unittest", "discover"}, Priority: 50})
	}

	tasks = append(tasks,
		Task{Name: "lint", Stack: "python", Source: source, Args: makeArgs("ruff", "check", "."), Priority: 55},
		Task{Name: "fmt", Stack: "python", Source: source, Args: makeArgs("ruff", "format", "."), Priority: 55},
	)

	if strings.Contains(pyprojectText, "mypy") {
		tasks = append(tasks, Task{Name: "typecheck", Stack: "python", Source: source, Args: makeArgs("mypy", "."), Priority: 55})
	} else if strings.Contains(pyprojectText, "pyright") {
		tasks = append(tasks, Task{Name: "typecheck", Stack: "python", Source: source, Args: makeArgs("pyright"), Priority: 55})
	}

	if len(installArgs) > 0 {
		tasks = append(tasks, Task{Name: "install", Stack: "python", Source: source, Args: installArgs, Priority: 55})
	}

	return tasks, true
}

func findFastAPIEntrypoint(dir string) string {
	candidates := []struct {
		rel string
		mod string
	}{
		{"main.py", "main"},
		{"app.py", "app"},
		{filepath.Join("app", "main.py"), "app.main"},
		{filepath.Join("src", "main.py"), "src.main"},
		{filepath.Join("src", "app.py"), "src.app"},
	}
	for _, c := range candidates {
		raw, err := os.ReadFile(filepath.Join(dir, c.rel))
		if err != nil {
			continue
		}
		if m := fastapiRe.FindSubmatch(raw); len(m) >= 2 {
			return c.mod + ":" + string(m[1])
		}
	}
	return "main:app"
}

func detectRust(dir string) ([]Task, bool) {
	cargoPath := filepath.Join(dir, "Cargo.toml")
	raw, err := os.ReadFile(cargoPath)
	if err != nil {
		return nil, false
	}
	cargoText := string(raw)
	isBin := fileExists(filepath.Join(dir, "src", "main.rs")) || strings.Contains(cargoText, "[[bin]]")

	var tasks []Task
	if isBin {
		tasks = append(tasks, Task{Name: "run", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "run"}, Priority: 60})
	}
	tasks = append(tasks,
		Task{Name: "test", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "test"}, Priority: 60},
		Task{Name: "build", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "build"}, Priority: 60},
		Task{Name: "release", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "build", "--release"}, Priority: 55},
		Task{Name: "check", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "check"}, Priority: 60},
		Task{Name: "lint", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "clippy"}, Priority: 60},
		Task{Name: "fmt", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "fmt"}, Priority: 60},
		Task{Name: "doc", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "doc", "--no-deps"}, Priority: 50},
		Task{Name: "clean", Stack: "rust", Source: "Cargo.toml", Args: []string{"cargo", "clean"}, Priority: 50},
	)
	return tasks, true
}
