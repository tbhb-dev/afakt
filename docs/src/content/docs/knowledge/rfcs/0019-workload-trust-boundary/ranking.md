---
type: RFC Page
title: The threats by evidence
description: Ranks floods, a tricked proxy, the hypervisor, a takeover, and an agent that uses its rights. Tests the guess that floods are most of the problem.
x-afakt-id: 01mb3ck77rf00vvs0wabb7jbj8
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T11:50:31Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Ranking, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The threats by evidence

## The ranking

The ratings use the scale of the [threat model](../../engineering/security/threats/index.md), and are as provisional as the others there. They're for a workload with `credentials` after the last step of this RFC.

| | Threat | Likelihood | Damage | Risk | Evidence |
| --- | --- | --- | --- | --- | --- |
| 1 | **An agent only uses what it's allowed to use.** It reads a private repository and sends it out, or uses up an account | `Likely`. A text that misleads the agent is enough, without a mistake in afakt | Medium. One workload's rights | High | An agent [sent files to an attacker's account](https://www.anthropic.com/engineering/how-we-contain-claude) through an allowed host. The sandbox had worked |
| 2 | **A guest tricks a working proxy** into a private address, or into a credential where no entry allows it | `Possible` | High. Another repository, or a computer in the private network | High | Seven of 13 published holes in OpenShell, and the ones [named below](#evidence-against-it) |
| 3 | **A guest floods the host** | `Likely`. Every hostile guest can do it with little code | Low, with limits. A workload hangs, or the computer gets slow | Medium | A trial of afakt's own, and two holes in Go's HTTP/2 this year |
| 4 | **A way out through the hypervisor** | `Unlikely` | High. The [sandbox](../../engineering/security/threats/virtual-machine-process-takeover.md) is all that's left then | Medium | One hole this year in a device that afakt uses, fixed before the version that afakt has |
| 5 | **A takeover of the proxy** | `Unlikely` | High. The workload's credentials, and the network | Medium | None found, in afakt or in the products of the [research](research.md) |

## Is most of it flooding?

The operator guessed so, and asked for a test of the guess.

### Evidence for the guess

- **In a trial, only floods worked.** A hostile guest with root attacked a prototype of afakt's connection. It couldn't take a process over, read past a limit, or get to another guest. But it used up processor time, and it froze the control stream. The limits of today's `Guard` [stopped every flood](../../engineering/architecture/workloads/vm-control-api.md#limits) in a test with hostile guests.
- **In the library below, load is the usual hole.** Go fixed two in its HTTP/2 this year that let one side keep the other busy: [an endless loop](https://pkg.go.dev/vuln/GO-2026-4918) after one bad setting, and [much work](https://pkg.go.dev/vuln/GO-2026-6611) for small changes of the window. Both also hit a client, which the proxy becomes with the guest's API. afakt's version of Go has both fixes.
- **It's the cheapest attack.** Nothing about it needs luck or knowledge of afakt.

**About the connection itself, the guess is right.** That's rows X1 to X4 of [the table](crossings.md).

### Evidence against it

- **In the network path, most holes get around a rule.** NVIDIA's bulletin for OpenShell from November 2026 [lists 13](https://github.com/NVIDIA/product-security/blob/f1f1e40c38262cb0d7b567d11dbb079753440ba0/2026/5929/5929.md), and seven do that. The table after this list sorts them.
- **Other products show the same.** Docker's sandboxes could send [an approved key to any host](https://www.endorlabs.com/learn/cve-2026-136998-docker-sandboxes). In `microsandbox`, [another name in `Host`](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/docs/changelog/2026-09-11.mdx) got past the rules for names. In OpenShell, a site can still [send an injected credential back](https://github.com/ai-openshell/openshell/issues/6653) in a header.
- **The damage is different.** A flood costs a workload, or an hour. With a tricked proxy, a private repository can leak without anybody noticing. That counts more now, because the proxy has the values.
- **The hypervisor isn't about load either.** Cloud Hypervisor published [four serious holes](https://github.com/cloud-hypervisor/cloud-hypervisor/security/advisories) this year. In [one of them](https://osv.dev/vulnerability/CVE-2026-45782), a guest corrupts the hypervisor's memory through a disk, which every workload has. Version 52.0 fixed it, and afakt has 55.0. Of the others, a pair needs disks in the QCOW2 format, which afakt never uses. The last one is in a device that afakt doesn't attach. Hyper-V had holes of this kind too, such as [this one](https://msrc.microsoft.com/csaf/advisories/2026/msrc_cve-2026-45607.json). A search found none for Apple's framework, which proves little.

| About | Number | Which |
| --- | --- | --- |
| Getting around a rule for the network | 7 | A path with `;`, HTTP/2 inside a tunnel, an unusual method, a hidden second request, an old rule on an open connection, traffic credited to another program, and a target that nobody checked |
| Load | 1 | A request in chunks without a limit |
| Neither: the API, SSH, and a command | 5 | Missing checks of rights, two about a shared SSH secret, any host key accepted, and a command that a value can change |

None of the 13 describes a guest that takes over the process that reads its traffic. NVIDIA doesn't sort them this way. This page does.

**For the whole boundary, the guess is wrong.** A flood is the easiest attack, and it isn't the worst one. Fixed limits are enough against it, and most of the design is about the rest.

## Order of the work

| Order | Threat | Work in this RFC |
| --- | --- | --- |
| 1 | A tricked proxy | The most. [15 tricks](tricks.md), each with one control in one place and a hostile guest that tries it. This comes first because code can stop it |
| 2 | An agent that uses what it may use | Little code, because no check can tell a good request from a bad one. [A narrow right](credentials.md#kinds-for-github) helps, such as an App's token for one repository, or a push of one commit. Later, a list of destinations comes with [a refusal](credentials.md#a-request-that-matches-no-entry) of other requests |
| 3 | A flood | [Fixed limits](floods.md) for each workload. `main` has most of them |
| 4 | The hypervisor | Nothing new. The short list of devices, the raw disks, and the sandbox are there. Take a new version of Cloud Hypervisor within days when it fixes a hole |
| 5 | A takeover | Only the sandbox |

The first two have the same risk. The likelier one is second here, because its remedy is a decision of the person who writes the entry.
