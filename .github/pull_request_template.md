## What

<!-- One paragraph: the change and the problem it solves. -->

## Why

<!-- The constraint or bug that makes this necessary. -->

## Checklist

- [ ] `just ci` passes locally
- [ ] Generated code is committed (`proto/gen`, `proto/openapi`, `internal/db/sqlcgen`, `web/packages/api-contract/src/generated/schema.ts`)
- [ ] Proto or HTTP changes were checked with `proto-breaking` / `proto-breaking-http`
- [ ] Docs under `resources/docs/` updated when behavior or architecture changed
- [ ] UI changes include a screenshot or short recording

## Release note

<!-- Apply one label: breaking, feature, fix, documentation, or skip-changelog. -->
