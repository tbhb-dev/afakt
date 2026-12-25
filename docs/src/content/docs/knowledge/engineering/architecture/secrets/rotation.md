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
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rotation and versions

To give a secret a new value, a person **rotates** it. The server also does it alone when it **refreshes** a sign-in that changes in use. Both write a new version. This page is for people and agents who build the secrets service or the gateway.

## Versions

**Each value is one item in the [store](stores.md), and nobody changes an item after writing it (proposed).** The record in the database says which version is current. To replace version 7, the secrets service takes these steps:

1. [Lock](#one-writer-at-a-time) the secret. The lock reserves number 8 for this attempt.
2. Write the item for version 8.
3. Change the record from 7 to 8, only if it still says 7, and release the lock.
4. Delete the item for version 7 after 10 minutes, once the last request with it has ended.

A failed attempt leaves a gap in the numbers, so two attempts never write the same item. A crash after any step leaves at least one complete version. Overwriting one item in place lost, because a crash halfway could leave neither value.

- **A refresh takes the lock first,** because the vendor's tool spends the current refresh token.
- **A rotation by a person calls the provider first,** and takes the lock when it has a checked value. A sign-in can take 15 minutes, and refreshes go on in the meantime.
- **A `create` takes no lock.** It writes the [`created` audit record](access.md#audit-records) with the new ID first, which only says that it's about to start, then the item, and the record last.

**The gateway closes a connection that outlasts its version (proposed).** In a test, Codex ran a whole turn over one WebSocket, and finished it with the old key. After a rotation by a person, or at the end of a grant, the gateway lets the answer under way finish. Then it closes the connection, and Codex connects again.

People can't return to an older version. For a key, `rotate` with the old key does the same.

## Sign-ins that change in use

**afakt keeps one copy of a sign-in, and refreshes it only in the server.** `codex-login` and `agy-login` contain a refresh token. With each refresh, Codex replaces it. A second use of the old one fails, and [can end the whole sign-in](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.14.2). OpenAI [advises](https://learn.chatgpt.com/docs/auth/ci-cd-auth) one copy for each stream of work too.

Workloads have no copy, so any number of them can use one secret at once.

![Version 7 ends in 5 minutes. The secrets service locks the secret and starts the vendor's tool. Meanwhile, workload 1 goes on with version 7. The service writes the item for version 8 and changes the record. From then on, new requests use version 8, starting with one from workload 2. Later, the item for version 7 goes.](./refresh.d2)

- **How:** the vendor's own tool refreshes the value in a [temporary home](providers.md#vendors-tools), within 2 minutes. For Codex that's an account query to its app server, and for `agy` it's the usage command. Neither sends a model request, and afakt never calls the vendor's token address itself.
- **When:** right before the access token expires. That includes secrets that nobody uses, because a sign-in can lapse. The tool refreshes only a token that's due:
  - **Codex** refreshes from 5 minutes before the token's end. Only [the source](https://github.com/openai/codex/blob/cbb138b70e02f03cdc676cd14fc47ebd919b86b8/codex-rs/login/src/auth/manager.rs#L252-L253) says that. For a token without a readable end, it's 8 days after the last refresh, and a test with a made-up sign-in agreed.
  - **`agy`** has no documented time. In a test, it refreshed a token with 5 seconds left. On Linux, version 1.5.32 wrote the new sign-in to a second file beside the old one. The provider keeps only the new one.
- **Meanwhile:** requests go on with the current version as long as it's valid. Otherwise they wait for up to 60 seconds, and then the agent gets an [error that it can retry](failures.md#running-agents).

### Refused requests

A 401 from the vendor doesn't prove that the secret is bad. A workload writes the rest of the request, and can provoke a 401 as often as it likes. The agent gets that 401 unchanged. The LLM profile shows the reason `secret-refused` beside its state until the vendor accepts the secret again or the profile gets another one. The server also runs a [check](providers.md#checks) of the stored value:

- **For `codex-login` and `agy-login`, the check is a refresh,** under the lock. A changed value becomes a new version.
- **At most one check for each secret runs at a time,** and none starts within 10 minutes of the last one.
- **Only `value-refused` changes the state** to `needs-rotation`. After `check-failed`, it stays.

## One writer at a time

A **lock** is a row in the database (proposed). It has the reserved version. While a refresh runs, other callers wait for its result, and so does `afakt secret rotate`, for 2 minutes at most. A [`delete`](#deletion) doesn't wait.

**The lock has no end time, because the first version runs one server.** A server has to hold its database's lock before it cleans up after a crash or hands out a value, and a second one fails with `server-already-running`:

- **SQLite:** the server holds the system's lock on a file beside the database. Its name is the database's name plus `.lock`. When the process ends, even in a crash, the system releases it.
- **PostgreSQL:** the server holds a [session-level advisory lock](https://www.postgresql.org/docs/current/explicit-locking.html) on a connection of its own, without a pooler. It refuses a pooler for that connection, which it knows by the process ID that the connection reports. A server whose only address leads through a pooler takes no lock and starts with secrets unavailable, until `AFAKT_POSTGRES_DIRECT_URL` gives it a direct address. It asks PostgreSQL to notice within about a minute that a holder's machine or network has gone away.

**A PostgreSQL server loses the lock permanently if it loses the connection.** Before it hands out a value or writes a record, the server sends a query on the lock's session. Without an answer it does neither, until it starts again.

An open transaction as the lock lost, because a long one blocks the database's cleanup.

## After a crash

At its start, the server looks at each item in the store that has no record. A `created` audit record with the item's ID (later, the [intent of `secrets.create`](../audit/storage.md#tables)) means an interrupted `create`. The server then deletes the item. An item without that record stays, because an older backup of the database can lack its record.

The server also looks at each lock that's left. When only the provider or the vendor's tool failed, it does the same right away. For a refresh or a rotation, it looks for the new value in this order:

1. **An item with the reserved version in the store.** The server changes the record to that version.
2. **The folder of the interrupted refresh.** The server calls [`Refresh`](providers.md#the-interface) with it once more, and gets the newer sign-in from there.
3. **Neither.** The current version stays, and the server [checks](providers.md#checks) it.

afakt can't prevent one case. If the power fails between the vendor's answer and the write to the store, a folder in memory disappears too. Then the current version has a spent refresh token. The vendor refuses it at the check or at the next refresh, and a person has to sign in again.

## Rotation by a person

[`afakt secret rotate`](../../../../manual/reference/commands/afakt/afakt-secret-rotate.1.md) calls the same provider as `create`. It keeps the name, the ID, and everything that uses the secret.

- **The account has to match,** where the type can tell it. Otherwise the command fails with `account-mismatch`.
- **afakt can't revoke the old value at the vendor.** The command prints where to do that. [After a leak](exposure.md#after-a-suspected-leak), revoke first and rotate second.
- **A GitHub App can have more than one key (proposed).** Create the new one at GitHub, rotate, and delete the old one there.

## Expiry

Once an hour, the server compares `expires_at` with the clock. It warns 30 days, 7 days, and 1 day ahead, in `afakt secret list`, and notifications can use it as an event. After the date it goes on using the value until the vendor refuses it, because the date can be an estimate.

## Deletion

`afakt secret delete` refuses while a profile or a setting refers to the secret, unless the caller adds `--force`. Then the server takes these steps (proposed):

1. **It ends every [grant](access.md#grants) of the secret in its memory, and gives out no new one.** The gateway drops the value. Requests that it has already sent to the vendor finish. The next request of each launch [fails](failures.md#running-agents).
2. **It deletes every item of the secret from the store,** also a new one from a refresh. If a refresh still runs, it can't write another one.
3. It sets the state to `deleted` and writes the [audit record](../audit/writing.md#effect-first), in one transaction. The name is free again.

The secret's record remains, and its audit records do [for their time](../audit/storage.md#how-long-records-stay).

**The first step waits for nothing,** neither for a refresh that has the lock nor for the database. If a later step fails, a job repeats it until it succeeds, and the command says which one. Without a working database, it fails with `not-saved`.

**What if the server restarts before the database knows?** The record still says that the secret is ready. Its value is gone, so no grant can load it, and the state becomes `missing`. If the store didn't answer either, the secret works again after the restart. The command says that too, and the person repeats it.

Keeping the value until the last launch ends lost, because `--force` should stop the use.

## Open questions

1. **Does Google replace the refresh token of `agy` at each use?** Its documentation doesn't say, and no test recorded a real answer. Recommendation: treat it like Codex, which is safe in either case.
