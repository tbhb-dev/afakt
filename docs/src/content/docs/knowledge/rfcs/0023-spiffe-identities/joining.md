---
type: RFC Page
title: Joining a worker
description: How an operator creates a worker token, what the pasted string contains, each request of the join, how a worker renews its certificate, and where its lasting key is.
x-afakt-id: 01mb478zgjfzcr5vq2n68fkwbm
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T20:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, cli]
sidebar: {label: Joining a worker, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Joining a worker

A worker joins a server once. There's no shortcut for one that runs beside its server.

On both computers, the operator only runs a command:

![With the afakt command, the operator creates a worker token on the server and gets back one encoded string. On the worker's computer, the operator pastes the printed command. afakt worker join shows the server and asks. After a yes, it gives the string to the running worker over a local socket. There, the worker makes a certificate key and a lasting key. After connecting to the worker API, it checks that the server's certificate has the server's own ID. Then it sends the join token with a certificate request, the public half of the lasting key, and a statement signed with that key. In return, it gets the worker object, a certificate, and the trust bundle. With the new certificate, the worker requests its own object. Last, it reports to the command that it has joined.](./join.d2)

## The worker token

**It starts with `afakt worker token create`.** An operator runs that on the server's computer, through its Unix socket, or from a [signed-in `afakt`](../0022-passkeys-and-oauth/oauth.md#commands) somewhere else. The server creates a `WorkerToken`. Then the command prints another one, ready to paste on the worker's computer.

Later, an administrator can do the same on the web UI's page for workers.

| Command | Does |
| --- | --- |
| `afakt worker token create` | Creates a token, and prints the command for the worker |
| `afakt worker token list` | Shows each token with its ID, when it ends, and which worker used it. Never the token itself. It doesn't show a creator until people can sign in |
| `afakt worker token delete ID` | Ends a token that nobody has used |

The routes are in the REST API, in the group `workers`: `POST` and `GET /api/v1/worker-tokens`, and `DELETE /api/v1/worker-tokens/{id}`. Only the answer to the `POST` has the string.

### Who may do it

RFC-0022 has [one scope, `api`](../0022-passkeys-and-oauth/oauth.md#scopes), and no roles. That's enough for the first build:

| Caller | May create, list, and delete worker tokens and workers |
| --- | --- |
| The server's own user, on the Unix socket | Yes |
| A person, with a session or with a token of the scope `api` | Yes |
| A workload, with its token for the API | No, whatever a policy says |
| A worker | No. Its certificate works only on the worker API |

**What's missing for more than one person** is a narrower scope and a role for workers. They come with the [second person](../0022-passkeys-and-oauth/steps.md#work-left-out).

## The pasted string

The string is `afakt_wt_`, and then JSON in base64url:

```json
{
  "address": "https://worker-api.example.com:8443",
  "trustDomain": "prod.example.com",
  "trustBundle": {"spiffe_sequence": 1, "keys": ["…"]},
  "joinToken": "eyJhbGciOiJFUzI1NiIs…"
}
```

- **It has only letters, digits, `-`, and `_`,** so no shell changes it. JSON in quotes breaks in PowerShell and in some other shells.
- **The prefix** tells a person what the string is for, and helps a scanner for secrets to find a leaked one, as with [RFC-0022's tokens](../0022-passkeys-and-oauth/oauth.md#tokens).
- **It's about 1,600 characters long,** measured with one certificate in the bundle.
- **The trust bundle is in it,** and not only a hash, so the worker can check the server at the first connection. The [SPIFFE Runtime Environment (SPIRE)](https://github.com/spiffe/spire/blob/043b1c6929eb37571da19ad70b94715f27a1c076/doc/spire_agent.md) also has join tokens that work once. There, the bundle comes on its own, such as in a file that somebody copies.

**The join token is a JSON Web Token (JWT) in the SVID format.** Its subject is `spiffe://prod.example.com/worker-token/ID`, its only [audience](tokens-and-routes.md#audiences) is the worker API, and it ends after five minutes. An X.509-SVID would be the wrong format here. It has no audience, and its private key would have to be in the pasted command.

## The command on the worker's computer

`afakt worker join -` reads the string from its standard input. `--token STRING` and `--token-file PATH` work as well, but a program that lists processes shows `--token`.

1. It decodes the string, and refuses one with a missing part.
2. It shows the server and [asks](#the-question-before-a-join).
3. It finds the running worker by the [worker's own Unix socket](../0018-module-layout/wiring.md#the-administration-server), which only the worker's account can open.
4. It gives the worker the string, waits, and shows the result.

| Case | What the command says and does |
| --- | --- |
| There's no running worker | It says so, and shows how to start one. The token still works |
| The worker has a server already | It says which one and does nothing. `afakt worker leave` makes the worker forget it |

### The question before a join

```console
$ echo afakt_wt_eyJhZGRyZXNzIjoiaHR0cHM6Ly93b3JrZXIt… | afakt worker join -
Server:        https://worker-api.example.com:8443
Trust domain:  prod.example.com

This server can then run virtual machines on this computer and use its network.
Join it? [y/N] y
Joined prod.example.com as worker-example.
```

**A stranger's command looks the same as your own.** Whoever runs that server could then start virtual machines on your computer, and use its network from there. Outside a virtual machine, a server can't start a program on a worker. The question is the one moment when a person can notice a wrong name.

- **The answer comes from the terminal,** because the standard input has the string.
- **A script uses `--yes`.** Without a terminal and without `--yes`, the command does nothing.
- **It only helps against a mistake.** A stranger's command can have `--yes` in it, or be another command.

## The requests

The [worker API](tokens-and-routes.md#worker-api) uses Transport Layer Security (TLS) 1.3.

1. **First, the worker makes two keys.** One is for the certificate and stays in memory. A certificate request has its public half. The other is the lasting key, which the worker stores in the keychain before it sends anything. If that fails, the join ends here, and the token still works. A worker that has a lasting key already uses that one again.
2. **Then it connects, and checks the server.** The server's certificate has to come from the bundle in the string, and to have the ID `spiffe://prod.example.com/server`. **A certificate of the trust domain isn't enough,** because each worker and each workload has one too. In a [trial](changes-and-plan.md#trial-results), a worker's certificate passed the weaker check. The worker sends the token only after this check.
3. **`POST /v1/join` follows,** with the token in the `Authorization` header. Its body has the certificate request, the public half of the lasting key, a [statement](#the-signed-statement) signed with that key, and the worker's name. It also has the worker's version of afakt, and in `labels` its operating system, architecture, and hypervisor, because the server's record of a worker needs them.
4. **The server uses the token up and creates the `Worker`,** in one transaction. It makes the worker's ID itself. After the transaction, it signs the certificate, and answers 201 with the `Worker`, an X.509-SVID for `spiffe://prod.example.com/worker/ID`, and the current trust bundle.
5. **The worker connects again with its certificate** and sends `GET /v1/whoami`. The answer is the `Worker`, which completes the join.

**From the certificate request, the server takes only the public key,** and ignores names in it.

### A token works once

| Request with a token that somebody has used | Answer |
| --- | --- |
| The same lasting key, because the network lost an answer or the server couldn't sign | The same worker, with a new certificate |
| Any other key | 401 with `WorkerTokenUsed` |

- **Of all joins at once, one wins,** because one statement in the database marks the token as used. In a trial with 100 of them, one got a worker.
- **Without an answer, a worker asks again with its saved lasting key.** After a restart of its program, the operator pastes the same command again, or one with a new token after the five minutes.
- **`WorkerTokenUsed` can mean that a stranger was first.** The command says so, with the ID of the token. `afakt worker token list` shows which worker used it, and `afakt worker remove` ends that one.
- **A refused join doesn't use the token up.** If another worker [has the name](../../engineering/faults/worker-name-in-use.md), the answer is 409 with `NameInUse`. The operator picks another name and pastes the same command again.
- **A new token with a known lasting key gives the same worker,** unless somebody has removed that one. After a removal, the worker gets a new ID. A worker that kept its key but can't check the server anymore comes back this way.

## Renewal

`POST /v1/token` on the worker API gives the worker a new certificate. The request has a new certificate request, for a new key. Each answer has the current trust bundle, and the worker keeps that in its folder.

| The worker has | Proof |
| --- | --- |
| A certificate that works | That certificate |
| None, after a restart, or one that has run out | A statement, signed with the lasting key |

### The signed statement

For this, the worker connects without a certificate of its own, and checks the server's as at the join. Then it sends a JWT that it has signed itself, in the `Authorization` header:

| Part | Content |
| --- | --- |
| Header | `alg` is `ES256`, and `typ` is `afakt-worker-statement+jwt` |
| `iss` and `sub` | `spiffe://prod.example.com/worker/ID` |
| `aud` | `spiffe://prod.example.com/service/worker-api` |
| `exp` | Ten minutes from now, by the worker's clock |
| `csr_sha256` | The SHA-256 of the text in the field `certificateRequest` of the same HTTP request, in base64url without padding. That's the field's text after JSON decoding, and nothing parses or encodes it again |

The server finds the worker by `sub`, and checks the signature with the public key from the join.

**The certificate request stops a replay.** Somebody who sends the statement again also has to send the same certificate request. The answer is then a certificate for a key that only the worker has, so the server doesn't have to remember statements.

**The server only checks that the end hasn't passed, and doesn't set an upper limit,** because the worker's clock may be ahead. A limit wouldn't add anything, because the statement belongs to one certificate request, and is useless without that request's key.

**It isn't an SVID,** because the server's authority didn't sign it.

Its `typ` keeps it apart, which [RFC 8725](https://www.rfc-editor.org/rfc/rfc8725.html#section-3.11) recommends. JWT-SVIDs can't do the same, since their standard [allows only `JWT` or `JOSE`](https://github.com/spiffe/spiffe/blob/14c9d4ff5094a8a6bd1613136bba3d4e46a799f7/standards/JWT-SVID.md#23-type) there.

At the join, the request has such a statement too, with the join token's ID in `iss` and `sub`. It shows that the worker has the private half of the key that it registers.

## The lasting key

It's a key for signatures (ECDSA with P-256), and it doesn't end by itself. The worker reads it once at its start and keeps it in memory, so a keychain that locks later doesn't matter.

| Worker on | Place |
| --- | --- |
| macOS | Keychain |
| Windows | Credential Manager. The key is far smaller than [its limit](../../../../../constraints/windows-credential-size.yaml) |
| Linux with a desktop | Secret Service |
| Linux without one, or a container | A file that only the worker's user can read (mode `0600`), in the worker's own folder. In a container, the folder is on a volume |
| Any system, with `--key-in-file` or `AFAKT_NEXT_WORKER_KEY_IN_FILE=true` | The same file. On Windows, its access list lets only the worker's account, SYSTEM, and Administrators use it. A logon over SSH on Windows has no Credential Manager, so a worker that somebody starts that way needs this |

**In the first version, Linux with a desktop uses the file too,** with mode `0600`. The Secret Service comes later.

**The worker's item in a store has a name outside `afakt/`,** because the server's recovery deletes items there that it doesn't know.

**After the first version, the file is only for a worker without a keychain, or a person who chooses it.** RFC-0004 [encrypts the server's secrets](../0004-server-on-kubernetes/workers.md#a-store-for-secrets) in its database, with a key in a mounted file. A worker has no database, and only this one secret. Encrypting it with a second file beside it wouldn't keep anybody out who can read both. With `AFAKT_SECRET_KEY_FILE`, the worker does it anyway, because systemd can [seal that key to the machine](../../engineering/architecture/secrets/stores.md#linux-server). A copy of the disk is then useless elsewhere.

**The worker never picks another place by itself,** and a keychain that doesn't answer makes the join fail.

### A copied key

Somebody clones a virtual machine or restores a backup, and two computers have the same lasting key and the same folder.

**The [run number](tokens-and-routes.md#the-run-of-a-worker) shows it.** After an ordinary restart, the old process is gone, and nobody uses the lower number anymore. If a report with a lower run arrives more than a minute after one with a higher run, two programs are alive. Both may also have the same run. For that case, each program makes a random number at its start, and its reports have that too.

1. The server gives neither of them new work, and shows the condition `Duplicate` in `afakt worker list`. It also raises an alarm.
2. Workloads that run go on.
3. The operator turns the copy off, and restarts the right one. Its higher run ends the condition.

To keep both computers, run `afakt worker leave --new-key` on the copy, and join it with a new token.

**A thief who takes only the key** can avoid that by never sending a report. Each use of a lasting key has a [record](security.md#records) with the network address. An honest worker uses it only after a start or a sleep.

## After a join

- **What isn't secret goes into the worker's folder.** That's its own ID, and what the string says about the server.
- **`afakt worker remove` ends a worker on the server.** Its certificate and its lasting key stop working with the next request. On the answer 403 with `WorkerRemoved`, the worker ends its virtual machines and keeps their disks. It needs a new token to join again.
- **Only a join makes a worker.** A report only updates a worker, and keeps the name from the join.
