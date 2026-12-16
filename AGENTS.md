# AGENTS.md

Repository instructions for AI coding agents. Keep this file concrete and tied
to commands that work. If a fact here conflicts with source, tests, or CI, trust
those and update this file. If a directory has its own `AGENTS.md`, read it
before editing there; explicit user instructions take precedence.

## Project Snapshot

Ech0 is a self-hosted personal microblog: one instance hosts one Space, users
author Echoes on a local timeline, and comments, reactions, tags, files,
notifications, webhooks, and instance subscriptions sit around that timeline.

- Backend: Go 1.27.4, net/http ServeMux, gRPC-Gateway over Protocol Buffers,
  SQLite through sqlc.
- Frontend: Vue 3.5, TypeScript 6, Vite 8, UnoCSS, Pinia, Vue Router, Vue Query.
  A pnpm workspace with `apps/web` and the `@ech0/*` packages.
- Storage: SQLite only. Exactly one strict migration,
  `internal/db/migrations/sqlite/0001_init.sql`.
- Generated outputs: `proto/gen/`, `proto/openapi/`, `internal/db/sqlcgen/`, and
  `web/packages/api-contract/src/generated/`.

## Working Rules

- Read `CONTEXT.md` before naming anything. Use its terms in code, proto,
  comments, tests, and docs, and respect each `_Avoid_` list.
- Read the relevant `resources/docs/dev/*.md` before changing behavior. Source
  and tests win over prose.
- Read existing code and tests before editing; follow local patterns.
- Keep diffs scoped. Do not do repo-wide cleanup, dependency churn, or
  generated-file rewrites unless the task requires it.
- Never hand-edit generated code. Change the source, then run the matching
  `just` recipe.
- Ask before adding a heavy dependency, changing auth/token/session/visibility
  behavior, or altering release and Docker workflows.
- Update the owning document when implemented behavior or a contract changes.

## Architecture

Feature-modular monolith: a feature owns its use cases, the entity owns what may
exist, and every layer crossing is a named port or a pure converter. Wire,
entity, and row models stay separate; there is no generic repository and no
per-layer DTO.

A feature has `service.go` (use cases) or `controller.go` (a read-only surface),
plus `handler.go`, `controller*.go`, `converter.go`, `stores.go`, `ports.go`, and
`aip.go` as needed. Full rules: `resources/docs/dev/architecture.md`.

## Repository Layout and Imports

Every root folder is named for what it holds. "May import" is the dependency
rule for the Go packages in that directory.

| Path | Holds | May import |
| --- | --- | --- |
| `cmd/ech0/` | flags, logger setup, process start | anything |
| `internal/entity/` | aggregates and the shared kernel | stdlib, `pkg/...` |
| `internal/features/<f>/` | one vertical slice: use cases, wire edge, store contracts | entity, mechanisms, `pkg`, same package, `apipb` at the edge |
| `internal/db/` | schema, migrations, sqlc queries, generated rows | stdlib, sqlcgen, the SQLite driver |
| `internal/repository/` | row ↔ entity adapters implementing feature store contracts | entity, features, db, mechanisms |
| `internal/server/` | process protocol adapters: `middleware` (request chain), `api` (gateway), `mcp`, `web` (SPA), `resources`, `captcha` | features, entity, mechanisms, `apipb` |
| `internal/app/` | composition root and process lifecycle | everything |
| `internal/<p>/` | mechanisms: apierror, auth (authn/authz/audit), cache, clientip, config, egress, event, mail, pagination, ratelimit, render, scheduler, secret, setting, storage, version, visitor | stdlib, `pkg`, entity, other mechanisms (`pagination/cursor` may also import `apipb`) |
| `pkg/` | standalone utilities with no Ech0 vocabulary (`busen`, `common`, `gocap`, `leakcheck`, `livephoto`) | third party only |
| `proto/ech0/api/v1/` | public wire contract; `proto/gen/` and `proto/openapi/` are generated | |
| `web/` | pnpm workspace: `apps/web` plus `@ech0/*` packages | |
| `resources/docs/dev/` | design documents and subsystem contracts | |
| `build/` | Dockerfile, compose file, entrypoint | |
| `data/` | local runtime state: database, uploads, generated keys; gitignored | |

