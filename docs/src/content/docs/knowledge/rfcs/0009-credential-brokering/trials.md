---
type: RFC Page
title: Trials for brokered credentials
description: what earlier trials and small new ones showed, and each unknown with what it blocks.
x-afakt-id: 01mb1eqr8gf2pr4wyd4hkjhvkz
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:30:00Z"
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

These ran on 2026-12-29 and 2026-12-30, with neither a virtual machine nor the proposed proxy. The first ones for signing and pushing ran on one Mac against local servers, and the others on one Linux host.

| Trial | Result |
| --- | --- |
| A clone and a fetch of a public repository on GitHub with Git 2.53.0 | Git sent only `GET .../info/refs?service=git-upload-pack` and `POST .../git-upload-pack`. It offered HTTP/2 and HTTP/1.1 |
| The same first request with other capitals, and without `.git` | GitHub answered each with `200` |
| `npm install` and `npm ci` of a scoped package with npm 11.21.3, against a test registry | The description came from `/@acme%2fwidgets`, the file from `/@acme/widgets/-/widgets-1.0.0.tgz`, and `npm ci` asked for no description. npm also sent audit requests. Without a token in its settings, npm didn't send `Authorization` |
| One page of GitHub's list of issues | The next page's address used `/repositories/NUMBER/` |
| Git 2.56.0 signs a commit through a filter in front of an SSH agent, and through a small program with Go's package | Both signatures passed `git verify-commit`. Both programs refused another namespace, and the removal of keys |
| `ssh` with OpenSSH 10.5 logs in to two hosts through that filter, which allows one | The login to that host worked, and the filter refused the other. The request had the host's key in it |
| Pushes through a small proxy that allows one change | Only the right one passed. The proxy refused another commit, another branch, two changes at once, a tag, a deletion, an option, and a way back with `--force` |
| A push to a new branch and one to an existing branch, from a shallow clone, through the same proxy | It refused both, because Git sent a `shallow` line first. The [rules](signing.md#the-start-of-a-push) now accept such lines |

## A finished commit from end to end

This trial ran on 2026-12-29 and 2026-12-30, with containers for the three [workloads](signing.md#in-a-workflow) and a copied folder for the snapshot. GitHub and installed Git hooks weren't part of it. Where a result differs from [Signing and pushing](signing.md), that page doesn't say so yet.

| Trial | Result |
| --- | --- |
| `prek` 0.6.2 runs afakt's hooks on new commits. One way gives it `--from-ref` and `--to-ref`. Another goes back to the start commit with `git reset --soft`. The last does that for each commit alone | No way is enough alone. With the first one, Git's index doesn't have the changes, and the secret scan doesn't read any. The second one misses a secret that a later commit removes, which a scan of the range finds. The third one refuses a commit that a later one fixes |
| Staged and ignored files stay in the folder | Some made a bad commit pass, and others made a good one fail. A new clone gave the right result |
| A commit changes the list of hooks | The start commit's list, with `-c`, caught a removed hook, an added `prek.toml`, and a nested list. It didn't run a hook that the commit added, so both lists have to run. `prek` didn't see a new file with a list until `--refresh` |
| `pre-push` hooks under `prek run` | They got file names as arguments and `PRE_COMMIT_` variables, and nothing as input |
| The hooks in a container without a sign-in | With the pinned tools there and Bazel's caches empty, the secret scan, `buildifier`, and the check of design values needed the network |
| Git signs in containers of both base images, as user 1000 and as root, with settings from environment variables only | Commits, an amended one, a rebase, a merge, and `git tag -s` passed verification. `git tag -a` didn't sign. The Alpine image lacks `ssh-keygen`, and the Ubuntu image lacks Git too. A user without a line in `/etc/passwd` couldn't sign |
| What those variables don't override, and a socket that fails | A repository's `committer.email` and `gpg.ssh.program` still count. The library `go-git` didn't sign. A missing or closed socket failed at once. A silent one still held Git after 300 s |
| The [rules for the start of a push](signing.md#the-start-of-a-push) as a Go program in front of `git http-backend` | Pushes to new and existing branches, from full and shallow clones, also with 300 MB, arrived signed. It refused every other change, a signed push, a compressed body, and a list that was too long. A list that stalls or arrives byte by byte needed a time limit for the list, far below the hour that the rules allow for a push. The program used 7.5 MiB of memory at most, and the times of three large pushes with and without it overlapped |
| The same entry a second time | Git said `Everything up-to-date` and exited with 0. It didn't upload |
| One script makes a signed commit and copies the folder. It runs the checks in one container and pushes from another copy | The clean commit arrived. With a failed check, or one that changed a file, nothing did |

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
| Whether GitHub shows a commit as verified that a workload signed this way | `gitSigning` |
| Which programs, other than `git`, sign with the variables that Git reads | `gitSigning` |
| A push to the real GitHub through the server, also of a new branch, from a shallow clone, and with large files | `gitPush` |
| Whether installed hooks, as Git starts them, and a real snapshot give the same results | The workload for the hooks |
| Which requests Git Large File Storage (LFS) sends for a push, whether the entry has to allow them, and whether `--no-verify` skips its upload | `gitPush` |
| What GitHub answers when a commit changes a file in `.github/workflows` and the App's token doesn't have the Workflows permission | `gitPush` with a `github-app` |
