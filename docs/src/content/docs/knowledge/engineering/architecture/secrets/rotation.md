---
type: Architecture
title: Rotation and versions
description: How a person or a refresh gives a secret a new value, and how afakt recovers from a crash.
x-afakt-id: 01magajv3hegg8vngdg8bvvzcm
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T04:53:12Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T04:53:12Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Rotation, order: 5}
x-afakt-paths:
  - internal/adapter/outbound/secretprovider/agylogin/
  - internal/adapter/outbound/secretprovider/codexlogin/
  - internal/app/secrets/creator.go
  - internal/modules/secrets/internal/adapters/agylogin/
  - internal/modules/secrets/internal/adapters/codexlogin/
  - internal/modules/secrets/internal/app/secret_create.go
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/one-server-per-database.yaml
    - ../../../../../../requirements/server/one-server-per-folder.yaml
    - ../../../../../../requirements/server/renew-sign-in.yaml
    - ../../../../../../requirements/server/sign-ins-after-restart.yaml
    - ../../../../../../constraints/codex-sign-in-one-copy.yaml
    - ../../../../../../constraints/pgbouncer-session-locks.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rotation and versions

To give a secret a new value, a person **rotates** it. The server also does it alone when it **refreshes** a sign-in that changes in use. Both write a new version. This page is for people and agents who build the secrets service or the gateway.

## Versions

