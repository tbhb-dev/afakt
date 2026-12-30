---
type: RFC Page
title: Who adds a credential
description: Compares the server and the workload proxy as the place that adds a credential, for each kind of credential, and settles rules, placeholders, and requests that match no entry.
x-afakt-id: 01mb38ej1wfd5s4e2nnyr4gnj5
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, secrets, security]
sidebar: {label: Credentials, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Who adds a credential

## The answer

**For HTTP, the proxy adds the credential, after a check in the server.** Model accounts and signing keys never leave the server, each for a reason of its own:

| Credential | Who adds it | Who calls the site | Why |
| --- | --- | --- | --- |
| Model account, from `llmProfile` | Server | Server | [One place has to renew it, and to count](#model-accounts) |
| `githubAppInstallationToken` | Proxy. The server requests the token and keeps the App's key | Proxy | [A narrow token](#private-clones), for much data |
| `githubPersonalAccessToken` | Proxy | Proxy | [The same way](#long-lived-tokens) |
| `http` | Proxy | Proxy | The same |
| `gitPush` | Proxy | Proxy | [The same](#pushes), with a check of the push first |
| `gitSigning` | Server, which signs | Nobody | [The key never has to leave](#signatures) |

**The value is where the connection is.** If the proxy calls the site, the credential passes through its memory, whoever put it there. A server that adds it keeps the value from the proxy only if it also sends the request, and passes the answer back. **The real question is which process calls the site.**

![A program's request goes to the workload proxy. Without a matching entry, it goes on to the site unchanged. For the first match, the proxy sends the entry's name to the server. There, afakt checks the right and the hosts, and records the grant. The answer has the value, which is good for 5 minutes after the server's last word. Then the proxy adds it to the request for the site. The site's answer goes back to the program.](./request.d2)

## The comparison

| | The server adds it and calls the site | The proxy adds it and calls the site |
| --- | --- | --- |
| **A guest tricks the proxy** | It gets what the entries allow. The server matches again, but with the same code, so a mistake in matching passes both times | It gets what the entries allow. The proxy connects only to the entry's host and checks its certificate, so no trick with a name sends the value elsewhere |
| **A guest takes over the proxy** | It can use the entries until the instance ends. It can't copy a value | It can use the entries, and copy the values of this one instance. A copy works until it expires or somebody revokes it |
| **Somebody else controls the workload's computer** | They can use the entries, and can't copy a value | They can copy the values. The threat model [trusts these computers](../../engineering/security/assumptions/trusted-computers.md), so this row doesn't count against the proxy |
| **A guest attacks the program that calls the site** | That's the server. It reads heads that a guest wrote, and answers of any site. It has the credentials of all workloads, and doesn't have a sandbox | That's the proxy, in its sandbox, with the values of one instance |
| **Load** | Each byte crosses the server twice. With eight clones of 1 GiB at once, that's 16 GiB of traffic there | The server sees one small request for each entry |
| **The server is away** | Every brokered request fails | Requests with a value that the proxy has [go on for up to 5 minutes](#while-the-server-is-away) |
| **Taking it back** | At once | Within 1 second over the link. Without the link, after 5 minutes |
| **Audit** | One record for each grant, before the value leaves the store. The server also sees each request | The same record, at the same moment. The proxy logs each request, and a proxy that fell could leave some out |
| **Code** | A second parser, client, and route in the server | One client in the proxy, which reads the request anyway |

**The server's way is better in one row, a takeover.** There, it protects a value against copying. It doesn't protect it against use. In exchange, the process with everyone's credentials reads much more hostile data. Today, that's model requests and the answers of their providers. Then it would also be requests for any site, and the answers of that site. A crafted head that gets through the proxy's reader arrives at the same reader in the server.

With a trusted proxy, that's a bad trade. RFC-0009 called the proxy the worst place for a credential, because it [reads the guest's data](../0009-credential-brokering/proxy.md#alternatives). A sandbox around that process protects more than a second process that reads the same data without one.

**[Five of ten products](research.md#place-of-the-credential) add the credential in the process that reads the traffic,** and OpenShell is one of them. The ones that split the jobs give other reasons for it than a proxy that a guest took over from inside.

## A grant

1. The server records the instance with its entries. The proxy gets the entries over the link, without values.
2. A request matches an entry for the first time. Now the proxy requests that entry's value.
3. By the link's certificate, the server finds the instance, and the entry in its own record. It checks the right to use the secret, and the secret's state. The entry's host also has to be one of the [secret's own hosts](../0009-credential-brokering/rules.md#secret-types).
4. Next comes the audit record of the grant. Without it, the server refuses.
5. An answer has the value with its version and host. In the proxy, it's only in memory, and only for requests to that host.

- **The server checks the pair of secret and host.** An approval of the service alone isn't enough. In Docker's sandboxes, a new version of a package [could send an approved key to any host that it chose](https://www.endorlabs.com/learn/cve-2026-136998-docker-sandboxes), because nothing compared the hosts.
- **Only an entry gets a value.** The guest's text never becomes part of a request for a grant, because the proxy takes the entry's name from its own list.
- **Without the value, the request fails** with `503`, and doesn't go out bare. E2B's sandboxes [send it without the header](https://docs.e2b.dev/secrets/inject) in that case, and to a program that looks like a wrong token.
- **The value stays in memory.** It's never in a file, a log, an error, or the pipe to the supervisor, and the proxy turns off core dumps, as the [server plans to](../../engineering/architecture/secrets/exposure.md).

### Taking a credential back

| Change | What happens |
| --- | --- |
| Somebody removes an entry or the right to use the secret, or deletes the secret | The server says so over the link. The proxy forgets the value, and ends the requests that use it within 1 second |
| Somebody rotates the secret | For the next request, the proxy gets the new version. Requests that run finish with the old one |
| The instance ends | The proxy ends with it. The server revokes each token that it requested for the instance |
| The link is down | The proxy doesn't hear of it. The value works for up to 5 minutes more |

Each connection to a site belongs to one entry and one version of its value, so the proxy can end the right ones. OpenShell [does it in the same way](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-core/src/secrets.rs#L285).

### While the server is away

**A value works for 5 minutes after the server's last word.** The server sends a short message every minute over an idle link. When 5 minutes have passed without one, the proxy forgets its values and ends the requests that use them. New ones get `503`. The [network rules have the same limit](../../engineering/architecture/workloads/network-policies.md#age-limit-of-the-rules), so one timer serves both.

A clone that runs goes on through a restart of the server that takes less than 5 minutes. In a longer outage, it breaks off. That's the price for a right that somebody can take away.

## Each kind

### Model accounts

**They stay in the server, and the gateway doesn't change.** It has other reasons than a hostile proxy:

- **One sign-in has one copy.** Codex demands a [new sign-in](../../../../../constraints/codex-sign-in-one-copy.yaml) after two programs have renewed the same one, and more than one workload can use an account.
- **Somebody has to count.** Spending limits and the usage limit of an account cover all workloads together, and count before each request.
- **The data is small.** A model's answer is slow text, and not a repository of 1 GiB.
- **The gateway picks the host itself,** from the profile, and reads each answer for its numbers.

A model request needs the server anyway, since the server has the only current sign-in. When the server is away, model requests fail, as today.

The proxy takes over one detail. Today, the [token request of `agy`](../../engineering/architecture/workloads/network-credentials.md#settings-in-the-guest) gets its placeholder from the supervisor.

### Private clones

**Recommendation: replace the ruling that private clones pass through the server.** The proxy clones directly, with a token that the server requested from a GitHub App.

- **The ruling protects a workload's computer,** which doesn't get a token. But that computer is the operator's own, and counts as trusted. The token is only in the memory of one process there, in a sandbox.
- **This token is narrow.** It [reads only the listed repositories](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app), for [one hour](../../../../../constraints/github-token-one-hour.yaml), and the server revokes it at the end of the instance. A guest that copies it can read what it could read already.
- **The App's private key stays in the server.** It could request tokens for every repository of the App.
- **The measurement goes away.** RFC-0009 wanted to compare a clone through the server with a direct one first, and planned such a token for the case that the way through the server is too slow. This takes that second choice, without the first.

**Until the operator answers, the ruling stands.** If they keep it, [the other choice](#long-lived-tokens) applies to the kinds for GitHub too.

### Long-lived tokens

Personal access tokens and passwords work until somebody revokes them, often with [more rights than the entry uses](../0009-credential-brokering/security.md#a-token-with-more-rights). If a guest takes over the proxy and copies one, it has all these rights at once.

**Recommendation: these work the same way.** The sandbox and the tests work against a takeover, and these habits limit its damage:

- **For GitHub, use an App.** The manual recommends it, and says what a copied personal token could do.
- **Give each token only the rights that its entry needs.** For `npm`, that's a token that only reads.
- **Wait for the first match.** The proxy requests a value only then, so that of an unused entry never gets to the computer.

**The other choice** is that the server sends the requests of `githubPersonalAccessToken`, `http`, and a `gitPush` with a long-lived token. It protects these values against copying. For that, the server gets the whole second path from [the comparison](#the-comparison). It then has a parser and a client for any site, and afakt has two ways to keep right. Pick this if a copied long-lived token would be worse than an attack on the server's parser.

### Pushes

A `gitPush` entry allows [one commit on one branch](../0009-credential-brokering/signing.md#gitpush). A push starts with its list of changes, which the proxy compares with the entry. Only then does it get the token and connect. Up to 1 GiB of files can follow, and they don't cross the server.

After a takeover, a guest could push something else with that token. With an App, that's any branch of this one repository, for an hour. With a personal token, it's whatever that token may do. The forge's own rules for the main branch still apply. The manual recommends an App here most of all.

### Signatures

**The server signs, as RFC-0009 says.** Load doesn't matter here, because a request has at most 16 KiB. The key does. It works for years, and its signatures remain valid even after somebody deletes it. Before each answer, the server also has to [store a record of the signature](../../../../../requirements/server/signature-recorded-first.yaml), so commits fail without a server.

Messages of the SSH agent go through the proxy unread. In the server, their reader accepts two kinds of request and refuses the rest.

## A rule or a placeholder

**A rule.** An entry's host, path, and method decide, and a matching request gets the credential whatever the program sent. That's the choice of RFC-0009, and the research confirms it.

| | Rule | Placeholder in the guest |
| --- | --- | --- |
| Who chooses the requests | The person who wrote the entry | The program, within the person's limits |
| Code that has to be right | A match, and the replacement of one header | A search through headers, encoded passwords, queries, and bodies. In one product, that's [about 4,100 lines](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/crates/network/lib/engine/secrets/handler.rs) before its tests |
| Known mistakes | Any program can use the entry | The same product had to [catch placeholders](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/docs/changelog/2026-05-15.mdx) that a program encodes or splits. Another one [sent unknown ones on](https://github.com/earendil-works/gondolin/blob/aa075db96ebf566e120e5611fc2905532c5ee8e1/CHANGELOG.md) |
| Against hostile code in the guest | The entry is the limit | The same. Such code reads the placeholder and uses it |
| Against an honest program's mistake | Nothing | A placeholder at a wrong host shows a leak |
| Settings in the guest | None | One variable for each secret |

**A placeholder shows the program's intent,** and a hostile program can imitate that. It helps when one host serves two identities. An entry covers that by path, and two entries with [different secrets for one request](../0009-credential-brokering/rules.md#overlaps) aren't possible.

**The exceptions:**

- **The model gateway replaces its placeholder.** It passes on every path of the provider, and a harness sends some requests without the account on purpose. Only the placeholder shows which ones want it. `agy` works with one too.
- **A program that refuses to start without a token gets any text.** GitHub's own sandbox does this for Copilot, with [a made-up token in the right format](https://github.com/github/gh-aw-firewall/blob/f7d3fad117505ca7b17ddc8c87bf71c6b383d92a/src/constants/placeholders.ts). The proxy overwrites it, and never adds a header only where one is missing.

## A request that matches no entry

A program can send a request to a brokered host with a key that it brought along. The proxy has these choices:

| Choice | Effect |
| --- | --- |
| Let it pass | Public repositories and a program's own sign-in work. Hostile code can send data to an account of its own at that host |
| Remove the header | The program gets an answer that it can't explain. Hostile code puts its key into the query or the body instead |
| Refuse it | Hostile code can't use the host for anything but the entries. Public repositories on the same host fail too |

**With open egress, let it pass, and don't change its headers.** A refusal wouldn't protect anything, because the same program can send its data to any other address. **Removing the header is never right.** It breaks honest programs and stops no hostile one.

**Once a workload has a list of allowed destinations, refuse it.** An entry then permits only its own requests on that host. Any other request gets `403` with the reason `NoEntry`. If the operator also wants the rest of the host, they add a row for it to the [network rules](../../engineering/architecture/workloads/network-policies.md#rule-table), as for every other host. That works without a new field in the entry.

**This isn't theory.** In one of Anthropic's products, hidden instructions made the agent send files to an attacker's account, at a host that the product can't work without. The filter [saw an allowed name and passed it](https://www.anthropic.com/engineering/how-we-contain-claude). Their fix passes only requests with the session's own token.

**The model gateway needs the same step together with it.** Today, it passes a request with [somebody else's key](../../engineering/security/threats/data-sent-out-by-a-guest.md) on to the provider. With a list of allowed destinations, it refuses each request that has a credential other than its placeholder.

A matching request is safe in this respect, because the proxy replaces the program's credential and removes its cookies.
