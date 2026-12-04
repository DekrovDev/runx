# runx

Fast, zero-dependency universal on-demand project runner in **Go**.

Stop guessing whether a repo uses `npm`, `pnpm`, `yarn`, `bun`, `uv`, `poetry`, `go`, `cargo`, or `make`. Run `runx dev`, `runx test`, `runx build`, or `runx lint` in any directory.

## Features

- **Single Binary, Zero Dependencies:** Pure Go standard library, runs in milliseconds.
- **Auto-Detects Ecosystems & Lockfiles:**
  - `.runx.json` / `runx.json` (custom project overrides)
  - **Node.js** (`package.json` + `pnpm-lock.yaml` / `yarn.lock` / `bun.lock*` / `npm`)
  - **Go** (`go.mod` + `cmd/*` detection)
  - **Python** (`pyproject.toml` / `requirements.txt` + `uv.lock` / `poetry.lock`)
  - **Rust** (`Cargo.toml`)
  - **Make** (`Makefile`)
- **Smart Aliases:** `runx dev` automatically falls back to `start` / `run` / `serve` when appropriate.
- **Pass-Through Args & Dry Run:** `runx test --dry -- -v` or `runx ls --json` for scripts and AI coding agents.

## Installation

```bash
go install github.com/DekrovDev/runx/cmd/runx@latest
```

Or build locally:

```bash
go build -trimpath -ldflags="-s -w" -o runx.exe ./cmd/runx
```

## Quick Start

```bash
# List detected stacks and tasks in the current repo
runx

# Run common tasks
runx dev
runx test
runx build
runx lint

# Print the resolved command without executing
runx test --dry

# Pass extra arguments to the underlying runner
runx test -- -v -run TestFoo

# Target a specific stack in polyglot repos
runx build --stack go

# JSON output for AI agents & scripts
runx ls --json
```

## Custom `.runx.json`

```json
{
  "dev": "air -c .air.toml",
  "test": ["go", "test", "-race", "./..."]
}
```

## Links

- Author links: https://links.dekrov.com
