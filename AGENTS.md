# AGENTS.md

## Project layout (early scaffold)
- `web/`: React 19 + TypeScript + Vite frontend (default Vite template; not yet wired to backend). Entry: `web/src/main.tsx` -> `web/src/App.tsx`.
- `server/`: Go module (`server`, go 1.27.4) HTTP backend. Entry: `server/cmd/main.go` (minimal stub: `GET /hello/{name}` on configured address). Server config lives in `server/internal/config` and is loaded from root `config.toml` (`-config` flag; default resolves upward from CWD, so it works from `server/` or repo root).
- `core/`: intended C layer for book file ops/DSA per `README.md` (currently empty).
- `storage/` and `data/` exist locally but are gitignored (`.gitignore`); treat as runtime dirs, not source.
- `config.toml` (repo root) is server-only TOML config; empty values fall back to defaults. Keep it at repo root (do not move into `server/`).

## Commands
Run commands from the component directory (no root task runner/Makefile/CI).

### Web (`web/`)
- Install deps: `npm install` (no lockfile committed).
- Dev server: `npm run dev`
- Lint: `npm run lint` (ESLint flat config: `web/eslint.config.js`)
- Production build (includes typecheck): `npm run build` (`tsc -b && vite build`)
- Preview build: `npm run preview`
- No test script is configured.

### Server (`server/`)
- Run: `go run ./cmd` (from `server/`)
- Build/check: `go build ./...`
- Test: `go test ./...` (no tests yet)
- Format/vet as usual: `gofmt` / `go vet ./...`

## Working notes
- `README.md` is aspirational/rough notes (planned features/stack), not a verified spec of implemented behavior. Trust code/config over README when they conflict.
- No `.github` workflows, no pre-commit hooks, no existing agent-instruction files (`CLAUDE.md`/Cursor rules) were found.
- When adding real features, keep the README's intended split in mind: web UI in `web/`, HTTP/API in `server/`, C DSA/file operations in `core/`.
