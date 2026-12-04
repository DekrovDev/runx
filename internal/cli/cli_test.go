package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDryRunAndExtraArgs(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.23\n"), 0o644)

	var out, errBuf bytes.Buffer
	called := false
	deps := Deps{
		Exec: func(_ string, _ []string, _, _ io.Writer) int {
			called = true
			return 0
		},
		Stdout: &out,
		Stderr: &errBuf,
	}

	code := Run([]string{"test", "--dir", dir, "--dry", "--", "-v"}, deps)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errBuf.String())
	}
	if called {
		t.Fatal("Exec should not be called in --dry mode")
	}
	if strings.TrimSpace(out.String()) != "go test ./... -v" {
		t.Fatalf("got %q, want %q", strings.TrimSpace(out.String()), "go test ./... -v")
	}
}

func TestLsJSON(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"demo\"\n"), 0o644)

	var out, errBuf bytes.Buffer
	deps := Deps{Stdout: &out, Stderr: &errBuf}
	if code := Run([]string{"ls", "--dir", dir, "--json"}, deps); code != 0 {
		t.Fatalf("ls --json exited %d", code)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if _, ok := parsed["tasks"]; !ok {
		t.Fatalf("missing tasks field in %v", parsed)
	}
}
