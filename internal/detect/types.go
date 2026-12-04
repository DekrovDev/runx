package detect

import (
	"os"
	"path/filepath"
	"strings"
)

// Task represents a single runnable command for a detected ecosystem.
type Task struct {
	Name        string   `json:"name"`
	Stack       string   `json:"stack"`
	Source      string   `json:"source"`
	Args        []string `json:"args"`
	Description string   `json:"description,omitempty"`
	Priority    int      `json:"priority"`
}

// CommandString returns the shell-friendly representation of Args.
func (t Task) CommandString() string {
	return strings.Join(t.Args, " ")
}

// Result holds all detected stacks and tasks for a directory.
type Result struct {
	Dir         string            `json:"dir"`
	DefaultTask string            `json:"default_task,omitempty"`
	Stacks      []string          `json:"stacks"`
	Env         map[string]string `json:"env,omitempty"`
	Tasks       []Task            `json:"tasks"`
}

// Scan inspects dir and returns all detected stacks and runnable tasks, ordered by priority.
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

	if cfg, tasks, ok := detectRunxConfig(absDir); ok {
		addStack("runx")
		if cfg.Default != "" {
			res.DefaultTask = cfg.Default
		}
		if len(cfg.Env) > 0 {
			res.Env = cfg.Env
		}
		res.Tasks = append(res.Tasks, tasks...)
	}

	// Explicit task runners (high priority)
	if tasks, ok := detectJustfile(absDir); ok {
		addStack("just")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectTaskfile(absDir); ok {
		addStack("task")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectMakefile(absDir); ok {
		addStack("make")
		res.Tasks = append(res.Tasks, tasks...)
	}

	// Language & framework ecosystems
	if tasks, ok := detectNode(absDir); ok {
		addStack("node")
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
	if tasks, ok := detectDotnet(absDir); ok {
		addStack("dotnet")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectJava(absDir); ok {
		addStack("java")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectPHP(absDir); ok {
		addStack("php")
		res.Tasks = append(res.Tasks, tasks...)
	}
	if tasks, ok := detectRuby(absDir); ok {
		addStack("ruby")
		res.Tasks = append(res.Tasks, tasks...)
	}

	// Container / infra (lower priority so `build`/`run` prefers native code unless specified)
	if tasks, ok := detectDocker(absDir); ok {
		addStack("docker")
		res.Tasks = append(res.Tasks, tasks...)
	}

	return res, nil
}

// Resolve finds the best matching task for taskName (optionally filtered by stack).
func Resolve(res Result, taskName, stackFilter string) (Task, bool) {
	needle := strings.ToLower(strings.TrimSpace(taskName))
	stackNeedle := strings.ToLower(strings.TrimSpace(stackFilter))

	matchExact := func(name string) (Task, bool) {
		var best Task
		found := false
		for _, t := range res.Tasks {
			if stackNeedle != "" && strings.ToLower(t.Stack) != stackNeedle {
				continue
			}
			if strings.ToLower(t.Name) == name {
				if !found || t.Priority > best.Priority {
					best = t
					found = true
				}
			}
		}
		return best, found
	}

	if t, ok := matchExact(needle); ok {
		return t, true
	}

	aliases := map[string][]string{
		"dev":       {"start", "serve", "watch", "run", "up"},
		"run":       {"dev", "start", "serve", "up"},
		"start":     {"dev", "run", "serve", "up"},
		"serve":     {"dev", "start", "run"},
		"lint":      {"check", "vet"},
		"check":     {"lint", "typecheck", "vet"},
		"format":    {"fmt"},
		"fmt":       {"format"},
		"install":   {"deps", "setup", "restore", "tidy"},
		"deps":      {"install", "setup", "restore"},
		"setup":     {"install", "deps"},
		"typecheck": {"check", "lint"},
	}

	for _, alt := range aliases[needle] {
		if t, ok := matchExact(alt); ok {
			return t, true
		}
	}

	return Task{}, false
}

// PickAutoTask chooses the smartest default task to run when the user asks for `runx auto` / `runx go`.
func PickAutoTask(res Result, stackFilter string) (Task, bool) {
	if res.DefaultTask != "" {
		if t, ok := Resolve(res, res.DefaultTask, stackFilter); ok {
			return t, true
		}
	}
	for _, candidate := range []string{"dev", "start", "serve", "run", "up", "test", "build"} {
		if t, ok := Resolve(res, candidate, stackFilter); ok {
			return t, true
		}
	}
	if len(res.Tasks) > 0 {
		return res.Tasks[0], true
	}
	return Task{}, false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