A feature never imports `internal/repository`, a sibling feature,
`internal/server`, or `internal/app`. Mechanisms never import features or
repository. Repository importing a feature is intentional: the feature owns the
contract, the adapter satisfies it.

## Constraints Worth Remembering

- `entity` imports only the standard library and `pkg`; no context, clock, ID
  generation, authorization, or serialization.
- `apipb` appears only at the transport edge: `internal/server`, the pagination
  cursor, and a feature's `handler.go`, `converter.go`, or `controller*.go`.
- HTTP middleware lives only under `internal/server/middleware`; a mechanism
  may parse request facts, but it never wraps or returns an `http.Handler`.
- `sqlcgen` never escapes `internal/repository` and `internal/db`.
- Do not add a fourth model or a new abstraction layer unless trust, shape, or
  dependency direction changes.
- Name conversions `xxxInput`, `parseXxx`, `xxxView`, `xxxProto`; never `toDTO`,
  `fromDTO`, or `convert`.
- Registered exceptions — meta JSON tags, `apierror` → `authz`/`audit`, entity
  payloads in `event`, and vendored `pkg/busen`/`pkg/leakcheck` — are explained
  in `resources/docs/dev/architecture.md`.

## Commands

Run from the repository root. `just` is the entry point; the recipes that write
committed files are also CI gates.

| Command | Purpose |
| --- | --- |
| `just check` | fmt-check + vet + lint + test; the default gate |
| `just fmt` / `just lint-fmt` | gofmt, then gofumpt + gci rewrite |
| `just lint` / `just test` | golangci-lint; Go tests |
| `just run` / `just build` / `just web` | run the server; build SPA + binary; build the SPA |
| `just gen` / `just gen-check` | regenerate or verify proto Go/OpenAPI output |
| `just types` / `just types-check` | regenerate or verify the merged OpenAPI and TypeScript contract |
| `just sqlc` / `just sqlc-check` | regenerate or verify `internal/db/sqlcgen` |
| `just web-check` | contract/client builds, types, unit tests, lint |
| `just proto-lint` | buf lint + api-linter (AIP rules) |
| `just proto-breaking` / `just proto-breaking-http` | wire and REST compatibility against the newest release tag |
| `just ci` | exactly what CI runs |

While iterating, use the narrowest check: `go test ./internal/features/<f> -run TestName`,
`go test -race ./internal/...`, or `cd web && pnpm --filter @ech0/web test:unit`.

## Change Routing

| Change | Update | Verify |
| --- | --- | --- |
| Entity or domain rule | `internal/entity`, the schema if the shape changes, repository adapter, owning feature | `go test ./internal/entity ./internal/repository ./internal/features/...` |
| Feature use case or RPC | `internal/features/<f>` (`service.go`, `controller*.go`, `stores.go`, `converter.go`, `aip.go`) | `go test ./internal/features/<f>` |
| Persistence schema | `0001_init.sql`, `internal/db/queries`, regenerate sqlc, repository row conversion | `just sqlc-check && go test ./internal/db ./internal/repository` |
| Repository adapter | `internal/repository`, the store contract it satisfies | `go test ./internal/repository ./internal/features/<f>` |
| Wire contract | `proto/ech0/api/v1`, then `just gen && just types`; commit generated output | `just proto-lint && just gen-check && just types-check` |
| HTTP route or middleware | `internal/server`, `internal/app/server.go` | `go test ./internal/server/...` |
| Process wiring or lifecycle | `internal/app` | `go test ./internal/app && go test ./internal/server/...` |
| Frontend behavior | `web/apps/web` or `web/packages/<p>` | `just web-check` |
| Mechanism package | `internal/<p>` | `go test ./internal/<p>` |
| Docs only | `resources/docs/dev`, `CONTEXT.md`, `AGENTS.md` | `git diff --check` |

## Go Conventions

- Format with gofmt; the linter also enforces gofumpt, gci, and doc comments on
  exported identifiers. Run `just fmt`, then `just lint`, or `just lint-fmt`.
- Domain sentinels live in `internal/entity/errors.go`. Translate them at the
  feature edge (see `internal/features/settings/error.go`); wrap with `%w` and
  a subsystem prefix (`fmt.Errorf("setting: merge %s: %w", ...)`).
