# Farmwell Development Guidelines

## Foundational Context

Farmwell is a **Laravel Go v0.5.0** web application running on **Go 1.27** with **Inertia.js v3**, **React 19**, **TypeScript**, and **Tailwind CSS v4**.

- Go modules: `go.mod` (`go 1.27`, `go.laravel.com v0.5.0`, `github.com/spatie/laravel-backup-go` replaced by `./third_party/laravel-backup-go`, `laravel-medialibrary-go`, `laravel-pdf-go`, `laravel-permission-go`).
- Frontend packages: `package.json` (`react` 19, `@inertiajs/react` v3, `@inertiajs/vite` v3, `tailwindcss` v4, `vite` 8, `typescript` 5, `eslint` 10, `prettier` 3).

## Skills Activation

This project has domain-specific skills in `.agents/skills/`. Activate the relevant skill whenever working in that domain.

## Conventions

- Follow sibling files in each package/directory for structure, naming, and error handling.
- Backend: read env/config via `config.Env` / `config.Config` (no `os.Getenv` / `os.LookupEnv` in non-test Go code); keep `/_t/` team path rewrites strictly inside `middleware/team_path.go`.
- Frontend: components live in `resources/js/pages/**/*.tsx` and `resources/js/components/**/*.tsx`; use `@inertiajs/react` v3 and `@/routes` helpers (no Vue, no Wayfinder imports, no Axios).
- Do not reintroduce PHP, Composer, Artisan, Blade, Vue, Wayfinder, Pest, or Pint.
- Do not create documentation files unless explicitly requested by the user.
- Be concise in explanations.

## Local Development

- Run `npm run dev` to run the Go server (`air`), queue worker (`air`), and Vite concurrently.
- Run CLI commands with `go run . <command>` (e.g., `go run . route:list`, `go run . schedule:list`, `go run . migrate`) or build with `go build -o farmwell .` and run `./farmwell <command>`.
- If frontend changes are missing or Vite manifest errors occur, run `npm run build` or `npm run dev`.

## Verification Commands

- Backend:
  - `go vet ./...`
  - `go test -race ./...` (or targeted `go test -race ./tests/feature -run TestName`)
  - `(cd third_party/laravel-backup-go && go test -race ./...)`
  - `go build ./...`
- Frontend & workers:
  - `npm run types:check`
  - `npm run lint:check`
  - `npm run format:check`
  - `npm run build`
  - `npm run test:client`
  - `node --experimental-strip-types --test tests/summary-polling.test.mjs tests/summary-review-text.test.mjs`
  - `node --test tests/font-build.test.mjs`
- Do not delete tests without approval.
