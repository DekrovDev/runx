package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDryRunExtraArgsAndEnvFile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.23\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("FOO=bar\n"), 0o644)

	var out, errBuf bytes.Buffer
	var gotEnv map[string]string
	deps := Deps{
		Exec: func(_ string, _ []string, env map[string]string, _, _ io.Writer) int {
			gotEnv = env
			return 0
		},
		Stdout: &out,
		Stderr: &errBuf,
	}

	if code := Run([]string{"test", "--dir", dir, "--env-file", ".env", "--", "-v"}, deps); code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errBuf.String())
	}
	if gotEnv["FOO"] != "bar" {
		t.Fatalf("expected FOO=bar from .env, got %+v", gotEnv)
	}

	out.Reset()
	if code := Run([]string{"test", "--dir", dir, "--dry", "--", "-v"}, deps); code != 0 {
		t.Fatalf("dry run failed: %d", code)
	}
	if strings.TrimSpace(out.String()) != "go test ./... -v" {
		t.Fatalf("got %q", strings.TrimSpace(out.String()))
	}
}

func TestVerifyRunsPipelineInOrder(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.23\n"), 0o644)

	var out, errBuf bytes.Buffer
	var ran []string
	deps := Deps{
		Exec: func(_ string, args []string, _ map[string]string, _, _ io.Writer) int {
			ran = append(ran, strings.Join(args, " "))
			return 0
		},
		Stdout: &out,
		Stderr: &errBuf,
	}

	if code := Run([]string{"verify", "--dir", dir}, deps); code != 0 {
		t.Fatalf("verify failed: %d (%s)", code, errBuf.String())
	}
	want := []string{"go vet ./...", "go test ./...", "go build ./..."}
	if strings.Join(ran, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %v, want %v", ran, want)
	}
}

func TestDoctorAndInitAndWhich(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"demo\"\n"), 0o644)

	var out, errBuf bytes.Buffer
	deps := Deps{
		LookPath: func(file string) (string, error) {
			if file == "cargo" {
				return "/usr/bin/cargo", nil
			}
			return "", fmt.Errorf("not found")
		},
		Stdout: &out,
		Stderr: &errBuf,
	}

	if code := Run([]string{"doctor", "--dir", dir}, deps); code != 0 {
		t.Fatalf("doctor exited %d: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "[OK]") {
		t.Fatalf("expected [OK] in doctor output: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"which", "test", "--dir", dir}, deps); code != 0 {
		t.Fatalf("which exited %d", code)
	}
	if !strings.Contains(out.String(), "cargo test") {
		t.Fatalf("expected cargo test in which output: %s", out.String())
	}

	out.Reset()
	if code := Run([]string{"init", "--dir", dir}, deps); code != 0 {
		t.Fatalf("init exited %d: %s", code, errBuf.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".runx.json"))
	if err != nil {
		t.Fatalf("missing .runx.json: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid .runx.json: %v", err)
	}
}
