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

var (
	makeTargetRe = regexp.MustCompile(`^([A-Za-z0-9_.-]+)\s*:([^=]|$)`)
	justTargetRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*)\s*(?:[^:=]*)?:`)
	taskYamlRe   = regexp.MustCompile(`^  ([A-Za-z0-9_.-]+):\s*$`)
)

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
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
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
			Name:     target,
			Stack:    "make",
			Source:   mkName,
			Args:     []string{"make", target},
			Priority: 75,
		})
	}
	return tasks, len(tasks) > 0
}

func detectJustfile(dir string) ([]Task, bool) {
	var jName string
	for _, candidate := range []string{"justfile", "Justfile", ".justfile"} {
		if fileExists(filepath.Join(dir, candidate)) {
			jName = candidate
			break
		}
	}
	if jName == "" {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, jName))
	if err != nil {
		return nil, false
	}

	seen := make(map[string]bool)
	var tasks []Task
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") ||
			strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "set ") || strings.Contains(line, ":=") {
			continue
		}
		m := justTargetRe.FindStringSubmatch(line)
		if len(m) < 2 {
			continue
		}
		target := m[1]
		if seen[target] {
			continue
		}
		seen[target] = true
		tasks = append(tasks, Task{
			Name:     target,
			Stack:    "just",
			Source:   jName,
			Args:     []string{"just", target},
			Priority: 85,
		})
	}
	return tasks, len(tasks) > 0
}

func detectTaskfile(dir string) ([]Task, bool) {
	var tName string
	for _, candidate := range []string{"Taskfile.yml", "Taskfile.yaml", "taskfile.yml"} {
		if fileExists(filepath.Join(dir, candidate)) {
			tName = candidate
			break
		}
	}
	if tName == "" {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, tName))
	if err != nil {
		return nil, false
	}

	inTasks := false
	seen := make(map[string]bool)
	var tasks []Task
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "tasks:" {
			inTasks = true
			continue
		}
		if inTasks && len(line) > 0 && line[0] != ' ' && line[0] != '\t' && line[0] != '#' {
			inTasks = false
		}
		if !inTasks {
			continue
		}
		if m := taskYamlRe.FindStringSubmatch(line); len(m) >= 2 {
			target := m[1]
			if !seen[target] {
				seen[target] = true
				tasks = append(tasks, Task{
					Name:     target,
					Stack:    "task",
					Source:   tName,
					Args:     []string{"task", target},
					Priority: 85,
				})
			}
		}
	}
	return tasks, len(tasks) > 0
}

func detectDotnet(dir string) ([]Task, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	var source string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".sln" || ext == ".csproj" || ext == ".fsproj" {
			source = e.Name()
			break
		}
	}
	if source == "" {
		return nil, false
	}
	return []Task{
		{Name: "run", Stack: "dotnet", Source: source, Args: []string{"dotnet", "run"}, Priority: 60},
		{Name: "watch", Stack: "dotnet", Source: source, Args: []string{"dotnet", "watch"}, Priority: 58},
		{Name: "test", Stack: "dotnet", Source: source, Args: []string{"dotnet", "test"}, Priority: 60},
		{Name: "build", Stack: "dotnet", Source: source, Args: []string{"dotnet", "build"}, Priority: 60},
		{Name: "restore", Stack: "dotnet", Source: source, Args: []string{"dotnet", "restore"}, Priority: 55},
		{Name: "clean", Stack: "dotnet", Source: source, Args: []string{"dotnet", "clean"}, Priority: 50},
	}, true
}

func detectJava(dir string) ([]Task, bool) {
	if fileExists(filepath.Join(dir, "build.gradle")) || fileExists(filepath.Join(dir, "build.gradle.kts")) {
		gradle := "gradle"
		if runtime.GOOS == "windows" && fileExists(filepath.Join(dir, "gradlew.bat")) {
			gradle = ".\\gradlew.bat"
		} else if fileExists(filepath.Join(dir, "gradlew")) {
			gradle = "./gradlew"
		}
		src := "build.gradle"
		if fileExists(filepath.Join(dir, "build.gradle.kts")) {
			src = "build.gradle.kts"
		}
		return []Task{
			{Name: "run", Stack: "java", Source: src, Args: []string{gradle, "run"}, Priority: 60},
			{Name: "test", Stack: "java", Source: src, Args: []string{gradle, "test"}, Priority: 60},
			{Name: "build", Stack: "java", Source: src, Args: []string{gradle, "build"}, Priority: 60},
			{Name: "clean", Stack: "java", Source: src, Args: []string{gradle, "clean"}, Priority: 50},
		}, true
	}
	if fileExists(filepath.Join(dir, "pom.xml")) {
		mvn := "mvn"
		if runtime.GOOS == "windows" && fileExists(filepath.Join(dir, "mvnw.cmd")) {
			mvn = ".\\mvnw.cmd"
		} else if fileExists(filepath.Join(dir, "mvnw")) {
			mvn = "./mvnw"
		}
		return []Task{
			{Name: "test", Stack: "java", Source: "pom.xml", Args: []string{mvn, "test"}, Priority: 60},
			{Name: "build", Stack: "java", Source: "pom.xml", Args: []string{mvn, "package"}, Priority: 60},
			{Name: "clean", Stack: "java", Source: "pom.xml", Args: []string{mvn, "clean"}, Priority: 50},
		}, true
	}
	return nil, false
}

func detectPHP(dir string) ([]Task, bool) {
	hasComposer := fileExists(filepath.Join(dir, "composer.json"))
	hasArtisan := fileExists(filepath.Join(dir, "artisan"))
	if !hasComposer && !hasArtisan {
		return nil, false
	}

	var tasks []Task
	if hasArtisan {
		tasks = append(tasks,
			Task{Name: "dev", Stack: "php", Source: "artisan", Args: []string{"php", "artisan", "serve"}, Priority: 62},
			Task{Name: "test", Stack: "php", Source: "artisan", Args: []string{"php", "artisan", "test"}, Priority: 60},
		)
	}
	if hasComposer {
		if raw, err := os.ReadFile(filepath.Join(dir, "composer.json")); err == nil {
			var comp struct {
				Scripts map[string]any `json:"scripts"`
			}
			if json.Unmarshal(raw, &comp) == nil {
				keys := make([]string, 0, len(comp.Scripts))
				for k := range comp.Scripts {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					tasks = append(tasks, Task{Name: k, Stack: "php", Source: "composer.json", Args: []string{"composer", "run-script", k}, Priority: 58})
				}
			}
		}
		tasks = append(tasks, Task{Name: "install", Stack: "php", Source: "composer.json", Args: []string{"composer", "install"}, Priority: 55})
	}
	return tasks, len(tasks) > 0
}

func detectRuby(dir string) ([]Task, bool) {
	if !fileExists(filepath.Join(dir, "Gemfile")) {
		return nil, false
	}
	tasks := []Task{
		{Name: "install", Stack: "ruby", Source: "Gemfile", Args: []string{"bundle", "install"}, Priority: 55},
	}
	if fileExists(filepath.Join(dir, "bin", "rails")) {
		tasks = append(tasks,
			Task{Name: "dev", Stack: "ruby", Source: "bin/rails", Args: []string{"bundle", "exec", "rails", "server"}, Priority: 60},
			Task{Name: "test", Stack: "ruby", Source: "bin/rails", Args: []string{"bundle", "exec", "rails", "test"}, Priority: 60},
		)
	} else if dirExists(filepath.Join(dir, "spec")) {
		tasks = append(tasks, Task{Name: "test", Stack: "ruby", Source: "spec/", Args: []string{"bundle", "exec", "rspec"}, Priority: 60})
	} else if fileExists(filepath.Join(dir, "Rakefile")) {
		tasks = append(tasks, Task{Name: "test", Stack: "ruby", Source: "Rakefile", Args: []string{"bundle", "exec", "rake"}, Priority: 55})
	}
	return tasks, true
}

func detectDocker(dir string) ([]Task, bool) {
	var composeFile string
	for _, cand := range []string{"compose.yml", "compose.yaml", "docker-compose.yml", "docker-compose.yaml"} {
		if fileExists(filepath.Join(dir, cand)) {
			composeFile = cand
			break
		}
	}

	var tasks []Task
	if composeFile != "" {
		tasks = append(tasks,
			Task{Name: "up", Stack: "docker", Source: composeFile, Args: []string{"docker", "compose", "up"}, Priority: 40},
			Task{Name: "down", Stack: "docker", Source: composeFile, Args: []string{"docker", "compose", "down"}, Priority: 40},
			Task{Name: "logs", Stack: "docker", Source: composeFile, Args: []string{"docker", "compose", "logs", "-f"}, Priority: 40},
			Task{Name: "build", Stack: "docker", Source: composeFile, Args: []string{"docker", "compose", "build"}, Priority: 35},
		)
	} else if fileExists(filepath.Join(dir, "Dockerfile")) {
		tag := strings.ToLower(filepath.Base(dir))
		tasks = append(tasks,
			Task{Name: "build", Stack: "docker", Source: "Dockerfile", Args: []string{"docker", "build", "-t", tag, "."}, Priority: 35},
		)
	}
	return tasks, len(tasks) > 0
}
