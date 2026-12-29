---
type: RFC Page
title: Trials for brokered credentials
description: What earlier trials and three small ones showed, and each unknown with what it blocks.
x-afakt-id: 01mb1eqr8gf2pr4wyd4hkjhvkz
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets]
sidebar: {label: Trials, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials

## Earlier trials

These ran in October and November 2026, for a design with other parts.

| Trial | Result | Meaning here |
| --- | --- | --- |
| A proxy in Go with a certificate authority for each agent, on the host | Real turns of Claude Code and Codex passed with placeholders, without a virtual machine | The method works, and this one is in Go too |
| Envoy as the proxy | It added credentials over HTTP/1 and HTTP/2. Its rules didn't stop these: `Host` and `:authority` that differ in one HTTP/2 request reached the site. A wrong name in the handshake passed inside an unread connection. A new connection used an old address after the lookup had expired and failed, and so did an open HTTP/2 connection. A running stream went on after somebody took the right away | Each one is a [row in the security table](security.md#attempts-by-a-hostile-guest) |
| Git through a broker in Go | Clone, pull, and push passed over HTTPS against a real bare repository on macOS, Linux, and Windows, with `Basic` credentials. On Linux, Git used GnuTLS and trusted the authority. The trial didn't try the real GitHub | The mechanism works for Git |
| A brokered path from a virtual machine through a host proxy to a control plane, with two Envoy proxies | It measured a rotation during a running stream | This proxy needs its own trial of a rotation during a stream. The findings about how Envoy gets certificates and secrets don't apply |

## Trials for this RFC

These ran on 2026-12-29, on one Linux host, with neither a virtual machine nor the proposed proxy.

| Trial | Result |
| --- | --- |
| A clone and a fetch of a public repository on GitHub with Git 2.53.0 | Git sent only `GET .../info/refs?service=git-upload-pack` and `POST .../git-upload-pack`. It offered HTTP/2 and HTTP/1.1 |
| The same first request with other capitals, and without `.git` | GitHub answered each with `200` |
| `npm install` and `npm ci` of a scoped package with npm 11.21.3, against a test registry | The description came from `/@acme%2fwidgets`, the file from `/@acme/widgets/-/widgets-1.0.0.tgz`, and `npm ci` asked for no description. npm also sent audit requests. Without a token in its settings, npm didn't send `Authorization` |
| One page of GitHub's list of issues | The next page's address used `/repositories/NUMBER/` |

## Unknowns

| Unknown | Blocks |
| --- | --- |
| The speed of a large clone through the proxy and the server, also when eight run at once | Keeping the credential in the server for workers |
| Whether `git`, `gh`, `go`, `npm`, `pip`, `cargo`, `curl`, and Bazel trust the certificate in a container without more settings, in both base images | The promise that programs work without settings |
| Git through this proxy over HTTP/1.1. HTTP/2 through it remains untried, because the first version doesn't offer it | The first build |
| Whether a tool that needs a credential also needs HTTP/2 | Leaving HTTP/2 for later |
| The real GitHub with a fine-grained token and, later, an installation token as `Basic` with `x-access-token`, and the answer for a renamed private repository | The GitHub types |
| `npm install` and `npm ci` of a private package through the proxy, from a real private registry, and the requests of `pnpm` and `yarn` | The npm example |
| Whether 16 connections for each host are enough, when npm alone opens up to 15 | The limits |
| A rotation and a removed entry during a running clone | The table of changes |
| Whether the server's dialer refuses each private address from the server's own position | Brokering with a server that shares a network with others |
