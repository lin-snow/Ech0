set shell := ["bash", "-euo", "pipefail", "-c"]

default: check

check: fmt-check vet lint test

fmt-check:
    @files=$(gofmt -l .); test -z "$files" || { printf '%s\n' "$files"; exit 1; }

fmt:
    gofmt -w .

vet:
    go vet ./...

lint:
    golangci-lint run

lint-fmt:
    golangci-lint fmt

test:
    go test ./...

# --path keeps event messages from shadowing api messages in the OpenAPI document.
gen:
    cd proto && buf generate --template buf.gen.yaml
    cd proto && buf generate --template buf.gen.openapi.yaml --path ech0/api/v1

gen-check: gen
    git diff --exit-code -- proto/gen proto/openapi
    test -z "$(git ls-files --others --exclude-standard -- proto/gen proto/openapi)"

web:
    cd web && pnpm install --frozen-lockfile
    cd web && pnpm run build

web-build:
    cd web && pnpm run build

build: web
    go build -trimpath -o bin/ech0 ./cmd/ech0

# release.yml and edge.yml call this, so the version ldflags have one home.
release-build version commit:
    @built=$(date -u +%Y-%m-%dT%H:%M:%SZ); \
    for arch in amd64 arm64; do \
      CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build \
        -trimpath -buildvcs=false \
        -ldflags "-s -w \
          -X github.com/lin-snow/ech0/internal/version.Version={{version}} \
          -X github.com/lin-snow/ech0/internal/version.Commit={{commit}} \
          -X github.com/lin-snow/ech0/internal/version.BuildDate=$built" \
        -o "bin/ech0-linux-$arch" ./cmd/ech0; \
    done

types:
    cd web && pnpm run contract
    cd web && pnpm --filter @ech0/api-contract generate

types-check: types
    git ls-files --error-unmatch proto/openapi/api.yaml web/packages/api-contract/src/generated/schema.ts >/dev/null
    git diff --exit-code -- proto/openapi/api.yaml web/packages/api-contract/src/generated/schema.ts

web-check:
    cd web && pnpm --filter @ech0/api-contract build
    cd web && pnpm --filter @ech0/api-client build
    cd web && pnpm --filter @ech0/tokens build
    git diff --exit-code -- web/packages/tokens/generated
    cd web && pnpm --filter @ech0/tokens type-check
    cd web && pnpm --filter @ech0/tokens test
    cd web && pnpm --filter @ech0/tokens lint
    cd web && pnpm --filter @ech0/markdown build
    cd web && pnpm --filter @ech0/markdown type-check
    cd web && pnpm --filter @ech0/markdown test
    cd web && pnpm --filter @ech0/markdown lint
    cd web && pnpm --filter @ech0/ui build
    cd web && pnpm --filter @ech0/ui type-check
    cd web && pnpm --filter @ech0/ui test
    cd web && pnpm --filter @ech0/ui lint
    cd web && pnpm --filter @ech0/web type-check
    cd web && pnpm --filter @ech0/web test:unit
    cd web && pnpm --filter @ech0/web lint:check

sqlc:
    sqlc generate -f internal/db/sqlc.yaml

sqlc-check: sqlc
    git diff --exit-code -- internal/db/sqlcgen

# Rules still disabled in api-linter.yaml are known debt, not policy; see its header.
proto-lint:
    cd proto && buf lint
    cd proto && deps=$(mktemp -d) && trap 'rm -rf "$deps"' EXIT && buf export . -o "$deps" && api-linter -I "$deps" --config api-linter.yaml --set-exit-status ech0/api/v1/*.proto

# Baseline is the newest release tag. buf ignores google.api.http, so this gate cannot see REST paths; proto-breaking-http guards those.
proto-breaking ref="":
    ref="{{ref}}"; [ -n "$ref" ] || ref=$(git describe --tags --abbrev=0 2>/dev/null || true); if [ -z "$ref" ]; then echo "proto-breaking: no release tag yet, nothing released to break"; exit 0; fi; if ! git cat-file -e "$ref:proto/ech0/api/v1" 2>/dev/null; then echo "proto-breaking: release tag $ref has no proto/ech0/api/v1 API surface, nothing to compare"; exit 0; fi; base=$(mktemp -d) && trap 'rm -rf "$base"' EXIT && git archive "$ref" proto | tar -x -C "$base" && (cd "$base/proto" && buf build -o "$base/image.bin") && buf breaking proto --against "$base/image.bin"

# oasdiff guards the REST surface buf cannot see; the baseline is regenerated from the ref's proto because the committed document can lag behind it.
proto-breaking-http ref="":
    ref="{{ref}}"; [ -n "$ref" ] || ref=$(git describe --tags --abbrev=0 2>/dev/null || true); if [ -z "$ref" ]; then echo "proto-breaking-http: no release tag yet, nothing released to break"; exit 0; fi; if ! git cat-file -e "$ref:proto/ech0/api/v1" 2>/dev/null; then echo "proto-breaking-http: release tag $ref has no proto/ech0/api/v1 API surface, nothing to compare"; exit 0; fi; base=$(mktemp -d) && trap 'rm -rf "$base"' EXIT && git archive "$ref" proto | tar -x -C "$base" && (cd "$base/proto" && buf generate --template buf.gen.openapi.yaml --path ech0/api/v1) && oasdiff breaking --fail-on ERR "$base/proto/openapi/openapi.yaml" proto/openapi/api.yaml

ci: web-build check gen-check types-check web-check sqlc-check proto-lint proto-breaking proto-breaking-http

run:
    go run ./cmd/ech0
