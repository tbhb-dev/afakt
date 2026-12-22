---
base: main
---
# feat(store): add execution and supporting tables

## Why

Workload execution, durable delivery, and request replay need persistent storage in both supported databases. This is the schema prerequisite for tbhb-dev/afakt#458.

## Behavior change

Opening either store creates projects, workers, workload execs, outbox messages, and idempotency keys, including the default project. Constraints keep lifecycle states consistent, require valid documents, and enforce uniqueness. The workload contract also exercises simultaneous claims of an idle workload.

## Deviations from the task

This first slice provides the schema and workload claim contract. Follow-up pull requests will add the transactional outbox, lease-fenced exec records, and idempotency claims and replay, with their shared database contract tests.

## Verification

The shared workload contract runs through both store adapters, including the default project and competing claims. It passed against SQLite and PostgreSQL 18 with a non-superuser role.

Issue: tbhb-dev/afakt#458
