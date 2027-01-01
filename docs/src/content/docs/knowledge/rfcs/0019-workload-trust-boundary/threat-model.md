---
type: RFC Page
title: The threat model afterward
description: The new assumption about the workload proxy, a compromise with its likelihood and what it gives, the accepted risks in plain words, two new threats, and the changes to controls and boundaries.
x-afakt-id: 01mb38ej28ehaa208w2xb2r4xq
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, workloads]
sidebar: {label: Threat model, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The threat model afterward

The [threat model](../../engineering/security/threat-model/index.md) describes what `main` does. These changes come with the code of each [step](steps.md), and not with this RFC.

## A new assumption

**A8: a guest hasn't compromised `afakt-workload` or its proxy.** The network rules, the limits of brokered credentials, and the audit records of connections rely on it. The proxy is on the trusted side, although it reads hostile data.

**If it's wrong,** a guest controls the proxy. The next section lists what it has then. Only the sandbox stands between it and the person's account, because no other part of afakt plans for that case.

## A compromised proxy

This changes [R1](../../engineering/security/threats/host-process-takeover.md), which is about the processes that read a guest's data.

| | Today | With the split and the sandbox |
| --- | --- | --- |
| Severity | Critical. The attacker has the user's account | High. The attacker has one workload's traffic, its credentials, and a network |
| Likelihood | `Unlikely` | `Unlikely` |
| Risk | High | Medium |

**Why it's unlikely.** Go rules out most memory errors. Encryption and HTTP/2 come from its standard library, which programs all over the world use. The proxy never has to parse an image or a script, or run a program. Published holes of similar products are [confused deputies and denial of service](ranking.md#evidence-against-it), and this research didn't find a compromised process among them.

**Why it isn't ruled out.** The proxy reads more formats than any other process here. They include certificates, HTTP in both versions, DNS, Git's list of changes, and the messages of the guest's API. Credentials add the answers of sites.

| After a compromise, the guest has | It still doesn't have |
| --- | --- |
| The traffic of its own workload, also what a program encrypted for a destination with a credential | Files of the host, and a way to start a program |
| Connections to every address that the host itself can connect to, [apart from some](#reach-of-a-hostile-proxy) | On macOS, the Mac's loopback and own addresses, which the profile refuses, apart from the port of a name server on the Mac |
| The values of the instance's entries | Entries of other workloads, model accounts, signing keys, and the key of a GitHub App |
| Model requests, signatures, and name lookups as this workload | The rights of another workload at the server |
| A say in what gets into the audit log from now on | Records that are on the disk already |
| Up to 256 MiB of memory, unless the spec allows more | More time. The supervisor ends it on order or at the time limit |

**What to do then.** Quarantine the workload. At each site, revoke every long-lived token that its entries used, because the attacker may have a copy. The server revokes tokens from a GitHub App with the instance.

**To lower it further,** each reader gets a fuzz test, and updates of Go come within days.

### Reach of a hostile proxy

| System | In a trial, it got to |
| --- | --- |
| Linux | The Internet, the private network, the host's loopback, the host's own address, and the server. That's allowed by design. At the memory limit of 256 MiB, the system killed only the proxy |
| macOS | Every TCP address that it tried, and UDP port 53 of every name server. The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) now leaves out the Mac's loopback and own addresses, apart from the port of a name server on the Mac |
| Windows | The host's loopback, [through a passed socket](processes.md#the-sandbox-on-each-system), although the system refuses it to the proxy's own sockets |

**With `registryRead`, a compromised proxy on Windows could also read** [the person's part of the registry](../../engineering/architecture/workloads/windows-vmm.md#proxy).

## Accepted risks

The design doesn't prevent any of these:

1. **After a compromise of the proxy, the network rules don't apply.** The guest can connect to the private network, and on Linux to services on the same host. On Windows, it takes a socket that the supervisor passed on. The profile on macOS refuses the Mac's own services, apart from the port of a name server on the Mac. One of the refused services is the server's built-in Temporal, [which has no sign-in](../../engineering/security/assumptions/trusted-computers.md#if-its-wrong). Whoever connects to it can start agents in other workloads and read their prompts and results. The RFC [proposes to accept that](index.md#first-version).
2. **After a compromise, the guest can copy each credential of its workload.** A token from a GitHub App ends within the hour, or with the instance. **A long-lived one keeps working after the workload is gone, from anywhere, until somebody replaces it at the site.** afakt can't notice such a copy.
3. **Everything that an entry allows can happen without a compromise,** as often as a workload likes. It can read the repository of an entry and send it to any address while egress is open.
4. **A guest can use up [a site's limit](denial-of-service.md#what-stays) for a secret,** or a model account's. Other workloads with the same one wait.
5. **Some site may send a credential back in a body,** and the guest then has it. The proxy redacts only headers and trailers.
6. **With `gitSigning`, a hostile workload can have any commit signed.** GitHub goes on accepting those signatures. The audit log has each one.
7. **The user's account is open** to a guest that finds a hole in the hypervisor and another one in its sandbox. Before a fix, nothing in afakt helps.

## New threats

| | R20: workload proxy as a confused deputy | R21: brokered credential misused |
| --- | --- | --- |
| Attack | The guest gets a working proxy to connect to a private address, or to add a credential where no entry allows it | A program in the workload uses an entry for everything that it allows, as often as it likes |
| Actors | Hostile guest code, and an image's publisher | The same, and a program that runs in a loop |
| Severity | High | Medium |
| Likelihood | `Possible`. Once each of the [fifteen tests](confused-deputy.md#the-attacks) runs on every system, `Unlikely` | `Likely`, because hostile code only has to ask |
| Risk | High, then Medium | High |
| Controls | C14, C21, and C22 | C21 |
| Residual | An attack that nobody has thought of. A name in a connection that afakt doesn't decrypt | The guest can read and send out what an entry covers. A site can return a [short-lived credential of its own](../0009-credential-brokering/security.md#limits-of-the-protection) |

[R6](../../engineering/security/threats/host-exhaustion.md), about an exhausted host, keeps its rating. [The limits of a workload](denial-of-service.md#limits-of-a-workload) become its controls. The ratings are provisional, as in the whole model.

## Controls

| Control | State | Covers |
| --- | --- | --- |
| C20: sandbox around the workload proxy | New | R1. The proxy can't open files or start programs |
| C21: a credential only for a request that matches an entry | New | R20, R21. The server's check of the right and of the secret's host names, and the match in the proxy |
| C22: one reading of each request | New | R20. The strict HTTP parser, the names that agree, and the new head |
| [C4](../../engineering/security/controls/one-kind-of-guest-request.md): one kind of request from the guest | Changes | The guest reports connections as events, and the proxy opens the streams |
| [C5](../../engineering/security/controls/one-connection-per-boot.md): one connection for each boot | Changes | The proxy checks the guest's certificate, until the [guest shows none](../0023-spiffe-identities/changes-and-plan.md#steps). The supervisor closes the port on the proxy's word |
| [C6](../../engineering/security/controls/guest-message-limits.md): limits on guest messages | Changes | [The new frame counter](denial-of-service.md#the-frame-counter), for a host that's the client, and the limits of a workload |
| [C8](../../engineering/security/controls/minimal-supervisor-environment.md): minimal environment | Changes | Also for the proxy. On Linux, its environment has only [one variable](../../engineering/architecture/workloads/vm-hardening.md#proxy), for Go's runtime |
| [C12](../../engineering/security/controls/credential-in-the-server.md): credential stays in the server | Changes | Only for model accounts, signing keys, and the key of a GitHub App |
| [C14](../../engineering/security/controls/public-addresses-only.md): public addresses only | Changes | The proxy applies it, with the host's networks from the supervisor |

**The guarantees get a condition.** The one about [private networks](../../engineering/security/guarantees/no-private-networks.md) depends on A8. For brokered values, the one about [credentials](../../engineering/security/guarantees/no-credentials.md) does too, because a guest that compromised the proxy has those. Both pages have to say that.

## Zones and boundaries

- **A new zone, Z10: the workload proxy.** Its trust level is new too: trusted, but in a sandbox. Until now, the process belonged to [the user's account](../../engineering/security/zones/user-account.md).
- **[TB2](../../engineering/security/boundaries/guest-to-supervisor.md)** leads from the guest to Z10, and no longer to the supervisor. It's the boundary that this RFC secures.
- **[TB6](../../engineering/security/boundaries/supervisor-to-server.md)** now covers the supervisor-server connection, and the proxy-server connection from Z10. Encryption protects each, with the server's certificate and the process's [token](processes.md#connections-to-the-server).
- **[TB8](../../engineering/security/boundaries/supervisor-to-internet.md)** leads from Z10 to the internet, also for requests with a credential.
- **The supervisor-proxy pipe isn't a boundary of its own,** because afakt trusts both ends.

[Changes](changes.md) lists every page.
