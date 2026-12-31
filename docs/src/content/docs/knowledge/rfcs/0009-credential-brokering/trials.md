---
type: RFC Page
title: Trials for brokered credentials
description: what earlier trials and small new ones showed, and each unknown with what it blocks.
x-afakt-id: 01mb1eqr8gf2pr4wyd4hkjhvkz
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets]
sidebar: {label: Trials, order: 7}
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

These ran on 2026-12-29, with neither a virtual machine nor afakt's proxy. The ones for signing and pushing ran on one Mac against local servers, and the others on one Linux host.

| Trial | Result |
| --- | --- |
| A clone and a fetch of a public repository on GitHub with Git 2.53.0 | Git sent only `GET .../info/refs?service=git-upload-pack` and `POST .../git-upload-pack`. It offered HTTP/2 and HTTP/1.1 |
| The same first request with other capitals, and without `.git` | GitHub answered each with `200` |
| `npm install` and `npm ci` of a scoped package with npm 11.21.3, against a test registry | The description came from `/@acme%2fwidgets`, the file from `/@acme/widgets/-/widgets-1.0.0.tgz`, and `npm ci` asked for no description. npm also sent audit requests. Without a token in its settings, npm didn't send `Authorization` |
| One page of GitHub's list of issues | The next page's address used `/repositories/NUMBER/` |
| Git 2.56.0 signs a commit through a filter in front of an SSH agent, and through a small program with Go's package | Both signatures passed `git verify-commit`. Both programs refused another namespace, and the removal of keys |
| `ssh` with OpenSSH 10.5 logs in to two hosts through that filter, which allows one | The login to that host worked, and the filter refused the other. The request had the host's key in it |
| Pushes through a small proxy that allows one change | Only the right one passed. The proxy refused another commit, another branch, two changes at once, a tag, a deletion, an option, and a way back with `--force` |
| A push to a new branch and one to an existing branch, from a shallow clone, through the same proxy | It refused both, because Git sent a `shallow` line first. The [rules](signing.md#the-start-of-a-push) now accept such lines, and a [later trial](#later-trials) passed them |

## Later trials

These used stand-ins, without a virtual machine, the real GitHub, or a real credential.

| Trial | Result |
| --- | --- |
| Pushes of a new branch and an existing one, from full and shallow clones, through a stand-in with the [rules for the start of a push](signing.md#the-start-of-a-push) | The right ones passed. Among others, it refused another commit, another branch, a second change, a compressed body, and a `shallow` line after the change |
| Git's hooks on a finished commit | The [build workflow](../../engineering/architecture/workloads/snapshots.md#the-build-workflow) has the procedure that came out of it |

## Unknowns

| Unknown | Blocks |
| --- | --- |
| The speed of a large clone through the proxy, also when eight run at once | Reading with Git |
| Whether `git`, `gh`, `go`, `npm`, `pip`, `cargo`, `curl`, and Bazel trust the certificate in a container without more settings, in both base images | The promise that programs work without settings |
| Git through this proxy over HTTP/1.1. HTTP/2 through it remains untried, because the first version doesn't offer it | Reading with Git |
| Whether a tool that needs a credential also needs HTTP/2 | Leaving HTTP/2 for later |
| The real GitHub with a fine-grained token as `Bearer` for the API | The first version, which tries it |
| The real GitHub with a stored token and an installation token as `Basic` with `x-access-token`, and the answer for a renamed private repository | Reading with Git |
| `npm install` and `npm ci` of a private package through the proxy, from a real private registry, and the requests of `pnpm` and `yarn` | The npm example |
| A rotation and a removed entry during a running clone | The table of changes |
| Whether the proxy's dialer refuses each private address from its own position | An agent that nobody watches |
| Whether GitHub shows a commit as verified that a workload signed this way | `gitSigning` |
| Whether programs and hooks in both base images find the socket and Git's options, and whether the images have `ssh-keygen` | `gitSigning` |
| A push to the real GitHub through the proxy, also of a new branch, from a shallow clone, and with large files | `gitPush` |
| The whole build workflow with real workloads, snapshots, and credentials: signing, the hooks, and the push | `gitSigning` and `gitPush` |
| What GitHub answers when a commit changes a file in `.github/workflows` and the App's token doesn't have the Workflows permission | `gitPush` with a `github-app` |
