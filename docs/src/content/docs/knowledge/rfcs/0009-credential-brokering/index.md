---
type: RFC
title: One proxy that brokers credentials
description: A list of brokered credentials in the workload spec, and one proxy that adds them to matching requests outside the virtual machine.
x-afakt-id: 01mb1eqp07eby9kytc1m695f39
x-afakt-label: RFC-0009
x-afakt-rfc-status: approved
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

Workloads need secrets. A common one is a token that an agent's program uses to clone a private repository from a site such as GitHub. **Brokering** means that a process outside the virtual machine adds that secret to the request. afakt doesn't give it to the programs inside.

1. **The workload spec gets a list, `credentials`.** Each entry has one kind. `http` works for any site. It has a host name and the paths that may get the credential, and says which header gets which secret.
2. **GitHub gets two short kinds.** `githubPersonalAccessToken` covers GitHub's API with a stored token, and reading with Git. `githubAppInstallationToken` only reads repositories with Git.
3. **One proxy does this for every service.** Git doesn't get a proxy of its own.
4. **Only a matching request gets the credential,** and only if it passes the entry's [placeholder](rules.md#placeholders) check and the entry has a value. While egress is open, a request that doesn't match goes on without it, so public repositories still work.
5. **A workload can have its commits signed, and can push one commit.** Its entries for that have the kinds [`gitSigning` and `gitPush`](signing.md), and the signing key stays in the server.
6. **The proxy adds the credential and calls the site.** From the server, the value goes to the supervisor and on to the proxy, as [RFC-0019](../0019-workload-trust-boundary/credentials.md) has it. It's only in memory there, and afakt doesn't give it to the guest. If a site repeats it in an answer where the proxy [doesn't redact it](requests.md#answers), the guest does get it.
7. **Decryption is only for the destinations in the list.** Other connections pass through unread, as today.
8. **An entry can have a [placeholder](rules.md#placeholders),** for programs that refuse to start without a token.

The operator decided these points:

- One proxy brokers credentials for the network traffic of a workload.
- A limit to paths is a part of brokering. **The exception is GitHub's API with a stored token:** there, [the token's own rights are the only limit](rules.md#githubs-api). The list `repositories` doesn't narrow them, and every program in the workload can use them.
- Git works over HTTPS only.
- The caller writes `credentials`, as every other field of the spec. The server never makes an entry from something else, such as a volume.
- A `git` volume doesn't have a field for a secret. An entry covers its clone, for as long as the virtual machine runs.
- afakt never puts the value of a secret into the guest, as a file, a variable, or in any other way. A site can still repeat it in an answer, or give the guest a short-lived credential of its own.
- The spec's section for this is `credentials`. An entry has one field for its kind. The [first build](proxy.md#first-build) has `githubPersonalAccessToken`, for GitHub's API, and `http` comes later.
- A program in a workload signs through an SSH agent outside it. The key doesn't enter the virtual machine. Each GitHub account has one signing key, in a secret of the type `ssh-key`.
- An `ssh-key` isn't limited to Ed25519. A person can have afakt generate it or store one that they already have, with `afakt secret create` or in the web UI.
- The repository's hooks run in a workload without credentials, and the push has a [workload of its own](signing.md#in-a-workflow). Both start from a snapshot of the agent's workload.
- The supervisor gets each value from the server and gives it to the proxy, which adds it to the request. Only model requests and signatures go through the server. This replaces an older decision, in which private clones passed through the server.
- An entry may allow a write, such as a `POST` to GitHub's API. Only a person with the right to use the secret can write an entry, and an agent doesn't have that right. A push over Git needs the kind [`gitPush`](signing.md#gitpush).
- With `githubPersonalAccessToken`, an agent calls [GitHub's API](rules.md#kinds-for-github). This replaces an older decision, in which that kind only read with Git.
- A secret for `http` has a fixed list of host names. Otherwise, whoever may use a secret in a workload could [send its value to a server of their own](rules.md#limits-of-each-part). The price is one more option when a person stores the secret.
- An entry that only reads with Git may use a token that could also write. afakt can't check reliably what a token may do, so [the two addresses that Git reads from are the limit](security.md#a-token-with-more-rights). The manual recommends a token that only reads.
- An entry can have a [placeholder](rules.md#placeholders), and the proxy checks it after the match. The rule still picks the credential.
- An answer that repeats the credential still goes to the program. In a later step, the proxy [redacts the credential](requests.md#answers) in its headers and trailers, never in its body.
- Open egress comes first and a filter for addresses second, so brokering must not need the policy language.

**The operator approved the rest of these pages with this RFC.** A detail that a page marks as proposed is still open. No program in a workload gets a brokered credential yet. [RFC-0019](../0019-workload-trust-boundary/steps.md) says what gets built first, and what comes later.

## Path of a request

A program in the guest opens a connection as it always does. It doesn't need a proxy setting, and it doesn't need a real token.

1. afakt checks which name the program connects to. Without an entry for that host name and port, the connection goes through unread.
2. With an entry, the proxy ends the encrypted session with a certificate that the guest trusts. It then reads each request.
3. If the path and method don't match an entry, the proxy sends the request to the site without a credential, while egress is open.
4. For a match, the proxy checks the entry's [placeholder](rules.md#placeholders), if it has one, and that the entry has a value. If a check fails, the program gets `403` or `503`, and the site hears nothing. Otherwise, the proxy adds the credential and sends the request to the site.
5. The answer goes back to the program, also a redirect. The program then makes a new request.

![Before the first request, the server gives the value to the supervisor, which passes it to the proxy. A program in the guest then sends a request to the proxy. If no entry of credentials matches, the proxy passes it on to the site unchanged. If one matches but a check fails, the proxy answers with 403 or 503 itself. Otherwise, it adds the credential first. The site's answer goes back to the program. A later step redacts the credential in its headers and trailers.](./request.d2)

## An example

A workload has a `git` volume of a private repository. Its `credentials` name the secret that can read it:

```yaml
volumes:
  - name: widgets
    git: {repository: "https://github.com/acme/widgets.git"}
credentials:
  - name: widgets-read
    githubPersonalAccessToken:
      secretName: github-reader
      repositories: [acme/widgets]
```

The caller writes both parts. A `git` volume doesn't have a field for a secret, and the server doesn't make an entry from it. The guest's `init` clones as user 1000, and the agent can later run `git fetch`. Both are ordinary requests, and the entry covers them. It doesn't cover those of `git push`, so GitHub gets them without the token and refuses the push.

The design of volumes defines the fields of a `git` volume. Only the address matters here. An **instance** is one boot of a workload, as the page on [instances](../../engineering/architecture/workloads/instances.md) has it.

## Pages

| Page | Covers |
| --- | --- |
| [The entry](rules.md) | The kinds and their fields, placeholders, tokens from a GitHub App, secret types, examples, `git` volumes, and other products |
| [Requests](requests.md) | Matching a path, decryption, the credential, answers, changes to a running instance, and records |
| [The proxy](proxy.md) | How a value gets to the proxy, code shared with the LLM gateway, the first build, and alternatives |
| [Security](security.md) | Attempts by a hostile guest, and the limits of the protection |
| [Signing and pushing](signing.md) | The kinds `gitSigning` and `gitPush`, the type `ssh-key`, and what a signature says |
| [Dropped, replaced, and later](changes.md) | The replaced design, work left out, and what to check during the build |
| [Trials](trials.md) | Results of earlier trials, and the unknowns |
