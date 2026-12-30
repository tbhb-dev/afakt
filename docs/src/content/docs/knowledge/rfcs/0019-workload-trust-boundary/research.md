---
type: RFC Page
title: Boundaries of other products
description: How OpenShell and similar products place the process that reads a guest's traffic, where they add credentials, and what this RFC takes from each.
x-afakt-id: 01mb38ej2kf1qvfqmykg55mbax
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, secrets]
sidebar: {label: Research, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Boundaries of other products

Each statement here comes from the linked source. Nobody ran these programs for this RFC.

## OpenShell

OpenShell is the closest relative, and its boundary is the one that this RFC proposes. Its **supervisor** has the job of afakt's proxy.

- **It's trusted, and it decides.** The documentation puts [the supervisor and the sandbox on opposite sides](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/docs/about/architecture.mdx#L41-L45) of the boundary.
- **It has the real credentials in its memory,** in [a table from placeholders to values](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-core/src/secrets.rs#L266-L280), and adds them itself.
- **It opens the connections itself,** to [addresses that it has checked](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/proxy.rs#L5080).
- **It doesn't have a sandbox on the host,** as far as a search of its code found. Its own RFC [leaves open](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/rfc/0018-multi-sandbox-ha-supervisors/README.md#L282) whether a compromise is acceptable for a supervisor that sandboxes share.

| Adopted from it | Different here |
| --- | --- |
| A credential belongs to a host name with a port and a path. The check is at the place that adds the value | One proxy for each workload, always |
| [The name of the tunnel and of the request agree](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/l7/relay.rs#L317-L333) | A sandbox around the proxy |
| [HTTP/1.1 only](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/l7/tls.rs#L232) where it decrypts | A name in the rules [doesn't open private addresses](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/proxy.rs#L5184-L5203). Whoever controls its DNS would choose the address |
| Connections end when the credential that they used changes | It decrypts only destinations with a credential, and not every connection |
| A change of the rules leads to [another check of open connections](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/crates/openshell-supervisor-network/src/opa/revalidation.rs#L4-L29) | The proxy redacts a credential in an answer's headers. OpenShell [doesn't change answers](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/docs/how-it-works/providers/overview.mdx#L304-L308) yet, and has [a proposal for the same](https://github.com/ai-openshell/openshell/issues/6653) |

## Place of the credential

| Product | The process that reads the traffic also has the credential | What this RFC takes from it |
| --- | --- | --- |
| OpenShell | Yes | The boundary |
| [Matchlock](https://github.com/jingkaihe/matchlock/blob/94d096ceb46cf2598b287f6ea6c9851081e35b99/pkg/net/http.go#L152-L186) | Yes | Two warnings. It takes the name from the handshake and never compares `Host`. It also [looks a name up for the check](https://github.com/jingkaihe/matchlock/blob/94d096ceb46cf2598b287f6ea6c9851081e35b99/pkg/policy/engine.go#L394), and then again for the connection |
| [`microsandbox`](https://github.com/superradcompany/microsandbox/blob/e824ec3d09899fe787f77e32f65f242535990e7e/crates/network/lib/engine/secrets/handler.rs) | Yes | The price of placeholders |
| [`iron-proxy`](https://github.com/ironsh/iron-proxy/blob/8c03328e7be5884f43b12afd72e83c7114ba8100/internal/proxy/proxy.go#L444-L492) | Yes | One function that compares all names and refuses odd paths. A check of the address [right before `connect`](https://github.com/ironsh/iron-proxy/blob/8c03328e7be5884f43b12afd72e83c7114ba8100/internal/dnsguard/dnsguard.go#L168-L189), which `main` has too |
| [GitHub's agent firewall](https://github.com/github/gh-aw-firewall/blob/f7d3fad117505ca7b17ddc8c87bf71c6b383d92a/src/services/service-security.ts) | Yes, in a container of its own without privileges | That such a process deserves a sandbox. The made-up token for programs that want one |
| [Modal](https://modal.com/docs/guide/outbound-policies) | Not stated | It resolves names itself, and a rule can't open private ranges. A new rule ends connections that it no longer allows |
| [Vercel](https://vercel.com/docs/sandbox/concepts/firewall) | Not stated | Rules without a placeholder. A request without a match goes on, and a last rule can refuse it |
| [Cloudflare](https://developers.cloudflare.com/containers/configuration/outbound-traffic/) | The customer's own code outside the container adds it | A warning. The match uses the name in the handshake, but the request's address comes from `Host` |
| [Agent Substrate](https://github.com/agent-substrate/substrate/blob/e25999d9378a3ea22b66ef61b6bc9bb90c92c818/docs/guides/egress-traffic.md) | A gateway for all workloads does. A forwarder beside each workload doesn't | Nothing that the guest says about its destination counts as proof |
| [`srt proxy`](https://github.com/anthropic-experimental/sandbox-runtime/blob/47408b1994099a3c42dbb849e95d225dbfabaf2b/docs/srt-proxy.md) | A second process decides and has the credentials. The proxy gets the value with each permission | A closed door for `TRACE`. It also shows that the value passes through whichever process connects |

**Five of these ten add the credential in the process that reads the traffic.** Two don't say, and three split the jobs. This research read the pages and files behind the table, and didn't find a plan for a guest that compromises that process. For Agent Substrate, [its workers are on the trusted side](https://github.com/agent-substrate/substrate/blob/e25999d9378a3ea22b66ef61b6bc9bb90c92c818/docs/security/threat-model.md#L28). Against a compromise of its gateway, the project recommends other computers for it.

## A sandboxed process with a network

Browsers have built what this RFC needs from a sandbox. [Processes](processes.md#the-sandbox-on-each-system) links the rules of Chromium's network process for each system.

## A machine without a network card

One finding is about afakt's hypervisors, and not about the proxy. `gondolin` started machines without a network card, and its hypervisor library then [gave the guest the host's own network](https://github.com/earendil-works/gondolin/blob/aa075db96ebf566e120e5611fc2905532c5ee8e1/CHANGELOG.md) through the socket device. afakt uses other hypervisors. Its test that [nothing gets out without the capture rules](../../engineering/architecture/workloads/network-egress.md#tests-that-have-to-pass) covers this case, so it belongs to the first tests with a hostile guest.
