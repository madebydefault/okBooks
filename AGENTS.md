# AGENTS.md

## Project layout (early scaffold)
- `web/`: React 19 + TypeScript + Vite frontend (default Vite template; not yet wired to backend). Entry: `web/src/main.tsx` -> `web/src/App.tsx`.
- `core/`: Go module (`server`, go 1.27.4) backend for okBook. Entry: `core/cmd/main.go`. Config lives in `core/internal/config` and is loaded from root `config.toml` (`-config` flag; default resolves upward from CWD, so it works from `core/` or repo root).
- `db/`: SQLite database files (runtime; gitignored). The DB directory is derived from `database.path` in `config.toml`.
- `storage/` exists locally but is gitignored (`.gitignore`); treat as a runtime dir, not source.
- `config.toml` (repo root) is server-only TOML config; empty values fall back to defaults. Keep it at repo root (do not move into `core/`).

## Commands
Run commands from the component directory (no root task runner/Makefile/CI).

### Web (`web/`)
- Install deps: `npm install` (no lockfile committed).
- Dev server: `npm run dev`
- Lint: `npm run lint` (ESLint flat config: `web/eslint.config.js`)
- Production build (includes typecheck): `npm run build` (`tsc -b && vite build`)
- Preview build: `npm run preview`
- No test script is configured.

### Backend (`core/`)
- Run: `go run ./cmd` (from `core/`)
- Build/check: `go build ./...`
- Test: `go test ./...`
- Format/vet as usual: `gofmt` / `go vet ./...`

## Working notes
- `README.md` is aspirational/rough notes (planned features/stack), not a verified spec of implemented behavior. Trust code/config over README when they conflict.
- No `.github` workflows, no pre-commit hooks, no existing agent-instruction files (`CLAUDE.md`/Cursor rules) were found.
- When adding real features, keep the intended split in mind: web UI in `web/`, backend/API and book/file logic in `core/`.
