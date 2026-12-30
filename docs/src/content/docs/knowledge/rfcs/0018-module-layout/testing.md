---
type: RFC Page
title: Tests
description: Where shared test helpers, tests across modules, property tests, and fuzz targets go in the module layout.
x-afakt-id: 01mb2tjb41fsyrmfy05jdh9am5
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T06:32:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Tests, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tests

A test of one package stays beside it. Shared helpers and tests across modules get folders of their own. The [Go testing rules](../../../../../rules/engineering/go/testing.yaml) still apply, with new paths.

```text
internal/platform/testutil/   helpers without business logic, testonly
  pgtest/            a schema for each test, on a PostgreSQL that already runs
  sqlitetest/        a database file for each test, in a temporary folder
  natstest/          NATS in the test's own process
  temporaltest/      Temporal setup that modules share
test/
  integration/       flows across modules, in one process
  e2e/               the built programs, from outside
  perf/              load tests and long runs
```

## Helpers

- **No helper in `internal/platform/testutil` imports a module.** A database helper takes the migrations as an argument, so a module that writes audit records passes `audit`'s migrations too. The helper itself adds those for the outbox and the history. With no other tables there, a query that names another module's table fails.
- **A module's fakes are in its own `<module>test`.** Other modules' unit tests can use them. `testutil` also takes in today's `internal/support/testkit`.
- **`pgtest` makes a schema for each test,** as the store tests do today. CI runs one PostgreSQL with PgBouncer for every module's store tests, and it fails if any of them skips.
- **`sqlitetest` makes a file and not a database in memory.** With a pool, each `:memory:` connection gets an empty database of its own. Locking differs from a file too.
- **There's no shared stand-in for transactions.** A manager that does nothing can't show a rollback, and it skips the check of which module opened the transaction. For what has to commit together, tests use `sqlitetest` and the real `InTx`. An `app` test that fakes its store can fake `InTx` in the same file.
- **`internal/modules/audit/audittest` has a logger that records.** Modules don't start without a logger, so their tests need one.
- **The `testsuite` package of Temporal is enough for one module's workflows.** `temporaltest` is for setup that two modules would otherwise repeat.

## Across modules

| Folder | What runs | How the test gets in |
| --- | --- | --- |
| `integration` | Some modules in one process, with NATS, Temporal, and SQLite | Through their program packages, as `cmd/` does. The compiler keeps it out of each `internal/` |
| `e2e` | The built programs | [`sdk/go`](api.md), their commands, and Playwright for the web UI |
| `perf` | A built server under load, with a tool such as k6 | Its API |

`perf` appears with its first test. Benchmarks go beside the code that they measure.

## Property and fuzz tests

- **Most property tests with `rapid` are in `domain`,** where the rules are functions of values. Its full condition coverage moves with it, into each module.
- **A fuzz target goes beside its parser or decoder.** The rules require one wherever input comes from outside, which is often `internal/httpapi` or `internal/platform/`.
- **Store contracts run against both databases,** from a `storetest` beside each `store`.
