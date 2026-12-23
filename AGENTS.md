# Farmwell Development Guidelines

## Foundational Context

Farmwell is a **Laravel Go v0.5.0** web application running on **Go 1.27** with **Inertia.js v3**, **React 19**, **TypeScript**, and **Tailwind CSS v4**.

Before relying on a package API, confirm the installed version:
- Go modules: inspect `go.mod` (note `replace github.com/spatie/laravel-backup-go => ./third_party/laravel-backup-go`).
- JS packages: inspect `package.json`.

## Project Structure & Architecture

- Backend entry point: `main.go` and `bootstrap/app.go`.
- Go packages: `actions/`, `agents/`, `classifiers/`, `commands/`, `database/` (`migrations/`, `schema/`, `seeders/`), `enums/`, `handlers/`, `jobs/`, `listeners/`, `middleware/`, `models/`, `notifications/`, `policies/`, `resources/`, `routes/`, `services/`, `support/`, `tests/feature/`.
- Frontend: `resources/js/` (`pages/`, `components/`, `hooks/`, `layouts/`, `lib/`, `types/`) and `resources/css/app.css`.
- Embedded views: `resources/views/` is embedded via `//go:embed` in `resources/resources.go`.
- Database TLS cert: `certs/supabase-ca.crt` (copied to `/etc/ssl/certs/farmwell-supabase.crt` in `Dockerfile`).
- Stick to the existing directory structure; do not create new base folders or change dependencies without approval.

## Skills Activation

This project has domain-specific skills in `.agents/skills/`. Activate the relevant skill whenever working in that domain instead of guessing framework APIs.

## Local Development

- Run `npm run dev` to start the Go server (`air`), queue worker (`air`), and Vite dev server concurrently.
- Use `go run . <command>` (e.g., `go run . route:list`, `go run . schedule:list`, `go run . migrate`) or build the binary with `go build -o farmwell .` and run `./farmwell <command>`.
- Do not reintroduce PHP, Composer, Artisan, Blade, Vue, Wayfinder, Pest, or Pint.

## Go Conventions

- Follow sibling files in each package for naming, error handling, and structure.
- Always pass explicit `context.Context` and return explicit errors where applicable.
- Read configuration via `config.Env` / `config.Config`, never raw `os.Getenv` / `os.LookupEnv` in non-test application code.
- Never hardcode internal `/_t/` team rewrite prefixes outside `middleware/team_path.go`.
- Preserve `replace github.com/spatie/laravel-backup-go => ./third_party/laravel-backup-go` in `go.mod`.
- Pass `--no-interaction` on non-interactive CLI invocations in scripts and workers.

## Frontend Conventions (Inertia v3 + React 19 + Tailwind v4)

- Page components live in `resources/js/pages/*.tsx` and are rendered by Go handlers using `inertia.Render`.
- Use Inertia v3 APIs from `@inertiajs/react` (`Link`, `Form`, `useForm`, `useHttp`, `usePoll`, `router`, `Deferred`, etc.).
- Use direct path strings / route helpers from `resources/js/routes.ts` (`@/routes`) — do not import `@/actions` or `@/routes/*` Wayfinder modules.
- When using deferred props, include a pulsing/animated skeleton fallback.
- Axios is not installed; use the built-in Inertia XHR client or `fetch`.
- Follow ESLint (`eslint.config.js`), Prettier (`.prettierrc`), and strict TypeScript (`tsconfig.json`).
- If frontend changes do not appear or Vite manifest errors occur, run `npm run build` (or `npm run dev`).

## Testing & Verification

- Backend Go tests:
  - `go vet ./...`
  - `go test -race ./...` (or targeted `go test -race ./tests/feature -run TestName`)
  - `(cd third_party/laravel-backup-go && go test -race ./...)`
  - `go build -o /tmp/farmwell . && /tmp/farmwell route:list && /tmp/farmwell schedule:list && rm -f /tmp/farmwell`
- Frontend & worker checks:
  - `npm run types:check`
  - `npm run lint:check`
  - `npm run format:check`
  - `npm run build`
  - `npm run test:client`
  - `node --experimental-strip-types --test tests/summary-polling.test.mjs tests/summary-review-text.test.mjs`
  - `node --test tests/font-build.test.mjs`
- Do not delete tests without approval. Run the narrowest set of checks that covers your change, and rerun after edits.

## Documentation & Communication

- Do not create documentation files unless explicitly requested by the user.
- Be concise and focus on verified behavior and exact command results.
