package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectNodeWithPnpmAndFallbacks(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"dependencies":{"next":"15.0.0"},"devDependencies":{"typescript":"5.0.0"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "pnpm-lock.yaml"), []byte("lockfileVersion: 9\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	devTask, ok := Resolve(res, "dev", "")
	if !ok || devTask.CommandString() != "pnpm next dev" {
		t.Fatalf("unexpected dev task: %+v (ok=%v)", devTask, ok)
	}
	tcTask, ok := Resolve(res, "typecheck", "")
	if !ok || tcTask.CommandString() != "pnpm tsc --noEmit" {
		t.Fatalf("unexpected typecheck task: %+v (ok=%v)", tcTask, ok)
	}
}

func TestDetectGoWithCmdSubdir(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\ngo 1.23\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "cmd", "app"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte("run:\n  timeout: 2m\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	runTask, ok := Resolve(res, "dev", "")
	if !ok || runTask.CommandString() != "go run ./cmd/app" {
		t.Fatalf("unexpected run task: %+v (ok=%v)", runTask, ok)
	}
	lintTask, ok := Resolve(res, "lint", "")
	if !ok || lintTask.CommandString() != "golangci-lint run" {
		t.Fatalf("unexpected lint task: %+v (ok=%v)", lintTask, ok)
	}
}

func TestDetectPythonFastAPIEntrypoint(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"api\"\ndependencies = [\"fastapi\", \"pytest\"]\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "uv.lock"), []byte("version = 1\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "app"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "app", "main.py"), []byte("from fastapi import FastAPI\napi_app = FastAPI()\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	devTask, ok := Resolve(res, "dev", "")
	if !ok || devTask.CommandString() != "uv run uvicorn app.main:api_app --reload" {
		t.Fatalf("unexpected dev task: %+v (ok=%v)", devTask, ok)
	}
	testTask, ok := Resolve(res, "test", "")
	if !ok || testTask.CommandString() != "uv run pytest" {
		t.Fatalf("unexpected test task: %+v (ok=%v)", testTask, ok)
	}
}

func TestDetectRunxStructuredAndExtraEcosystems(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".runx.json"), []byte(`{"default":"serve","env":{"PORT":"9000"},"tasks":{"serve":["go","run","."]}}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "justfile"), []byte("deploy:\n\techo deploying\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services:\n  web:\n    image: nginx\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "MyApp.csproj"), []byte("<Project Sdk=\"Microsoft.NET.Sdk\"></Project>\n"), 0o644)

	res, err := Scan(dir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	autoTask, ok := PickAutoTask(res, "")
	if !ok || autoTask.Name != "serve" || autoTask.Stack != "runx" {
		t.Fatalf("unexpected auto task: %+v (ok=%v)", autoTask, ok)
	}
	if res.Env["PORT"] != "9000" {
		t.Fatalf("expected PORT=9000 in Env, got %+v", res.Env)
	}
	if deploy, ok := Resolve(res, "deploy", ""); !ok || deploy.CommandString() != "just deploy" {
		t.Fatalf("unexpected just task: %+v", deploy)
	}
	if up, ok := Resolve(res, "up", "docker"); !ok || up.CommandString() != "docker compose up" {
		t.Fatalf("unexpected docker task: %+v", up)
	}
	if dn, ok := Resolve(res, "test", "dotnet"); !ok || dn.CommandString() != "dotnet test" {
		t.Fatalf("unexpected dotnet task: %+v", dn)
	}
}
