# runx

Fast, zero-dependency universal on-demand project runner in **Go**.

Stop guessing whether a repo uses `npm`, `pnpm`, `yarn`, `bun`, `uv`, `poetry`, `.venv`, `go`, `cargo`, `dotnet`, `gradle`, `mvn`, `composer`, `bundle`, `just`, `task`, `make`, or `docker compose`. Run `runx auto`, `runx dev`, `runx test`, `runx verify`, or `runx build` in any directory.

## Features

- **Single Binary, Zero Dependencies:** Pure Go standard library, runs in milliseconds.
- **Deep Ecosystem & Entrypoint Detection:**
  - `.runx.json` / `runx.json` (explicit overrides, `"default"` task, and `"env"` variables)
  - **Task Runners:** `justfile` (`just`), `Taskfile.yml` (`task`), `Makefile` (`make`)
  - **Node.js:** `package.json` (`packageManager` + lockfiles `pnpm`/`yarn`/`bun`/`npm`) + automatic `vite`/`next`/`astro`/`vitest`/`jest`/`tsc`/`biome` fallbacks
  - **Go:** `go.mod` + `cmd/*` binary matching + `.golangci.yml` detection
  - **Python:** `pyproject.toml` / `requirements.txt` / `manage.py` + `uv.lock` / `poetry.lock` / `.venv` auto-detection + FastAPI `FastAPI()` / Django / Streamlit / pytest / ruff / mypy / pyright detection
  - **Rust:** `Cargo.toml` (distinguishes binary vs library crates)
  - **.NET / Java / PHP / Ruby:** `*.csproj`/`*.sln`, Gradle/Maven (`./gradlew`, `./mvnw`), Laravel `artisan`/`composer.json`, `Gemfile`/Rails/RSpec
  - **Docker:** `compose.yml` / `docker-compose.yml` / `Dockerfile` (`up`, `down`, `logs`, `build`)
- **Smart Commands:**
  - `runx auto` — picks and runs the primary entrypoint (`default` -> `dev` -> `start` -> `serve` -> `run` -> `up` -> `test` -> `build`)
  - `runx verify` — runs `lint` -> `typecheck` -> `test` -> `build` in sequence
  - `runx which <task>` — shows exact resolved command, stack, and source
  - `runx doctor` — verifies required runtimes exist in `PATH`
  - `runx init` — generates a starter `.runx.json` from detected tasks
- **Pass-Through Args, `.env` Loading, Dry Run & JSON:** `--dry`, `--env-file .env`, `--stack <name>`, `--json`, `-- <extra_args...>`.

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
# List all detected stacks and tasks
runx

# Smart-pick and run the primary entrypoint
runx auto

# Run full local verification pipeline (lint -> typecheck -> test -> build)
runx verify

# Inspect what 'runx dev' will run
runx which dev

# Check that required tools are installed
runx doctor

# Generate .runx.json
runx init

# Load .env and pass extra args
runx test --env-file .env -- -v
```

## Custom `.runx.json`

```json
{
  "default": "dev",
  "env": {
    "PORT": "8080"
  },
  "tasks": {
    "dev": "air -c .air.toml",
    "test": ["go", "test", "-race", "./..."]
  }
}
```

## Links

- Author links: https://links.dekrov.com
