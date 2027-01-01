---
type: RFC
title: Sign-in and agent attribution
description: Proposes how the everyday command-line program signs in to a server, and how afakt records which Claude Code, Codex, or agy session outside a workload sent a request.
x-afakt-id: 01mb7gtzdbf4cbs4em00z24dbc
x-afakt-label: RFC-0026
x-afakt-rfc-status: draft
x-afakt-relations: {depends-on: [../0022-passkeys-and-oauth/index.md, ../0023-spiffe-identities/index.md]}
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T02:20:00Z"
tags: [security, cli, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sign-in of `af` and agent attribution

## Summary

Agents in Claude Code, Codex, and agy sessions run `af` under the operator's own account. How does `af` sign in? And which session sent a request? This RFC answers both.

1. **The operator's sign-in is the authentication.** An agent doesn't get a token of its own, and it doesn't register.
2. **`af` detects the agent** and sends what it found with each request. The server stores that beside the person, as a claim. See [attribution](attribution.md).
3. **The operator's sessions share the operator's rights.** What needs a passkey under [RFC-0022](../0022-passkeys-and-oauth/index.md) still does.
4. **At first, `af` uses the server's Unix socket through the operator's own SSH,** without a sign-in that afakt would have to build.

The operator settled the first three points. The rest of this RFC is a proposal.

## Problem

To the server, an agent outside a workload is the operator, and its records say so. Afterward, nobody can tell which session started or stopped a run. That starts to matter now, because the operator's agents are about to send their runs to afakt from such sessions, on a Mac, while the server runs on a Linux host.

[RFC-0022](../0022-passkeys-and-oauth/oauth.md) designs how a command signs in. afakt hasn't built it. It needs passkeys, pages of the web UI, and a server at a real HTTPS name.

## The first way to the server

| | Socket over SSH | Device code with approval on the server's machine | RFC-0022's steps, moved forward |
| --- | --- | --- | --- |
| afakt builds | Nothing for the sign-in | Accounts, the REST API's listener, the OAuth endpoints, token stores, and an approval command | Mockups, passkeys, sessions, and the device code |
| The operator needs | SSH to the server's account | An HTTPS name | An HTTPS name and a passkey |
| Effort | Smallest | Large | Largest |
| Removed later | Nothing in afakt | The approval command | Nothing |
| `proof` in the audit record | `socket-user` | `token` | `token` |

**Proposed: the socket over SSH.** The approval command would also be a second way for a person to say yes, beside RFC-0022's passkey.

On the server, set `server.socket`, because a Linux server doesn't open its API socket without it. On the Mac, forward that socket, and point `server.socket` at the local end:

```console
$ ssh -N -o ExitOnForwardFailure=yes -o StreamLocalBindUnlink=yes \
    -L LOCAL_SOCKET:SERVER_SOCKET ACCOUNT@server.example.com
```

- **`ACCOUNT` is the server's own account,** because the socket refuses other users.
- **`af` has to run on the Mac.** With `ssh server.example.com af …`, the harness's variables and processes would be missing on the server, and afakt couldn't name the session.
- **This leads to the sign-in without leftovers.** RFC-0022 then comes in its own order. `af auth login` gives the Mac the server's address, and the operator removes the forward and the setting. The socket remains in use on the server's own machine.

Nobody has tried this forward with the API socket.

## Command names

**`af` takes over the commands that RFC-0022 calls `afakt auth`.** afakt never builds them under the old name.

| Command | Does |
| --- | --- |
| `af auth login ADDRESS` | RFC-0022's sign-in. Only a person can run it |
| `af auth status` | RFC-0022's facts, and what `af` detects in this shell |
| `af auth logout` | Ends the sign-in, for each session on the computer |

The commands under `afakt admin passkey` and `afakt admin session` remain with `afakt`, on the server's machine. Other `afakt` commands also use the socket there, and don't read the sign-in of `af`. As in RFC-0022, there's one server at a time, and no variable or argument takes a token.

## Agents never start a sign-in

**Without a valid sign-in, `af` ends at once** with exit status `4`, which already stands for missing credentials. It doesn't open a browser or wait, and it doesn't show a device code:

```text
error: not-signed-in: ask the person to run this in their own terminal: af auth login https://afakt.example.com
```

**`af auth login` runs only for a person.** It needs a terminal on standard input and standard error. It refuses with `--json`, in continuous integration (CI), and when it detects an agent. This prevents mistakes, and an agent can get around it.

Before the sign-in exists, a closed forward is `server-unreachable`, with the socket's path. `af` never starts SSH.

## No prompt in the middle of the work

The commands of each session read the same stored tokens. RFC-0022 keeps them in the system's store for secrets.

| System | Proposal | Known |
| --- | --- | --- |
| macOS | Releases have `af` with a Developer ID signature, so that an update can be the same program to the Keychain. Only an `af auth` command that a person runs can open a Keychain window. Others fail with `not-signed-in` | Releases don't have `af` for macOS today. According to the [secret store](../../engineering/architecture/secrets/stores.md#macos), macOS asks again after each build of an unsigned program. Nobody has tried an update, so a trial has to read the tokens with a newer release |
| Linux | The Secret Service. `af` never asks it to show a prompt. Without a store, RFC-0022's `--token-file` | `main` has no adapter |
| Windows | The Credential Manager, which doesn't ask for each program | `main` has no adapter. Not tried |

A build of your own on a Mac can ask after each build. Use a release for daily work.

### Codex's sandbox

A trial on Linux ran probes under `codex sandbox` of Codex 0.171.0, without a model session:

| Probe | Default and `workspace-write` | With `network_access = true` |
| --- | --- | --- |
| Connect to a Unix socket, or over TCP to loopback | Refused | Works |
| Create a lock file outside the writable folders | Refused | Not tried |
| Read a file there | Works | Not tried |

**By default, `af` can't reach the server from inside the sandbox.** Proposed: the operator adds a rule to `~/.codex/rules`. An `allow` rule [runs the command outside the sandbox](https://learn.chatgpt.com/docs/agent-configuration/rules) without asking:

```python
prefix_rule(pattern = ["af", ["agent", "workload"]], decision = "allow")
```

- **afakt doesn't write Codex's settings.**
- **On Linux, the sandbox also blocks the token store,** because the Secret Service is behind a Unix socket. By the probe, a command there can read a token file and can't write it.
- **The rule misses some command lines.** Codex doesn't split a script with a redirection or a substitution, and `af` then runs inside.
- **`af` says so.** With `CODEX_SANDBOX_NETWORK_DISABLED` set, the error asks to run `af` outside the sandbox.

**Trial before the build, on macOS.** Check the rule first. After that, run the probes above inside the sandbox, and add one that reads the Keychain. Nobody has checked the sandboxes of Claude Code and agy.

## Commands at the same moment

**RFC-0022's [lock for the renewal](../0022-passkeys-and-oauth/oauth.md#tokens) holds with any number of sessions.** A command that waited reads the tokens again, and takes the new ones if another command has renewed them. Proposed additions:

- **Limits:** 10 seconds for the renewal's request, and 15 seconds of waiting for the lock. After that, the command fails without renewing.
- **`af` renews only if it can save the result.** It needs the lock file open for writing, and first writes the stored tokens back unchanged. A sandbox can allow the network and refuse the write. A renewal there would use up the refresh token and lose the new one. The next renewal would then end the sign-in for the other sessions too.
- **Such a command uses the access token while it lasts,** and then fails with `not-signed-in`.
- **`af` saves the tokens before it acts on an interrupt.** If something kills the process first, the person signs in again.

The test of RFC-0022 with two processes gets 20.

## Order of work

| Step | Adds |
| --- | --- |
| 1, before the agents move | The harness and session ID on each request and launch, the claims in the request log and audit record, a release of `af` for macOS, and the forward and the Codex rule in the manual |
| 2 | The other attributes from variables and files |
| 3 | A hook for agy's model and effort, if a trial shows that it runs |
| 4 | `af auth`, with RFC-0022's steps for passkeys, the device code, and the browser |

Steps 2 and 3 don't wait for step 4. Another RFC, on the agent commands, designs `agent` and `workload`, and who may see, steer, and stop a run.

## Requirements

- `af` sends the harness and session ID of the agent that runs it with each request.
- A bad value in those attributes doesn't fail a request.
- When the harness is unclear, `af` sends `unknown` and no session.
- A failed detection doesn't fail the command, and detection adds at most 50 ms.
- The server keeps the attributes as claims. A claim doesn't set the actor, and doesn't allow or refuse anything.
- Where the server or a command shows a person's action with claims, it shows the session too.
- A request from a workload keeps the launch and agent from the server's records.
- Without a valid sign-in, `af` exits with `4` and `not-signed-in`, and doesn't start a sign-in.
- `af auth login` refuses to run without a person.
- `af` doesn't renew tokens that it can't save.
- After an update of `af` on a Mac, reading the tokens doesn't open a window.

## Changes to other pages

The pages below change only after approval of this RFC.

| Page | Change |
| --- | --- |
| [RFC-0022](../0022-passkeys-and-oauth/index.md), approved | `afakt auth` becomes `af auth`, also in its code folder, risks, and requirements. Its point that agents never get in this way applies to agents in workloads |
| RFC-0022, [tokens](../0022-passkeys-and-oauth/oauth.md#tokens) | The limits of the lock, and no renewal without a write |
| RFC-0022, [later steps](../0022-passkeys-and-oauth/steps.md#later) | The sign-in with fewer rights for an agent outside a workload goes |
| [Audit record](../../engineering/architecture/audit/record.md#the-actor) | The paragraph on an agent outside a workload gets new text. The person is still the actor, and `afakt.claims` names the session. The page no longer says that telling the two apart needs a sign-in that agents don't have |
| [Claims](../../engineering/architecture/audit/claims.md#in-the-record) | `client` means `af` or `afakt` |
| [Errors and exit codes](../../../../../rules/engineering/errors-and-exit-codes.yaml) | `4` also stands for `not-signed-in` on any request |

## Questions for the operator

| Question | Recommendation | What it changes |
| --- | --- | --- |
| How does `af` reach the server first? | The socket over SSH | Another choice adds sign-in work before the agents move |
| Does only `af` sign in? | Yes | `afakt` on another computer would need to share the stored tokens |
| May Codex run `af agent` and `af workload` outside its sandbox? | Yes, with the rule | Without it, `af` fails in the sandbox unless the sandbox gets network access |
| [Which harness counts](attribution.md#a-harness-that-another-one-started) when one starts another? | The nearest parent process | A fixed order is simpler, and names the wrong one |
| Do launches keep the claims of their request? | Yes | Lists and reports would have to search the audit log |
| Which [subagent and model](attribution.md#hooks) of Claude Code ran a command? | Leave them out when unsure | Naming them takes hooks on each command |

## Left out

- This RFC doesn't design policies or limits for such sessions.
- Sessions that belong to work that afakt manages are a separate matter.
- Programs without a person behind them, such as CI, come later.
