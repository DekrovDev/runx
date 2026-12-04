package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectNodeWithPnpm(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"vite","build":"vite build","test":"vitest"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte("lockfileVersion: 9\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	task, ok := Resolve(res, "dev", "")
	if !ok {
		t.Fatal("expected dev task")
	}
	if task.CommandString() != "pnpm run dev" {
		t.Fatalf("got %q, want %q", task.CommandString(), "pnpm run dev")
	}
}

func TestDetectGoWithCmdSubdir(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\ngo 1.23\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "cmd", "app"), 0o755)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	runTask, ok := Resolve(res, "dev", "")
	if !ok {
		t.Fatal("expected dev alias to resolve to run")
	}
	if runTask.CommandString() != "go run ./cmd/app" {
		t.Fatalf("got %q, want %q", runTask.CommandString(), "go run ./cmd/app")
	}
}

func TestDetectPythonWithUv(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"api\"\ndependencies = [\"fastapi\"]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "uv.lock"), []byte("version = 1\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	testTask, ok := Resolve(res, "test", "")
	if !ok || testTask.CommandString() != "uv run pytest" {
		t.Fatalf("unexpected test task: %+v (ok=%v)", testTask, ok)
	}
	devTask, ok := Resolve(res, "dev", "")
	if !ok || devTask.CommandString() != "uv run uvicorn main:app --reload" {
		t.Fatalf("unexpected dev task: %+v (ok=%v)", devTask, ok)
	}
}

func TestDetectRunxOverrideAndMakefile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".runx.json"), []byte(`{"dev":"air -c .air.toml"}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "Makefile"), []byte("build:\n\tgo build .\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	devTask, ok := Resolve(res, "dev", "")
	if !ok || devTask.Stack != "runx" || devTask.CommandString() != "air -c .air.toml" {
		t.Fatalf("unexpected runx task: %+v", devTask)
	}
	buildTask, ok := Resolve(res, "build", "make")
	if !ok || buildTask.CommandString() != "make build" {
		t.Fatalf("unexpected make task: %+v", buildTask)
	}
}
