---
type: Architecture
title: Rotation and versions
description: How a person or a refresh gives a secret a new value, and how afakt recovers from a crash.
x-afakt-id: 01magajv3hegg8vngdg8bvvzcm
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:17:14Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:17:14Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Rotation, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rotation and versions

To give a secret a new value, a person **rotates** it. The server also does it alone when it **refreshes** a sign-in that changes in use. In both cases afakt writes a new version. This page is for people and agents who build the secrets service or the gateway.

## Versions

Each value is one item in the [store](stores.md), and nobody changes an item after writing it. The record in the database says which version is current.

To replace version 7, the secrets service takes these steps:

1. Take the [lease](#one-writer-at-a-time) for the secret. It reserves number 8 for this attempt.
2. Write the item for version 8.
3. Change the record from 7 to 8, only if it still says 7 and the lease hasn't changed hands.
4. Delete the item for version 7 after 10 minutes, or a longer time that the type sets, once the last request with it has ended.

Where the new value comes in depends on who wants it:

- **A refresh takes the lease first** and then runs the provider, because the provider spends the current refresh token. It has 2 minutes.
- **A rotation by a person runs the provider first.** It takes the lease only after the new value has passed its check. A sign-in can take 15 minutes, and refreshes go on in the meantime.
- **A `create` claims the name first.** It writes the lease row with the new ID and the name before it writes anything to the store. The record comes last.

A number belongs to one attempt, and a failed attempt leaves a gap. That way, two attempts never write the same item, even in a store that can't refuse the second one.

A crash after any step leaves at least one complete version. The other way was to overwrite one item in place. It lost because a crash halfway could leave neither the old value nor the new one, and because a reader couldn't tell which one it got.

People can't return to an older version. For a sign-in that changes in use, the vendor has already ended the old one. For a key, `rotate` with the old key does the same.

## Sign-ins that change in use

`codex-login` and `agy-login` contain a refresh token. Codex replaces its refresh token with each refresh, and a second use of the old one ends the whole sign-in. OpenAI's [advice](https://learn.chatgpt.com/docs/auth/ci-cd-auth) is one copy of `auth.json` for each serialized stream of work.

**afakt keeps one copy and lets one process refresh it.** Workloads never have a copy, so any number of them can use one secret at once.

![Workload 1 sends a model request to the LLM gateway. The gateway tells the secrets service that version 7 ends soon. The service takes the lease in the database and reserves version 8. Workload 2 sends a request, and the gateway waits for the same refresh. The service starts the provider with version 7 and gets a new value. It writes the item for version 8 to the store. Then it changes the record from 7 to 8 and ends the lease. With version 8, the gateway answers both workloads. Later, the service deletes the item for version 7.](./refresh.d2)

- **When:** shortly before the access token expires. A vendor's tool refreshes only when it's due. For Codex, that's about 5 minutes before the end or 8 days after the last refresh. A quiet secret refreshes too, so that it doesn't lapse from disuse.
- **How:** the [provider](providers.md) puts the current value in a new folder, and the vendor's own tool refreshes it there. For Codex that's an account query to its app server, and for `agy` it's the usage command. Neither sends a model request. afakt never calls the vendor's token address itself.
- **Meanwhile:** requests go on with the current version as long as it's valid. Otherwise they wait for up to 60 seconds, and then the agent gets an [error that it can retry](failures.md).

### Refused requests

A 401 from the vendor doesn't prove that the secret is bad. The workload wrote the rest of the request, and it can provoke a 401 as often as it likes. For that reason:

- It starts a refresh only if the access token is old enough to be the cause, and at most once in 10 minutes.
- After any other 401, the server [checks](types.md#contents-of-a-type) the secret itself. Only when that check fails too does the state become `needs-rotation`.

## One writer at a time

A **lease** is a row in the database (proposed). That row says which server instance may write a new version of a secret, and until when. It also has a counter. Its end time is 90 seconds ahead, and the holder extends it while the provider runs. Another instance can take it over only after the end time, and doing so raises the counter.

- Within one server, callers wait for the refresh that already runs. Only the first one starts it.
- Across servers, the lease decides. The others read the record again until it shows a new version.
- `afakt secret rotate` and `delete` take the same lease. While a refresh runs, they wait for it, which takes 2 minutes at most.

Locking the row in an open transaction was the other way. It lost because a refresh runs another program for seconds or minutes, and an open transaction for that long blocks the database's cleanup. A lock in the memory of one server isn't enough either, because two instances don't share it.

A lease can't stop a paused server that wakes up after its end time. But its counter is then out of date, and at step 3 its change to the record fails. By then it may have used the refresh token a second time, though. To make that rare, the server checks the lease again right before it starts the vendor's tool, and stops the tool when it can't extend the lease.

## After a crash

A server that takes over an expired lease looks for the new value in this order:

1. **An item with a higher version in the store.** The crash came between steps 2 and 3. The server changes the record to that version.
2. **A folder of the interrupted refresh on this machine.** The vendor's tool may have written a new sign-in there. If it differs from the current version, the server stores it as the next one.
3. **Neither.** After one more look in the store, the refresh token counts as spent. The server never tries it again, and sets the state to `needs-rotation`, unless the lease shows that the vendor's tool hadn't started.

For the third case, the holder writes to the lease row right before it starts the vendor's tool. That one write shows whether the vendor could have seen the refresh token.

After a crash during `create`, the next start finds a lease without a record. It deletes the item with that ID, and the name is free again.

A restart of the machine clears a folder in memory. If the power fails in the second between the vendor's answer and step 2, a person has to sign in again. afakt can't prevent that.

## Rotation by a person

`afakt secret rotate NAME` runs the same provider as `create`. It keeps the name, the ID, and everything that uses the secret.

- **The old value works until the new one passes its check.** If the vendor refuses the new value, nothing changes.
- **The account has to match.** A `codex-login` for another account fails with `account-mismatch`. Create a second secret for that.
- **afakt can't revoke the old value at the vendor.** After the switch, the command prints where to do that. Until a person does that or the old token expires, the vendor still accepts it.
- **After a leak,** revoke at the vendor first and rotate second. Revoking stops the thief, and rotating only moves afakt to a new value.

`rotate` replaces the value, and [`update`](../../../../reference/commands/afakt/afakt-secret-update.1.md) changes what afakt says about the secret. `update` has no option for a value, so a mistyped option can never overwrite one.

## Expiry

The server compares `expires_at` with the clock once an hour. It warns 30 days, 7 days, and 1 day ahead. `afakt secret list` and the web UI show the warning, and notifications can use it as an event. After the date it goes on using the value until the vendor refuses it, because the date can be an estimate.

A renewal needs a person for each of the first six types. For `claude-code-oauth-token` that's once a year.

## Deletion

`afakt secret delete` refuses while a profile or a setting refers to the secret, unless the caller adds `--force`. After that, the server takes three steps:

1. It sets the state to `deleted`. From then on, nobody gets a new grant, and the name is free again.
2. Every item of the secret goes from the store.
3. Record and audit entries remain.

If step 2 fails, a job repeats it until it succeeds, and the command says so.

## Open questions

1. **Does `agy` replace its refresh token at each use?** Google's documentation doesn't say. Recommendation: treat it like Codex, which is safe in either case.
2. **How does a person repair a refresh that a crash interrupted, if nobody is there?** Recommendation: nothing automatic. The state `needs-rotation` and a notification are enough, because only a person can sign in.
