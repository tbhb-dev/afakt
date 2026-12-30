---
type: RFC Page
title: The threat model afterward
description: The new assumption about the workload proxy, the threat of a takeover with its likelihood and what remains, two new threats, and what each control page has to say.
x-afakt-id: 01mb38ej28ehaa208w2xb2r4xq
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, workloads]
sidebar: {label: Threat model, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The threat model afterward

The [threat model](../../engineering/security/threat-model/index.md) describes what `main` does. These changes come with the code of each [step](steps.md), and not with this RFC.

## A new assumption

**A8: the workload proxy works as built.** The network rules, the limits of brokered credentials, and the audit records of connections rely on it. Its code counts as trusted, and reads hostile data.

**If it's wrong,** a guest controls the proxy. It then has whatever the next section lists, and the sandbox keeps it from the rest. The rest of afakt isn't built for that case.

## A takeover of the proxy

This changes [R1](../../engineering/security/threats/host-process-takeover.md), which is about the processes that read a guest's data.

| | Today | With the split and the sandbox |
| --- | --- | --- |
| Severity | Critical. The attacker has the user's account | High. The attacker has one workload's traffic, its credentials, and a network |
| Likelihood | `Unlikely` | `Unlikely` |
| Risk | High | Medium |

**Why it's unlikely.** The code is in Go, which rules out most memory errors. The code for encryption and HTTP/2 comes from its standard library, which programs all over the world use. The proxy never has to parse an image or a script, or run a program. The published mistakes of similar products are [tricks](tricks.md), and this research didn't find a takeover among them.

**Why it isn't ruled out.** The proxy reads more formats than any other process here. They include certificates, HTTP in both versions, DNS, and the messages of the guest's API. Brokering adds the answers of sites.

| After a takeover, the guest has | It still doesn't have |
| --- | --- |
| The traffic of its own workload, also what a program encrypted for a brokered host | Files of the computer, and a way to start a program |
| Connections past the network rules. The [table of sandboxes](processes.md#the-sandbox-on-each-system) says how far they go on each system | On macOS and Windows, services on the same computer. On Linux, afakt's own services there, if the [port rules](processes.md#services-on-a-linux-computer) work |
| The values of the instance's entries, because it can request each one | Entries of other workloads, model accounts, signing keys, and the key of a GitHub App |
| Model requests, signatures, and name lookups as this workload | The rights of another workload at the server |
| A say in what gets into the audit log from now on | Records that are on the disk already |
| Up to 256 MiB of memory, and any number of threads on macOS and Windows | More time. The supervisor ends it on order or at the time limit |

**What to do after one.** Quarantine the workload. Revoke each long-lived token of its entries at the site, because the attacker may have a copy. Tokens from a GitHub App end within an hour, and the server revokes them with the instance.

**To lower it further,** each reader gets a fuzz test, and CI has a hostile guest on every system. Updates of Go come within days. Use a long-lived token only where a narrower one doesn't exist.

## New threats

| | R20: workload proxy tricked by a guest | R21: brokered credential misused |
| --- | --- | --- |
| Attack | The guest gets a working proxy to connect to a private address, or to add a credential where no entry allows it | A program in the workload uses an entry for everything that it allows, as often as it likes |
| Actors | Hostile guest code, and an image's publisher | The same, and a program that runs in a loop |
| Severity | High | Medium |
| Likelihood | `Possible`. Once each of the [fifteen tests](tricks.md#the-tricks) runs on every system, `Unlikely` | `Likely`, because hostile code only has to ask |
| Risk | High, then Medium | High |
| Controls | C14, C21, and C22 | C21 |
| Residual | A trick that nobody has thought of. A name in a connection that afakt doesn't decrypt | The guest can read and send out what an entry covers. A site can return a [short-lived credential of its own](../0009-credential-brokering/security.md#limits-of-the-protection) |

**R20 is the likelier one, so it gets the tests first.** The ratings are provisional, as in the whole model.

## Controls

| Control | State | Covers |
| --- | --- | --- |
| C20: sandbox around the workload proxy | New | R1. The proxy can't open files or start programs. On macOS and Windows, it can't connect to the computer itself either |
| C21: a credential only for a request that matches an entry | New | R20, R21. The match, the check of the secret's hosts, and the grant |
| C22: one reading of each request | New | R20. The strict head reader, the names that agree, and the new head |
| [C4](../../engineering/security/controls/one-kind-of-guest-request.md): one kind of request from the guest | Changes | The guest reports connections as events, and the proxy opens the streams |
| [C5](../../engineering/security/controls/one-connection-per-boot.md): one connection for each boot | Changes | The proxy checks the certificate, and the supervisor closes the port on its word |
| [C6](../../engineering/security/controls/guest-message-limits.md): limits on guest messages | Changes | The same limits, for a host that's the client |
| [C8](../../engineering/security/controls/minimal-supervisor-environment.md): minimal environment | Changes | Also for the proxy, whose environment is empty |
| [C12](../../engineering/security/controls/credential-in-the-server.md): credential stays in the server | Changes | Only for model accounts, signing keys, and the key of a GitHub App |
| [C14](../../engineering/security/controls/public-addresses-only.md): public addresses only | Changes | The proxy applies it, with the computer's networks from the supervisor |

**The guarantees get a condition.** The one about [private networks](../../engineering/security/guarantees/no-private-networks.md) depends on A8. For brokered values, the one about [credentials](../../engineering/security/guarantees/no-credentials.md) does too, because a guest that took over the proxy has those too. Both pages have to say that.

## Zones and boundaries

- **A new zone, Z10: the workload proxy.** Its trust level is new too: trusted, but in a sandbox. Until now, the process belonged to [the user's account](../../engineering/security/zones/user-account.md).
- **[TB2](../../engineering/security/boundaries/guest-to-supervisor.md)** leads from the guest to Z10, and no longer to the supervisor.
- **[TB6](../../engineering/security/boundaries/supervisor-to-server.md)** leads from Z10 to the server. Encryption with a certificate on both ends protects it.
- **[TB8](../../engineering/security/boundaries/supervisor-to-internet.md)** leads from Z10 to the internet, also for brokered requests.
- **A new boundary, TB14,** leads from Z10 to the supervisor. The fixed messages and their limits protect it.

[Changes](changes.md#pages-to-update-after-approval) lists every page.
