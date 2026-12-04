set shell := ["bash", "-euo", "pipefail", "-c"]

# Type-check, vet and test. The default.
default: check

# The local gate: formatting, vet, lint, tests.
check: fmt-check vet lint test

# Fail when any file is not gofmt'd.
fmt-check:
    @files=$(gofmt -l .); test -z "$files" || { printf '%s\n' "$files"; exit 1; }

# Rewrite every file with gofmt.
fmt:
    gofmt -w .

# Compile and type-check every package.
vet:
    go vet ./...

# Run the linters from .golangci.yml (reports gofumpt/gci formatting too).
lint:
    golangci-lint run

# Rewrite every file with the configured formatters (gofumpt, gci).
lint-fmt:
    golangci-lint fmt

# Run the test suite.
test:
    go test ./...

# Regenerate Go, gateway and OpenAPI code from proto/. OpenAPI is limited to
# api/ so event messages cannot shadow api messages in the same document.
gen:
    cd proto && buf generate --template buf.gen.yaml
    cd proto && buf generate --template buf.gen.openapi.yaml --path api

# Fail when generated code differs from HEAD. Commit proto output first.
gen-check: gen
    git diff --exit-code -- proto/gen proto/openapi
    test -z "$(git ls-files --others --exclude-standard -- proto/gen proto/openapi)"

# Install frontend dependencies and build the SPA embedded into the binary.
web:
    cd web && pnpm install --frozen-lockfile
    cd web && pnpm run build

# Build the release binary with the SPA embedded. bin/ is gitignored.
build: web
    go build -trimpath -o bin/ech0 ./cmd/ech0

# Generate TypeScript types from the OpenAPI spec. Run `pnpm install` in web/ first.
types:
    cd web && pnpm run types

# Fail when the TypeScript types differ from HEAD. Commit them first.
types-check: types
    git ls-files --error-unmatch web/src/api/schema.d.ts >/dev/null
    git diff --exit-code -- web/src/api/schema.d.ts

# Generate the SQLite query layer.
sqlc:
    sqlc generate -f internal/db/sqlc.yaml

# Fail when generated query code differs from HEAD. Commit it first.
sqlc-check: sqlc
    git diff --exit-code -- internal/db/sqlcgen

# What CI runs.
ci: check gen-check types-check sqlc-check

# Run the server.
run:
    go run ./cmd/ech0
