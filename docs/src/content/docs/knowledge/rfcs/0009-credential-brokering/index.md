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

1. **The workload spec gets a list, `credentials`.** Each entry has a secret, a host, and the paths and methods that may get it.
2. **One proxy does this for every service.** Git doesn't get a proxy of its own.
3. **Only a matching request gets the credential.** Other requests go on without it, so public repositories still work. A push doesn't get a token from afakt.
4. **The server adds the credential and calls the site.** The token never reaches the host of the workload.
5. **The proxy decrypts only the hosts in the list.** It passes other connections through unread, as today.

The operator decided these points:

- One proxy brokers credentials for the network traffic of a workload.
- A limit to paths is a part of brokering, for every credential.
- Git works over HTTPS only.
- A `git` volume has a secret of its own. It gets a read-only credential for as long as its virtual machine runs, and only for the two addresses that Git uses to read that repository.
- A secret never enters the virtual machine, as a file, a variable, or in any other way.
- The spec's section for this is `credentials`.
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
  - {name: widgets, git: {url: "https://github.com/acme/widgets.git", secret: widgets-read}}
```

The server makes one entry of `credentials` from it, and the instance's resolved spec shows it:

```yaml
credentials:
  - name: widgets
    secret: widgets-read
    host: github.com
    port: 443
    paths:
      - {path: /acme/widgets.git/info/refs, methods: [GET]}
      - {path: /acme/widgets.git/git-upload-pack, methods: [POST]}
    volume: widgets
```

The guest's `init` then clones as user 1000, and the agent can later run `git fetch`. Both requests match. `git push` asks for `git-receive-pack`, which doesn't match, so GitHub doesn't get the token and refuses the push.

The design of volumes defines the fields of a `git` volume. Only `secret` and the address matter here. An **instance** is one boot of a workload, as the draft of RFC-0008 has it.

## Pages

| Page | Covers |
| --- | --- |
| [The entry](rules.md) | The fields, limits of each secret type, three examples, `git` volumes, and other products |
| [Requests](requests.md) | Matching a path, decryption, the credential, answers, changes to a running instance, and records |
| [The proxy](proxy.md) | The process that adds the credential, code shared with the LLM gateway, the first build, and alternatives |
| [Security](security.md) | Attempts by a hostile guest, the server's parser, and the link to the server |
| [Dropped, replaced, and later](changes.md) | Changes to today's design, work left out, and updates after approval |
| [Trials](trials.md) | Results of earlier trials, and the unknowns |

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | Is it acceptable that each private clone passes through the server? | Yes, because then the host of a workload doesn't get a token. [Measure it](trials.md) before building for workers. If it's too slow, give the supervisor a [token that lasts an hour for one repository](proxy.md#alternatives) |
| 2 | May an entry allow a write, such as a `POST` to GitHub's API? | Yes. Only a person with the right to use the secret can write an entry, and an agent doesn't have that right. A push over Git remains refused until it has a design |
| 3 | Does the first version need a GitHub App that makes short-lived tokens? | No. Start with a token that a person stores, and add the [App's type](rules.md#secret-types) later |
| 4 | When afakt can't load a secret, should a matching request fail, or go out without the credential? | Fail, with the reason. Without it, the site's error would look like a wrong token. A request goes out without it only when the workload [loses the right](requests.md#changes-to-a-running-instance) |
| 5 | Should the server stop believing the workload's ID in the headers of a model request? | Yes. Brokered and model requests both get [a key for each boot](security.md#the-link-to-the-server) |
