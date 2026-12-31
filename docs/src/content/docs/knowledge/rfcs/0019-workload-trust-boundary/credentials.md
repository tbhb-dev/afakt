---
type: RFC Page
title: Credentials from the server to the proxy
description: How a credential gets from the server through the supervisor to the workload proxy, how it's renewed and taken back, the two kinds for GitHub, pushes, signatures, and requests that match no entry.
x-afakt-id: 01mb38ej1wfd5s4e2nnyr4gnj5
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T10:38:04Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets, security]
sidebar: {label: Credentials, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Credentials from the server to the proxy

## Who adds it

The operator decided that the proxy injects each credential, and that the supervisor gets it from the server for that. Model accounts and signing keys never leave the server:

| Credential | Who uses it | Who calls the site |
| --- | --- | --- |
| `http`, `githubPersonalAccessToken`, `githubAppInstallationToken`, and `gitPush` | Proxy | Proxy |
| Model account, from `llmProfile` | Server, in the [LLM gateway](../../engineering/architecture/workloads/network-credentials.md#a-model-request) | Server |
| `gitSigning` | Server, [which signs](#signatures) | Nobody |

**Model accounts stay in the server for reasons of their own.** Codex demands a [new sign-in](../../../../../constraints/codex-sign-in-one-copy.yaml) after two programs have renewed the same one, so one place has to do it. Somebody also has to count the spending of all workloads together.

An older version of RFC-0009 had the server add each credential and call the site. That's out, and so is a supervisor that makes the request. **The [first version](steps.md#the-first-version) has only `githubPersonalAccessToken`,** for GitHub's API. It has neither the audit record for each value nor renewal, withdrawal, or a limit without the server.

## The path of a credential

![The supervisor requests the values of its instance from the server. There, afakt checks the right and the host names, and records each value before it goes out. The supervisor passes each one on to the proxy, unread and without a copy. After that, a program's request arrives at the proxy. If no entry matches, it goes on to the site unchanged. Otherwise, the proxy adds the credential first. The site's answer goes back to the program. With redaction, a later step, matching values in its headers are replaced. A new value, or the end of one, takes the same path later.](./request.d2)

### From the server to the proxy

1. **The supervisor sends one request.** It does that on the supervisor-server connection, after the proxy has reported its sandbox and before the virtual machine boots. The [first version](steps.md#order-of-the-start), without a sandbox, started the machine first. A machine that boots ahead of its workload gets the values once it has one. The request lasts as long as the instance runs, and doesn't refer to an entry or a secret. With a token, the supervisor [opens it again with each new one](processes.md#connections-to-the-server).
2. **The server decides by its own record.** The request shows which instance asks, with the worker's claim in the first version and a [token](../0023-spiffe-identities/tokens-and-routes.md#workload-api) later. The server's record has the entries. For each one, it checks the right to use the secret and the secret's state. The entry's host name also has to be one of the [secret's own](../0009-credential-brokering/rules.md#secret-types).
3. **The server records it, and then sends it.** Each value that it gives out gets an [audit record](../0009-credential-brokering/requests.md#records) first, with the instance, entry, host name, secret, and version. Without the record, the value stays in the server.
4. **Each message goes on to the proxy.** It has the entry's name, the version, the host names, and the value as a block of bytes with its length. The supervisor copies the block into the supervisor-proxy pipe without decoding it, and overwrites its buffer.
5. **In the proxy, the value is in memory,** and only for requests that match that entry.

**An entry without a value has a reason in its place,** such as `SecretNeedsRotation`. A matching request then gets `403` or `503` with it, as [RFC-0009 has it](../0009-credential-brokering/requests.md#changes-to-a-running-instance), and never goes out without a credential. E2B's sandboxes [send it without the header](https://docs.e2b.dev/secrets/inject) in that case, which looks like a wrong token to a program.

**All entries come at the start,** and not at their first use. Waiting would need one more message, and would only help after a compromise.

### Forbidden places for a value

| Place | Why not |
| --- | --- |
| Arguments and variables of a process | Other programs of the same user can read them |
| A file, also the saved memory of a suspended instance | The supervisor doesn't write it, and the proxy can't open a file |
| A log, an error, or an audit record | The value has the type `secret.Data`, which [prints as `[secret]`](../0010-secret-types/types.md#the-provider-interface) |
| A core dump | Both processes turn them off, as the [server plans to](../../engineering/architecture/secrets/exposure.md) |
| The guest | afakt never puts a value there. It only goes into a request to a site, which can repeat it in an answer |

**Freed memory is the exception.** Go can leave an old copy there until other data replaces it. The supervisor overwrites its own buffer, but the library for encryption has more of them. After it has passed the value on, no variable of the supervisor has the value, and that's as far as the promise goes.

### Renewal

**The server does it, and the open request brings the result.** Neither process on the host has a timer for that.

| Case | What happens |
| --- | --- |
| A token of a GitHub App works [for one hour](../../../../../constraints/github-token-one-hour.yaml) | The server requests the next one 10 minutes before the end and sends it. The old one isn't revoked, because a clone may still use it |
| Somebody rotates a secret | The server sends the new version at once |
| A token without an end that afakt knows | Nothing, until somebody rotates it |

The next request uses the new value. Requests that run finish with the old one.

### Taking a credential back

| Change | What happens |
| --- | --- |
| Somebody removes an entry or the right to use the secret, or deletes the secret | The server sends the entry's name without a value. Within 1 second, the proxy forgets the value and closes each connection that used it, also in the middle of a request |
| The instance ends | When the server answers `InstanceEnded` or `InstanceSuperseded`, the supervisor tells the proxy to forget every value at once. Then it ends the proxy and the virtual machine itself, without waiting for its worker. The server revokes each token that it requested for the instance |
| The supervisor-server connection is down | The change waits for it. [After 5 minutes](#while-the-server-is-away), the proxy forgets the values anyway. To be faster, end the workload, with an order that needs the server but not this connection. Without the server, the worker and the supervisor end an instance only at its time limit |

- **Each connection to a site belongs to one entry and one version of its value,** so the proxy can end the right ones. OpenShell [does the same](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-core/src/secrets.rs#L285).
- **Later requests to that destination go on without the credential,** as RFC-0009 says.
- **At the site, a secret that a person stored still works.** afakt can't revoke it there.

### While the server is away

| What | While the server is away |
| --- | --- |
| Model requests and signatures | Fail at once |
| Requests that match an entry, also a clone that runs | Go on for 5 minutes (proposed). Then the supervisor tells the proxy to forget the values. That ends running requests, and new ones get `503` |
| Other connections | Go on. Once a workload has rules from the server, [they end after the same 5 minutes](../../engineering/architecture/workloads/network-policies.md#age-limit-of-the-rules) |
| A new workload | Doesn't start |

- **One timer serves both, and it's the supervisor's.** It starts when the supervisor-server connection breaks or stops answering HTTP/2's own `PING`, which `main` already sends to the server. **It stops only when the server has sent the values again.** A connection that's back isn't enough, because a server that has restarted answers `PING` and may still refuse the supervisor's requests.
- **Once the connection is back, the server sends every value again,** with a record for each. The proxy then replaces its whole set. That covers each change that it missed, without a list of changes.

A restart of the server takes less than 5 minutes. A clone goes on through it.

## Kinds for GitHub

**A value takes the same path for both types of secret. The risk differs:**

| | `github-app` | `github-token`, a personal access token |
| --- | --- | --- |
| What the proxy gets | A new token that the server requests for this entry. The App's private key stays in the server, which is a reading of the decision and not a part of it | The personal token itself |
| How long it works after somebody stole it | [One hour at most](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app). The server revokes it earlier, when the instance ends | Until the day that the person chose, which [can be never](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens). It doesn't end with the workload |
| What it can reach | The entry's repositories, and only to read them. With `gitPush`, to write to one | Whatever the token may do. In [GitHub's API](../0009-credential-brokering/rules.md#githubs-api), the workload can do that too. A fine-grained one has the repositories and permissions of one owner that the person picked. A classic one gets every repository that the person can access |
| How to take it back | Remove the entry, or end the workload | Delete the token [in GitHub's settings](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens), and store a new one with `afakt secret rotate` |
| Work for the person | Create an App once, and install it for each owner | A minute |

**Recommended for Git: `github-app`.** afakt refuses neither. For the API, take the personal token. A personal token fits where nobody can install an App. Then take a fine-grained one with an end date, which can only read the repositories that the work needs.

## Pushes

**A push goes the same way.** The decision doesn't mention pushes, so this is a reading of it. A `gitPush` entry allows [one commit on one branch](../0009-credential-brokering/signing.md#gitpush).

1. Git first asks for the list of branches, with `service=git-receive-pack`. The proxy adds the credential and connects to the forge itself. Before that, Git [may also read](../0009-credential-brokering/signing.md#gitpush) from the repository, which a `gitPush` entry doesn't cover.
2. The push then starts with its list of changes. The proxy reads that list and compares both commits and the branch with the entry, [because nothing else can](../0009-credential-brokering/signing.md#the-reason-for-checking-a-push).
3. Only if it's this one change does the proxy connect, and send the list and the files on. It doesn't read the files. By default, they have [a limit](denial-of-service.md#limits-of-a-workload) of 2 GiB and one hour, and people can set both.
4. The list may have `shallow` lines before the change. An empty list of four bytes, `0000`, also passes, because Git sends it first when a push is large. Anything else gets `403`, and the forge doesn't hear of it.

**The conditions, the limits, and the workflow with three workloads stay as RFC-0009 has them.** Only the place changes, from the server to the proxy.

## Signatures

**The server signs, as RFC-0009 says.** A program's request to the SSH agent goes from the guest to the proxy, and on the proxy-server connection to the server. The proxy passes it on unread, with a limit of 16 KiB.

| | |
| --- | --- |
| **Stays** | The key in the server, which only lists it or signs with it. The namespace `git`. The [record before each answer](../../../../../requirements/server/signature-recorded-first.yaml). Without the server, a commit fails |
| **Changes** | The proxy opens the stream, and not the supervisor. A [token for signatures](../0023-spiffe-identities/tokens-and-routes.md#audiences) says which instance asks, in place of the key of the boot |
| **New** | [A limit](denial-of-service.md#limits-of-a-workload) on the number of signatures, because each one writes a record |

## A rule or a placeholder

**A rule picks the credential.** An entry's host name, path, and method decide. That's the choice of RFC-0009, and the research confirms it. A placeholder as the way to pick it stays rejected:

- **It doesn't stop hostile code,** which reads the placeholder and uses it.
- **It needs more code that reads hostile input.** The proxy would have to find it in headers, encoded passwords, queries, and bodies. In one product, that's [about 4,100 lines](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/crates/network/lib/engine/secrets/handler.rs) before its tests, and it had to [catch placeholders](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/docs/changelog/2026-05-15.mdx) that a program encodes or splits.
- **It has one real advantage:** the program shows which request it means. A path in the entry does that too, and two entries with [different secrets for one request](../0009-credential-brokering/rules.md#overlaps) aren't possible.

**An entry can still have a [placeholder](../0009-credential-brokering/rules.md#placeholders), as a check after the match.** It's for programs that refuse to start without a token, and it shows a wrong setup at the first request. GitHub's own sandbox gives Copilot [a made-up token in the right format](https://github.com/github/gh-aw-firewall/blob/f7d3fad117505ca7b17ddc8c87bf71c6b383d92a/src/constants/placeholders.ts) for the first reason.

**The model gateway is the exception.** It replaces its placeholder, and passes on every path of the provider. A harness sends some requests without the account on purpose.

## A request that matches no entry

A program can send a request to a destination with a credential, with a key that it brought along.

| The workload has | The request | Why |
| --- | --- | --- |
| Open egress, as today | **Goes on, with its headers unchanged** | Public repositories and a program's own sign-in work. A refusal wouldn't protect anything, because the same program can send its data to any other address |
| A list of allowed destinations, later | **Gets `403`,** with the reason `NoEntry` (proposed) | An entry then permits only its own requests there. For the rest of the site, the operator adds a row to the [network rules](../../engineering/architecture/workloads/network-policies.md#rule-table) |

**The proxy never removes only the header.** That breaks honest programs, and hostile code puts its key into the query or the body instead.

**The second row has a real case behind it.** In one of Anthropic's products, hidden instructions made the agent send files to an attacker's account, with the attacker's key, at a site that the product needs. The filter [saw an allowed name and passed it](https://www.anthropic.com/engineering/how-we-contain-claude). The fix passes only requests with the session's own token. With a list of allowed destinations, the model gateway needs the same step: it then refuses a request with [any credential but its placeholder](../../engineering/security/threats/data-sent-out-by-a-guest.md).

On a matching request, the proxy replaces the program's credential and removes its cookies, so a foreign key can't go along.