- `apierror` carries the shared wire vocabulary. A reason used by one feature
  lives with that feature (see `reasonCursorExpired` in
  `internal/features/connect/error.go`).
- Log with `slog`: lowercase message, subsystem prefix, key/value pairs
  (`slog.Warn("webhook: repository", "webhook_id", id.String(), "error", err)`).
- Constructors panic on a nil required dependency.
- IDs are typed UUIDs in entity, repository, and store contracts; strings only
  at the wire edge and in use-case input.
- Ports take `context.Context` first and speak entity types.
- Use the standard library `testing` package. Feature tests are in-package;
  repository tests use `package repository_test`.
- Keep imports grouped stdlib, third party, then the module path.
- Exported identifiers get doc comments.

## SQL And Proto Rules

- Every SQL statement lives in `internal/db/queries/*.sql`; repository adapters
  contain no raw SQL and start no transaction except through `store.go`.
- Use sqlc named parameters (`sqlc.arg`/`sqlc.narg`). A positional `?` fails
  `queries_guard_test.go`.
- Schema changes start at `0001_init.sql`: SQLite cannot alter tables, and
  `schema_guard_test.go` requires exactly one STRICT migration.
- Do not hand-edit `internal/db/sqlcgen`; run `just sqlc` and commit the output.
- Proto changes: edit `proto/ech0/api/v1/*.proto`, run `just gen` and
  `just types`, then commit generated Go, OpenAPI, and TypeScript.
- Do not break a released wire surface. `just proto-breaking` and
  `just proto-breaking-http` compare against the newest release tag; buf does
  not see `google.api.http`, so the HTTP gate is separate.

## Frontend Conventions

- The pnpm workspace flows one way: `apps/web` depends on `@ech0/*` packages.
  Packages do not import the app.
- Generated API types live in `@ech0/api-contract`; requests go through
  `@ech0/api-client`. Do not hand-edit generated files.
- `just web-check` builds the contract and client, then runs type-check, unit
  tests, and lint. Endpoint drift is a type error because every client path is
  keyed against the generated schema.
- Use React function components, Tailwind utilities bound to the token
  variables in `app/styles`, and `@/lib/cn` for conditional classes.
- Route user-facing strings through react-i18next. `zh-CN` is typed as
  `Messages` from `en-US`, so a new key must land in both files under
  `web/apps/web/src/locales/` or type-check fails.
- Keep server data in Vue Query hooks; UI-only state stays in Pinia or component
  state.

## Verification Policy

- Run the narrowest relevant checks while iterating.
- Before finishing, run `just check`, plus the generated/contract gates that
  match the changed surface: `just gen-check`, `just sqlc-check`,
  `just types-check`, `just web-check`, `just proto-lint`.
- Run `just ci` when touching proto, schema, the API contract, generated code,
  or shared wiring.
- Boundary and purity tests are part of `just check`; do not disable or bypass
  them.
- For docs-only changes, `git diff --check` is sufficient.
- If a required check cannot run locally, report the reason and the exact
  command that remains.

## Documentation

- `CONTEXT.md` defines the ubiquitous language.
- `resources/docs/dev/architecture.md` defines the module boundaries, models,
  conversions, guards, and registered exceptions.
- `resources/docs/dev/*.md` defines subsystem contracts. Each starts with a
  `Status:` line: implemented, proposed, or draft.
- Keep implemented documents aligned with code; link to the owning document
  instead of redefining its rules.
- Do not recreate ADRs or a second architecture document.

## CI Reference

- `.github/workflows/ci.yml` is one job running `just ci`; generator versions
  are pinned there. Toolchains come from `go.mod` (1.27.4), `.node-version`
  (26), and `web/package.json` (12.16.1).
- Releases are cut by pushing a `vX.Y.Z` or `vX.Y.Z-rc.N` tag; the workflow
  builds the SPA, cross-compiles linux amd64/arm64 with `-ldflags` version
  stamps, and publishes `ghcr.io/lin-snow/ech0`.
- The proto-breaking gates diff against the newest release tag, so CI checks
  out the full history.
