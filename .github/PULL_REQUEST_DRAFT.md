---
base: main
---

# feat(store): write, claim, and publish outbox messages

## Why

Both stores have an outbox table but no code that writes or delivers its messages, so afakt can't yet report a change reliably. Part of tbhb-dev/afakt#458. This replaces tbhb-dev/afakt#531, whose branch has an unsigned commit and can't merge.

## Behavior change

A workload insert or state update commits together with its message, or neither commits. A publisher claims messages for one minute of the database's time and marks each one after sending it. The store refuses a mark once the claim lapses, and a claim limit below one. Each committed message is offered until marked, so delivery can repeat and publishers deduplicate by ID. Order isn't guaranteed. SQLite now waits up to five seconds for another writer.

## Decisions

- Chose the database's clock over the caller's, because skewed callers could hold one message at once or hide it. A claim carries an opaque token and no method takes a time.
- Chose a time-limited claim over an open transaction, because SQLite has one pooled connection and a slow publish would block every store call.
- Chose `updated_at` as the fence over a new column, because SQLite reruns every migration on open and can't add a column idempotently.
- Chose to claim the longest-waiting messages first over lowest ID first, so one that always fails can't hold back the rest.

## Deviations from the task

Idempotency keys and exec records from the issue aren't here. They come in later parts, in that order.

## Needs human judgment

A lapsed claim can't mark its message, even if nobody else has taken it. A publisher that always needs more than a minute to send a message would therefore send it forever.

## Verification

The shared outbox contract covers rollback, publishers released together, lapsed and stale claims, a forged claim time, and a message that always fails. On Postgres it also claims beside a locked row. No method takes a time, so a caller's wrong clock is tested by forging the token.

Both passed every run, the second against a local Postgres 18.7 server:

```sh
bazelisk test //internal/adapter/outbound/store/sqlite:sqlite_test --runs_per_test=1000
bazelisk test //internal/adapter/outbound/store/postgres:postgres_test --runs_per_test=200 \
  --sandbox_default_allow_network --test_env=AFAKT_TEST_POSTGRES
```

🤖 Generated with [Claude Code](https://claude.com/claude-code)
