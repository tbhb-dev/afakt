---
type: RFC
title: One proxy that brokers credentials
description: Proposes a list of brokered credentials in the workload spec, and one proxy that adds them to matching requests outside the virtual machine.
x-afakt-id: 01mb1eqp07eby9kytc1m695f39
x-afakt-label: RFC-0009
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T17:55:00Z"
tags: [workloads, secrets, security]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# One proxy that brokers credentials

## Summary

Workloads need secrets. A common one is a token that an agent's program uses to clone a private repository from a site such as GitHub. **Brokering** means that a process outside the virtual machine adds that secret to the request. The programs inside never have it.

1. **The workload spec gets a list, `credentials`.** Each entry has one kind. The first is `http`, with a host and the paths that may get the credential. It also says which header gets which secret.
2. **GitHub gets two short kinds** (proposed): `githubPersonalAccessToken` and `githubAppInstallationToken`. Both name repositories, and only read them with Git.
3. **One proxy does this for every service.** Git doesn't get a proxy of its own.
4. **Only a matching request gets the credential.** Other requests go on without it, so public repositories still work.
5. **A workload can have its commits signed, and can push one commit.** The [kinds for that](signing.md) are `gitSigning` and `gitPush`. The signing key and the token stay in the server.
6. **The server adds the credential and calls the site.** The token never reaches the host of the workload.
7. **The proxy decrypts only the hosts in the list.** It passes other connections through unread, as today.

The operator decided these points:

- One proxy brokers credentials for the network traffic of a workload.
- A limit to paths is a part of brokering, for every credential.
- Git works over HTTPS only.
- A `git` volume has a secret of its own. It gets a read-only credential for as long as its virtual machine runs, and only for the two addresses that Git uses to read that repository.
- A secret never enters the virtual machine, as a file, a variable, or in any other way.
- The spec's section for this is `credentials`. An entry has one field for its kind, and `http` is the first kind.
- A program in a workload signs through an SSH agent outside it. The key doesn't enter the virtual machine. Each GitHub account has one signing key, in a secret of the type `ssh-key`.
- The repository's hooks run in a workload without credentials, and the push has a [workload of its own](signing.md#in-a-workflow). Both start from a snapshot of the agent's workload.
- Open egress comes first and a filter for addresses second, so brokering must not need the policy language.

**Everything else in these pages is a proposal.** afakt hasn't built any of it.

## Path of a request

A program in the guest opens a connection as it always does. It doesn't need a proxy setting, and it doesn't need a token.

1. afakt checks which name the program connects to. Without an entry for that host and port, the connection goes through unread.
2. With an entry, the proxy ends the encrypted session with a certificate that the guest trusts. It then reads each request.
3. If the path and method don't match an entry, the proxy sends the request to the site without a credential.
4. A matching request goes to the server. There, afakt compares it with its own record again. Then it adds the credential and calls the site.
5. The answer comes back the same way. A redirect goes to the program, which makes a new request.

![The proxy on the host passes a request that doesn't match an entry of credentials straight to the site. A matching one takes another way, through the afakt server. There it's matched again and gets the credential, and the server calls the site and returns the answer to the program.](./request.d2)

## An example

A workload has a `git` volume of a private repository, with a secret that can read it:

```yaml
volumes:
  - {name: widgets, git: {repository: "https://github.com/acme/widgets.git", secret: widgets-read}}
```

The server makes one entry of `credentials` from it, and the instance's resolved spec shows it:

```yaml
credentials:
  - name: widgets
    git:
      volume: widgets
      repository: https://github.com/acme/widgets.git
      secretName: widgets-read
```

The guest's `init` then clones as user 1000, and the agent can later run `git fetch`. Both requests match. The requests of `git push` don't, so GitHub gets them without the token and refuses the push.

The design of volumes defines the fields of a `git` volume. Only the secret and the address matter here. An **instance** is one boot of a workload, as the draft of RFC-0008 has it.

## Pages

| Page | Covers |
| --- | --- |
| [The entry](rules.md) | The kinds and their fields, tokens from a GitHub App, secret types, examples, `git` volumes, and other products |
| [Requests](requests.md) | Matching a path, decryption, the credential, answers, changes to a running instance, and records |
| [The proxy](proxy.md) | The process that adds the credential, code shared with the LLM gateway, the first build, and alternatives |
| [Security](security.md) | Attempts by a hostile guest, the server's parser, and the link to the server |
| [Signing and pushing](signing.md) | The kinds `gitSigning` and `gitPush`, the type `ssh-key`, and what a signature says |
| [Dropped, replaced, and later](changes.md) | Changes to today's design, work left out, and updates after approval |
| [Trials](trials.md) | Results of earlier trials, and the unknowns |

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | Is it acceptable that each private clone passes through the server? | Yes, because then the host of a workload doesn't get a token. [Measure it](trials.md) before building for workers. If it's too slow, give the supervisor a [token that lasts an hour for one repository](proxy.md#alternatives) |
| 2 | May an entry allow a write, such as a `POST` to GitHub's API? | Yes. Only a person with the right to use the secret can write an entry, and an agent doesn't have that right. A push over Git needs the kind [`gitPush`](signing.md#gitpush) |
| 3 | Do the two kinds for GitHub cover its API too? | No, only [reading with Git](rules.md#kinds-for-github). For one address of the API, an `http` entry works. Agents work on issues with tools |
| 4 | Does a secret for `http` have a fixed list of hosts? | Yes. Otherwise, whoever may use a secret in a workload could [send its value to a server of their own](rules.md#limits-of-each-part). The price is one more option when a person stores the secret |
| 5 | May a `git` volume use a token that could also write? [Today's design](changes.md#todays-design) asks for one that only reads one repository | Yes. afakt can't check reliably what a token may do, so [the two addresses are the limit](security.md#a-token-with-more-rights). The manual recommends a token that only reads |
