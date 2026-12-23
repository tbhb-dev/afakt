---
type: Architecture
title: Where secrets run
description: Which parts of the secrets design run on which machine, on one computer and across more than one.
x-afakt-id: 01magajv3rf47a4p84qrmzx8pr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:59:07Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:59:07Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Deployment, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Where secrets run

The server and everything that touches a value run on one machine. The command and the browser can be somewhere else. This page is for people and agents who deploy afakt or build the connection between its parts.

## One machine

| Part | Runs as |
| --- | --- |
| `afakt secret` | A command in the person's terminal |
| `afakt server` | The person's own user. On macOS a LaunchAgent, on Linux a user service, and on Windows a program that starts with the session |
| Provider and vendor's tool | Child processes of the server, for the time of one run |
| Store | The system's keychain, in the same login session |
| Workload | A virtual machine without any route to the management API |

The command talks to the server through a Unix socket that only the person's user can open. A value crosses a network only between the server and the vendor.

**The server has to be running.** `afakt secret` never opens the store itself. If it did, the two programs would need a second way to coordinate their writes, and the audit log would miss whatever the command did alone.

## Two machines

Say the command runs on a laptop and the server on another machine. On the laptop, a person sees the link and the code, and the browser opens there. The provider, the vendor's tool, and the store are on the server.

**A sign-in never exists on the laptop.** The person approves in a browser on the laptop, but the vendor gives the token to the tool on the server. [Providers](providers.md#location) says why.

An API key is different, because the person has it in the clipboard. It travels once, in the body of an encrypted request, from the terminal to the server. The laptop writes it to no file.

### Until the API has authentication

Today, anyone who can connect to the API can call it. Until callers have to sign in, **the server accepts requests for secrets only through its Unix socket (proposed)** and answers others with `not-allowed`. For a remote server, a person runs the command there over SSH:

```sh
ssh -t build.example.com afakt secret create codex-login codex-primary --no-browser
```

A person copies the link from the terminal to a browser on the laptop. Where the server runs as a user of its own, the members of one system group can use the socket (proposed). Once authentication exists, the same command works from the laptop over an encrypted connection.

A terminal over SSH has two limits. On a Mac, the session can find the keychain locked, and [the failure page](failures.md) says how to open it. `decrypt` doesn't work on a server without a desktop yet, and refuses with `presence-unavailable`. A passkey in the web UI needs authentication first.

## More than one server instance

All instances share one database and one store. Only a store with the capability [`shared`](stores.md#capabilities) allows that.

- **A run stays on the instance that started it.** Others forward its requests there.
- **Refreshes** go through the [lease](rotation.md#one-writer-at-a-time) in the database.
- **Install the vendors' tools for each instance,** in the versions that the providers know.
- **If an instance stops during a sign-in,** the person starts again.

## Workers

A worker runs workloads, often on another machine. It never gets the value of a secret:

- **Model requests** from its workloads go to the gateway in the server, and the server adds the credential there.
- **For a private image or a repository,** the worker gets a [token](access.md#tokens-from-a-github-app) that ends within an hour. It asks over its link to the server. The rule about the Unix socket doesn't cover that link, because both of its sides have a certificate.

## Backup and moving

A database backup has no values. After a restore on the same machine, the server finds the values in the store again. On a new machine every secret is `missing`, and a person rotates each one.

The design accepts that. If two servers had a copy of one Codex sign-in, the first refresh would end it for the other.

## Open questions

1. **Does the Unix socket check which user connects, besides the permissions of the file?** Recommendation: yes, and the audit entry records that user.