Each value is the encoded [`data`](types.md#data), in one immutable item in the [store](stores.md). The database record says which version is current. To renew version 7, the server takes these steps:

1. Check that it holds the database lock. Share the renewal with other callers for the same secret.
2. Read the current value through an audited profile grant. Have `agy` or Codex renew it in a private temporary home.
3. Write the new item as version 8. Change the record from 7 to 8, only if it still says 7 and the secret is still present.
4. Delete version 7 as soon as the record names version 8. Requests already using version 7 have the value in memory.
5. Remove the temporary home after saving the replacement. If the save fails, retry with the same replacement after a minute, while the server runs and holds the lock. If the store can still finish the failed write, retry when that write ends.

## Sign-ins that change in use

Through an `agy` or `codex` profile, a request starts renewal when its access token has less than four minutes left, or has ended. [`agy`](providers.md#renewing-agys-sign-in) gets 45 seconds to renew it, and [Codex](providers.md#renewing-codexs-sign-in) five minutes. Workloads receive only the placeholder credential.

**A renewal doesn't lose a sign-in,** because the vendor accepts a refresh token only once. Before the tool runs, the saved `data` has to fit its schema, and the store has to take the longest item that a renewal can make, about 192 KiB. Afterward, the limit for new secrets doesn't apply: the server saves the file byte for byte, also if the encoded `data` is over 32 KiB.

The end of an access token isn't the end of the sign-in. After two weeks without the server, the next request renews it.

![A workload request triggers renewal. The server saves a new version and deletes the old item before forwarding the request.](./refresh.d2)

Each caller gets up to 60 seconds for renewal and another read of the profile. Renewal continues if the caller leaves. After a failure, the server can still forward a request with an unexpired token. A failure delays the next run of the program for at least a minute. The server renews a sign-in only when a workload uses it.

### Refused requests

A 401 from the vendor doesn't prove that the secret is bad. A workload writes the rest of the request, and can provoke a 401 as often as it likes. The agent gets that 401 unchanged. The LLM profile shows the reason `secret-refused` beside its state until the vendor accepts the secret again or the profile gets another one. The plan calls for a check after a 401.

## One writer at a time

The server shares one renewal for each secret. The database lock also keeps another server from using the same stored refresh token. A stopping server stops retrying saves and waits up to two minutes for work it already admitted. Then the program ends. That cuts off a Codex renewal that still runs, and can cost the sign-in. If the server loses the lock, it interrupts renewals and leaves any saved item for the next server to recover.

**The lock has no end time, because the first version runs one server.** A server has to hold its database's lock before it cleans up after a crash or hands out a value, and a second one fails with `server-already-running`:

- **SQLite:** the server holds the system's lock on a file beside the database. Its name is the database's name plus `.lock`. When the process ends, even in a crash, the system releases it. A server with PostgreSQL holds this lock too, for its folder, so no other server uses the same `link.sock` and `sign-ins`.
- **PostgreSQL:** the server holds a [session-level advisory lock](https://www.postgresql.org/docs/current/explicit-locking.html) on a connection of its own, without a pooler. It refuses a pooler for that connection, which it knows by the process ID that the connection reports. A server whose only address leads through a pooler takes no lock and starts with secrets unavailable, until `AFAKT_POSTGRES_DIRECT_URL` gives it a direct address. It asks PostgreSQL to notice within about a minute that a holder's machine or network has gone away.

**A PostgreSQL server loses the lock permanently if it loses the connection.** Before it hands out a value or writes a record, the server sends a query on the lock's session. Without an answer it does neither, until it starts again.

## After a crash

At its start, the server looks at each item in the store that has no record. A `created` audit record with the item's ID (later, the [intent of `secrets.create`](../audit/storage.md#tables)) means an interrupted `create`. The server then deletes the item. An item without that record stays, because an older backup of the database can lack its record.

Before renewing a used sign-in, the server looks for saved items newer than its record. It promotes the newest saved version and deletes the older items. A database error that leaves the result of the move uncertain leaves both items in the store until the server can read the record again.

If the server stops after Google or OpenAI accepted the old refresh token but before it saves the replacement in the store, [a person may have to sign in again](../../faults/sign-in-not-renewed.md).

## Rotation by a person

[`afakt secret rotate`](../../../../manual/reference/commands/afakt/afakt-secret-rotate.1.md) is a future command. Its design uses the same provider as `create`. It keeps the name, the ID, and everything that uses the secret.

- **The account has to match,** where the type can tell it. Otherwise the command fails with `account-mismatch`.
- **A running workload gets the new value** (planned). The server sends it to each instance that has an entry for the secret. The next request uses it, and requests that run finish with the old one. Until RFC-0019's [step for renewal](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), a running workload keeps the old value.
- **A signing key is different.** Instances that already run [keep signing with the old one](../../../rfcs/0009-credential-brokering/signing.md#the-secret-type-ssh-key) until they end (proposed), unless somebody deletes the secret.
- **afakt can't revoke the old value at the vendor.** The command prints where to do that. [After a leak](exposure.md#after-a-suspected-leak), revoke first and rotate second.
- **To replace a GitHub packages token,** create a new token at GitHub, store it under a new name, and revoke the old token when you no longer need it.

## Expiry

Once an hour, the server compares `expiresAt` with the clock. It warns 30 days, 7 days, and 1 day ahead, in `afakt secret list`, and notifications can use it as an event. After the date it goes on using the value until the vendor refuses it, because the date can be an estimate. The exception is a GitHub packages token: after its exact date, the server no longer uses it to pull images.

## Deletion

`afakt secret delete` refuses while a profile or a setting refers to the secret, unless the caller adds `--force`. Then the server takes these steps (proposed):

1. **It ends every [grant](access.md#grants) of the secret in its memory, and gives out no new one.** The gateway drops the value. Requests that it has already sent to the vendor finish. The next request of each launch [fails](failures.md#running-agents). Requests with a [workload's entry](access.md#values-for-the-entries-of-a-workload) don't finish (planned): their proxy ends them, because a clone can run for a long time.
2. **It deletes every item of the secret from the store,** also a new one from a refresh. If a refresh still runs, it can't write another one.
3. It sets the state to `deleted` and writes the [audit record](../audit/writing.md#effect-first), in one transaction. The name is free again.

The secret's record remains, and its audit records do [for their time](../audit/storage.md#how-long-records-stay).

**The first step waits for nothing,** neither for a refresh that has the lock nor for the database. If a later step fails, a job repeats it until it succeeds, and the command says which one. Without a working database, it fails with `not-saved`.

**What if the server restarts before the database knows?** The record still says that the secret is ready. Its value is gone, so no grant can load it, and the state becomes `missing`. If the store didn't answer either, the secret works again after the restart. The command says that too, and the person repeats it.

Keeping the value until the last launch ends lost, because `--force` should stop the use. Until somebody builds withdrawal, only the end of a workload takes a value back from its proxy.

## Open questions

1. **Does Google replace the refresh token of `agy` at each use?** Its documentation doesn't say, and no test recorded a real answer. Recommendation: treat it like Codex, which is safe in either case.
