---
type: Standard
id: database
practice: software-development
title: Database schema standard
description: Rules for naming, types, integrity, migrations, access, stored secrets, and extensions in every Postgres schema in afakt.
status: active
owner: tools
updated: "2026-12-24"
---

<!-- cspell:words fkey varchar xact bytea smallint uuidv pgvector pgvectorscale textsearch -->

# Database schema standard

## Purpose

Use this standard to design Postgres tables that read alike across services and keep their data valid. It also covers schema changes that keep the service running. Stable rule IDs (`database-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

Follow this standard when you create and migrate a Postgres schema in afakt. The language doesn’t matter. It covers each table, column, constraint, index, and migration, and the code that connects to the database. Rules that name golang-migrate, PgBouncer, or a Go type apply to that tool and to any tool that does the same job. It doesn't cover golang-migrate's own `schema_migrations` table, or databases that a third-party server such as Temporal creates and migrates itself. The [time standard](../../../../../rules/engineering/time.yaml) covers stored times in files and payloads, and the [security standard](security.md) covers credentials in source and configuration. This page adds the database side of both.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `database-001` | `must` | Spell each table, column, constraint, index, and role name in lowercase `snake_case`, unquoted, within 63 bytes. | Postgres folds unquoted names to lowercase and truncates names past 63 bytes, so a quoted or long name breaks queries that spell it differently. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This) | Pull request review |
| `database-002` | `must` | Use a plural noun for each table name, such as `users` or `user_sessions`. | A plural name describes a collection of rows and avoids reserved words such as `user`. | Pull request review |
| `database-003` | `must` | Use `id` as the name of each table's primary key column. | Joins and lookups use the same key name across tables. | Pull request review |
| `database-004` | `must` | Call a foreign key column `<referenced table in the singular>_id`, such as `user_id` for a key to `users`. | A reader can tell the referenced table from the column name. | Pull request review |
| `database-005` | `must` | End the name of a `timestamptz` column with `_at` or, for an instant that ends a period, `_until` (as in `blocked_until`). Reserve both suffixes for `timestamptz`. | Both suffixes identify an instant. The suffix `_until` marks the end of a period without a redundant `_at`. | Pull request review |
| `database-006` | `must` | Start a `boolean` column's name with `is_` or `has_`. | The name reads as a yes-or-no question. | Pull request review |
| `database-007` | `must` | Name a primary key `<table>_pkey`, and give each other constraint and index the name `<table>_<columns>_<suffix>`, with the suffix `key` for unique, `fkey`, `check`, `excl`, or `idx`. | Postgres picks these names by default. A constraint error then states the table and columns it guards. [`CREATE INDEX`](https://www.postgresql.org/docs/17/sql-createindex.html) | Pull request review |
| `database-008` | `should` | Write each constraint and index name in the migration instead of leaving Postgres to choose it. | A later migration can drop or change the object by a name the reviewer saw. | Pull request review |
| `database-009` | `must` | Hold a column's small fixed set of values in `text` with a `check` constraint, and don't create an `enum` type. | Postgres can't remove or reorder an `enum` value without recreating the type, and a `check` constraint changes in one migration. [Enumerated types](https://www.postgresql.org/docs/17/datatype-enum.html) | Pull request review |
| `database-010` | `should` | Use a lookup table with a foreign key instead of a `check` constraint when the values have their own attributes or change at run time. | Rows change without a migration, and the foreign key still guards the column. | Pull request review |
| `database-011` | `must` | Give each service its own database with an owner role, an app role, and a read-only role, and keep the service's tables in that database's `public` schema. | A leaked login exposes one service's data, and the provisioned grants apply to the tables in that schema. | Pull request review |
| `database-012` | `must` | Make each `id` primary key a `uuid` with the default `uuidv7()`, or a version 7 value from the app's UUID generator. Only a table whose `id` is the subject of a bearer token uses a random version 4 value from `gen_random_uuid()`, and its design says so. | Postgres 19 generates version 7 natively. Version 7 values sort by creation time, so new rows go to the end of the key's index. A version 7 `id` shows its creation time to a client. A predictable `id` helps an attacker guess or forge a bearer credential. Associated data for sealed data and certificate subjects need only a unique `id`, which version 7 provides. [UUID functions](https://www.postgresql.org/docs/19/functions-uuid.html) | Pull request review |
| `database-013` | `must` | Store each instant as `timestamptz`, without a precision modifier, and never as `timestamp`, `date`, or text. | `timestamptz` stores an absolute instant. Values from different sessions compare correctly, as `time-001` requires. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This) | Pull request review |
| `database-014` | `must` | Send and read each `timestamptz` value as a zone-aware instant, such as a Go `time.Time`, and never depend on the session's `TimeZone` setting. | Transaction pooling can give each transaction a different server connection. A session setting isn't a stable input there. | Pull request review |
| `database-015` | `must` | Store text as `text`, and enforce a length limit with a `check` constraint, not `varchar(n)` or `char(n)`. | `text` and `varchar` store data the same way, and changing a `check` constraint never rewrites the table. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This) | Pull request review |
| `database-016` | `must` | Store a document as `jsonb`, not `json`, and only when the code reads and writes it whole. | A value that a query filters or constrains needs a typed column. | Pull request review |
| `database-017` | `must` | Add a `check` constraint that fixes each `jsonb` column's top-level JSON kind, such as `jsonb_typeof(payload) = 'object'`. | Readers of the column can rely on its top-level kind. | Pull request review |
| `database-018` | `must` | Store money as a `bigint` count of millionths of a currency unit and end the column name with `_<currency>_micros`, as in `cost_estimate_usd_micros`. | `money` depends on the locale setting and floating-point types round decimal amounts. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This) | Pull request review |
| `database-019` | `must` | Declare each column `NOT NULL` unless null has a stated meaning, such as an `_at` column for an event that hasn't happened yet. | Code reads fewer cases, and a missing value fails at the insert instead of later. | Pull request review |
| `database-020` | `must` | Declare a foreign key constraint on each column that holds another row's `id`. | The database refuses an orphan row, whatever code wrote it. | Pull request review |
| `database-021` | `must` | Use `ON DELETE CASCADE` only when the child row can't exist without its parent, and otherwise leave the default `NO ACTION`. | A cascade deletes only rows that belong to the parent. The database refuses to delete a row that an independent row still references. [Constraints](https://www.postgresql.org/docs/17/ddl-constraints.html) | Pull request review |
| `database-022` | `must` | Create an index whose leading column is the foreign key column for each foreign key. | Postgres doesn't index the referencing side, and a parent delete or a join would otherwise scan the child table. [Constraints](https://www.postgresql.org/docs/17/ddl-constraints.html) | Pull request review |
| `database-023` | `must` | Declare a unique constraint on each column or column set that identifies a row outside the database, such as a provider's user ID. | Concurrent writers can't create a duplicate, and an upsert has a conflict target. | Pull request review |
| `database-024` | `should` | Add a `check` constraint for each rule on one row's values that the code relies on, such as a closed set of values or an order between two times. | The database refuses a bad row from any writer. | Pull request review |
| `database-025` | `must` | Give each table a `created_at timestamptz NOT NULL DEFAULT now()` column. | Every row shows when it arrived, which helps a reader trace an incident. | Pull request review |
| `database-026` | `must` | Give each table whose rows the code updates an `updated_at timestamptz NOT NULL DEFAULT now()` column, and set it to `now()` in every `UPDATE` statement. | A reader can tell when a row last changed. The statement shows the write, with no trigger to look up. | Pull request review |
| `database-027` | `must` | Delete a row that's no longer needed, and record an end state only in a column named for that state, such as `revoked_at`. | Queries see only live rows without a filter, and unique constraints and foreign keys keep their meaning. | Pull request review |
| `database-028` | `must` | Never edit, rename, or delete a migration file after it reaches the main branch. Fix it with a new migration. | Each database records the versions it has applied. A changed file leaves databases with different schemas at the same version. | Pull request review |
| `database-029` | `must` | Write each migration as an up file only, named `NNNN_<snake_case_description>.up.sql`, where `NNNN` is the next four-digit number. | golang-migrate orders files by number, and no deploy runs a down file. | Pull request review |
| `database-030` | `should` | Keep each migration file to one change, such as one new table with its constraints and indexes. | A failed migration points at one change, and a reviewer judges one change at a time. | Pull request review |
| `database-031` | `must` | Put a `CREATE INDEX CONCURRENTLY` or `DROP INDEX CONCURRENTLY` statement on an existing table alone in its own migration file. | golang-migrate runs a file's statements in one transaction, and Postgres refuses a concurrent index build inside a transaction. [`CREATE INDEX`](https://www.postgresql.org/docs/17/sql-createindex.html) · [golang-migrate](https://github.com/golang-migrate/migrate/blob/3d5d577b61933c0b7a28cad41058d42dc0c87abb/database/postgres/README.md) | Pull request review |
| `database-032` | `must` | Add an index to a table that already holds rows with `CREATE INDEX CONCURRENTLY`. | A plain index build blocks writes to the table until it ends. [`CREATE INDEX`](https://www.postgresql.org/docs/17/sql-createindex.html) | Pull request review |
| `database-033` | `must` | Add a foreign key or `check` constraint to an existing table as `NOT VALID`, then run `VALIDATE CONSTRAINT` in a later migration. | `VALIDATE CONSTRAINT` takes a lock that lets reads and writes go on. A plain add blocks writes during its scan. [`ALTER TABLE`](https://www.postgresql.org/docs/17/sql-altertable.html) | Pull request review |
| `database-034` | `must` | Keep the owner role's `lock_timeout` of 10 seconds or less in every migration. | A migration waiting on a lock queues every later query on that table, so it must give up fast and retry. | Pull request review |
| `database-035` | `must` | Change a column or table that the running release reads in two releases: add the new form in the first, and remove the old form only after no running release uses it. | The deploy agent can roll the service back without a schema change. | Pull request review |
| `database-036` | `must` | Change a column's type, or rename or drop a column or table that the running release reads, only through the two releases in `database-035`. | Each of these breaks the release that reads the old form, and a type change rewrites the table under an exclusive lock. [`ALTER TABLE`](https://www.postgresql.org/docs/17/sql-altertable.html) | Pull request review |
| `database-037` | `must` | Put an `UPDATE` or `DELETE` of existing rows in its own migration file, apart from schema changes. | A long data change in the same transaction holds the schema lock for its whole run. | Pull request review |
| `database-038` | `must` | Keep a test that applies every migration to an empty database and then checks that the database is at the latest version and not dirty. | Each migration runs in order in the test before a deploy applies it. | Pull request review |
| `database-039` | `must` | Run the migration test on the Postgres major version that production runs, connected as a role without superuser. | A migration that works only on another version or only as superuser fails in the test, not in a deploy. | Pull request review |
| `database-040` | `must` | Run migrations as the database's owner role over a direct Postgres connection that bypasses PgBouncer and any other connection pool. | Migration tools such as golang-migrate hold a session advisory lock, which transaction pooling breaks. | Pull request review |
| `database-041` | `must` | Connect a service at run time as its app role, and never as the owner role or a superuser. | A flaw in the service can't change the schema, and the app role's connection limit and timeouts apply. | Pull request review |
| `database-042` | `must` | Grant the app role only `SELECT`, `INSERT`, `UPDATE`, and `DELETE` on tables, and the read-only role only `SELECT`, through the default privileges that provisioning sets on the owner role. | Neither role can change the schema, and each new table gets its grants without a role name in the migration. [`ALTER DEFAULT PRIVILEGES`](https://www.postgresql.org/docs/17/sql-alterdefaultprivileges.html) | Pull request review |
| `database-043` | `must` | Use on a pooled connection only the SQL features that PgBouncer's feature list marks as supported in transaction pooling. | PgBouncer in transaction mode gives each transaction any server connection. Session state from `SET`, `LISTEN`, or `pg_advisory_lock` leaks to other clients or vanishes. [PgBouncer features](https://www.pgbouncer.org/features.html) | Pull request review |
| `database-044` | `should` | Use `SET LOCAL` and `pg_advisory_xact_lock` inside a transaction when a query needs a setting or a lock. | Both end with the transaction, so they're safe under transaction pooling. [PgBouncer features](https://www.pgbouncer.org/features.html) | Pull request review |
| `database-045` | `must` | Use only protocol-level prepared statements, such as those of the `pgx` driver, through PgBouncer, and keep PgBouncer's `max_prepared_statements` greater than zero. | PgBouncer tracks protocol-level statements across server connections only when that setting is greater than zero. [PgBouncer configuration](https://www.pgbouncer.org/config.html) | Pull request review |
| `database-046` | `must` | Never store a credential, token, or key in plaintext in a column. | A database dump, a backup, or a read-only login would otherwise expose it. | Pull request review |
| `database-047` | `must` | Store a sealed secret as `bytea` in a column named `<name>_sealed`, sealed with an authenticated cipher, with the row's `id` as associated data. | The name tells a reader that the column stores a sealed value, and a sealed value copied to another row fails to open. | Pull request review |
| `database-048` | `must` | Store the ID of the key that sealed a row's secrets in a `key_id text NOT NULL` column on the same row. | A key rotation can find and reseal each row that still uses an old key. | Pull request review |
| `database-049` | `must` | Use only extensions that the server's image installs, each at a version pinned in the image's build. | Every database on a server shares the installed files, and a pinned version rebuilds the same image. | Pull request review |
| `database-050` | `must` | List each extension a database uses in ops provisioning, which creates it as the superuser with `CREATE EXTENSION <name> VERSION '<version>'`. | `pgvector`, `pgvectorscale`, `pg_textsearch` and Apache Graph Extension (AGE) all need a superuser to create, and migrations run as the owner role without one. [`CREATE EXTENSION`](https://www.postgresql.org/docs/19/sql-createextension.html) | Pull request review |
| `database-051` | `must` | Start the first migration that uses an extension with `CREATE EXTENSION IF NOT EXISTS <name>`, and create the database's listed extensions as a superuser in the migration test before it applies the migrations. | The statement records the dependency in the schema. As the owner it passes only when provisioning created the extension, so a missing list entry fails in the test. | Pull request review |
| `database-052` | `must` | Change an extension's version in one change that bumps the image's pin and runs `ALTER EXTENSION <name> UPDATE TO '<version>'` in provisioning. | Postgres keeps the old catalog version after new files arrive, until `ALTER EXTENSION` runs. [`ALTER EXTENSION`](https://www.postgresql.org/docs/19/sql-alterextension.html) | Pull request review |
| `database-053` | `must` | Use an extension on a pooled connection without `LOAD` or a session `SET`: the server preloads any library that needs it, and provisioning sets any `search_path` the extension needs on the role with `ALTER ROLE ... IN DATABASE ... SET`. | Transaction pooling drops session state between transactions. A role setting applies to each new server connection. [PgBouncer features](https://www.pgbouncer.org/features.html) | Pull request review |
| `database-054` | `should` | Give each AGE graph a lowercase `snake_case` name. The schema and label tables that AGE creates for a graph fall outside `database-002` to `database-027`. | AGE names and shapes those tables itself, and a migration can't change them. | Pull request review |
| `database-055` | `must` | Give each table the plural name of the resource that its rows represent. Match the noun in the API collection name, as in `agent_launches` for `/agent-launches`. Don't add `_records`, `_rows`, `_table`, `_data`, `_entries`, or `_items` merely to say the table holds rows. | Every row is already a record. A generic suffix hides which resource the table holds. | Pull request review |
| `database-056` | `should` | When a table belongs to another resource, prefix its name with that resource's singular name, as in `agent_session_turns` for a table that belongs to `agent_sessions`. | The prefix tells a reader which resource the rows belong to. | Pull request review |
| `database-057` | `must` | If the rest of a numeric column's name leaves the unit unclear, end the name with an accepted suffix from the unit suffixes table below. Put the smallest named part last, as in `cost_estimate_usd_micros`, `size_bytes`, and `timeout_ms`. Never use a disallowed suffix from that table. For money storage, see `database-018`. | A reader can tell which unit, currency, and scale a column uses without guessing between seconds and milliseconds, bits and bytes, or ratios and percentages. | Pull request review |
| `database-058` | `must` | Store a duration as `bigint`, never `interval`. | A Postgres `interval` can include months, which vary in length. An integer count in a fixed unit makes elapsed time unambiguous. | Pull request review |
| `database-059` | `should` | Use `_ms` by default for duration columns, and use `_seconds` or `_days` only for coarse settings such as TTLs and retention. | Using one default unit avoids unnecessary conversions between duration columns, and coarse settings are still easy to read. | Pull request review |
| `database-060` | `must` | Hold the server's lock on its database as a session advisory lock, over a direct connection without a connection pooler. | The lock has to live exactly as long as one server's session. This is an exception for session state like the one for migrations in `database-040`, and `database-043` covers only pooled connections. | `//internal/adapter/outbound/store/postgres:postgres_test` with PostgreSQL and PgBouncer in CI, and pull request review |

### Unit suffixes

Instants keep `_at` and `_until` (`database-005`).

| Quantity | Accepted | Not accepted | Notes |
| --- | --- | --- | --- |
| Duration | `_ms`, `_seconds`, `_days` | `_s`, `_sec`, `_secs`, `_millis`, `_mins`, `_hrs` | Store as `bigint`, never `interval` (`database-058`). Use `_ms` by default for duration columns, and use `_seconds` or `_days` only for coarse settings such as TTLs and retention (`database-059`). |
| Data size | `_bytes` | `_kb`, `_mb`, `_gb`, `_kib`, `_mib` | Bytes only. |
| Rate | `_per_second`, as in `_bytes_per_second` | `_bps`, `_mbps` | `bps` can mean bits or bytes. |
| Money | `_<currency>_micros`, as in `_usd_micros` | `_cents`, `_dollars`, `_microusd` | Matches `database-018`. |
| Count | `_count`, or the noun counted (`_tokens`, `_vcpus`) | `_num`, `_qty`, `_cnt` | |
| Fraction | `_ratio` (0 to 1) | `_pct`, `_percent` | |

**Retired IDs (never reused):** none.

## How it's checked

Reviewers check each migration and each data access change against this page. A finding cites the rule ID. Each project with migrations needs a test in its repository's build that meets `database-038` and `database-039`.

Postgres truncates a name past 63 bytes without an error, so no check sees it, and `database-001` stays with review.

## Exceptions

A `must` rule requires compliance unless an exception here allows a departure. A `should` rule allows a departure when the author explains the reason.

- `database-020`: `secret_audit_events.secret_id` doesn't declare a foreign key, because an entry can precede its secret's record and remains after that record is gone.
- `database-012`: a singleton `schema_info` table stores exactly one row. It may use `id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1)`, because the fixed key keeps it to one row.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Naming standard](../../../../../rules/engineering/naming.yaml)
- [Time standard](../../../../../rules/engineering/time.yaml)
- [Security standard](security.md)
- [Go service standard](../../../../../rules/engineering/go/service.yaml)
- [Data formats standard](../../../../../rules/engineering/data-formats.yaml)
