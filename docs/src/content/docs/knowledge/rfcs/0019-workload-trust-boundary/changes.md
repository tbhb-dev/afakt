---
type: RFC Page
title: Each page that changes
description: What each page of RFC-0009, the architecture, the security records, and the requirements says today and what it says after approval, and what this RFC leaves out.
x-afakt-id: 01mb38ej2ffwx8a47hp1rd733v
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, secrets]
sidebar: {label: Changes, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Each page that changes

Each new way replaces the old one in one go. The updates wait for the approval of this RFC, and RFC-0009 comes first.

## RFC-0009

| Page | Says today | Says then |
| --- | --- | --- |
| [Overview](../0009-credential-brokering/index.md) | The server adds the credential and calls the site. The token never reaches the workload's host | The proxy adds it and calls the site. It gets the value [through the supervisor](credentials.md#the-way-of-a-credential), and holds it only in memory |
| | Private clones pass through the server, and a measurement comes first | They go straight to the site. No measurement decides |
| | The token of `gitPush` stays in the server | Only the signing key does, with the key of a GitHub App |
| | The diagram has a second way, through the server | One way, from the proxy to the site |
| [The entry](../0009-credential-brokering/rules.md) | Neither the App's key nor its token goes to a worker | The key doesn't. The token goes to the supervisor and the proxy |
| | The server requests the App's token at the first match | At the start of the instance, with the other values |
| | The server checks the right to use a secret again for each request | Whenever it gives a value out, and it takes the value back when the right ends |
| [Requests](../0009-credential-brokering/requests.md) | The server writes the headers of a matching request. It also refuses an answer that repeats the token, and ends requests | The proxy does |
| | A request that matches gets `503` while the server is down | It goes on [for 5 minutes](credentials.md#while-the-server-is-away), and gets `503` then |
| | After somebody removes an entry, its requests go to the server, which sends them on bare | The proxy sends them on bare |
| | A request that doesn't match goes on | The same while egress is open. With a list of allowed destinations, [it gets `403`](credentials.md#a-request-that-matches-no-entry) |
| | One audit record for a grant, before the first use. The server logs each matching request | One record each time that the server gives a value out. The proxy writes the line for each request, with the same fields |
| [The proxy](../0009-credential-brokering/proxy.md) | The proxy sorts, and the server adds. The server doesn't trust the proxy's choice | The proxy does both. The server checks the entry when it gives the value out |
| | A route `POST /v1/brokered/requests`, and a client for sites in the server | One long request of the supervisor. The client for sites is in the proxy |
| | The proxy with the credential is the worst alternative | It's the chosen one. The others are out |
| | The first build in six steps | [Step 5](steps.md#the-steps) here. The kinds and their order are the same |
| [Security](../0009-credential-brokering/security.md) | A hostile guest can't get a value, even from a proxy under its control | It can't without a takeover. After one, [it gets the values](threat-model.md#accepted-risks) |
| | The server's parser, and its limits on bodies and memory | The whole section goes. The proxy streams a body and doesn't hold it |
| | 16 brokered requests at a time, and 32 new ones a second | [The common limit](floods.md#limits-of-a-workload) of 64 open ones and 64 a second, which also covers connections and lookups |
| | A key for each boot | A certificate for each of the two processes |
| [Signing and pushing](../0009-credential-brokering/signing.md) | The supervisor opens the stream for a signature, with the key of the boot | The proxy does, on its link, whose certificate says which instance asks |
| | No limit on the number of signatures | 200 at once, and then one a second |
| | The server reads the start of a push, and then connects to the forge | The proxy does. The conditions and limits stay |
| | The key and the SSH agent are in the server. A signature needs a record and the namespace `git`, and a workflow has three workloads | The same |
| [Changes](../0009-credential-brokering/changes.md) | Tokens stay in the server. The server is the answer to the open question of who adds the token | The proxy, with a link to this RFC |
| [Trials](../0009-credential-brokering/trials.md) | The speed of a clone through the server is unknown, and blocks the build for workers | The row goes. [T4](steps.md#trials) measures the proxy. The push to the real GitHub goes through the proxy |

**The rest of RFC-0009 doesn't change.** That's the list `credentials` with its kinds and fields. It's also how a path matches, the secret types with their fixed hosts, overlaps, and which hosts the proxy decrypts.

[RFC-0010](../0010-secret-types/types.md) doesn't change. The proxy now needs its type `secret.Data` too, which prints as `[secret]`.

## Workload architecture

| Page | Says today | Says then |
| --- | --- | --- |
| [`supervision.md`](../../engineering/architecture/workloads/supervision.md) | The supervisor makes all network connections, copies bytes, and never hands over a socket | It hands sockets over, and stays out of the traffic. It gets the credentials. The table of passed sockets goes |
| [`vm-hardening.md`](../../engineering/architecture/workloads/vm-hardening.md) | A guest gains nothing from a takeover. The proxy has pipes only | It gains the network and the credentials of its workload. The sandbox keeps files and programs from it |
| [`network-egress.md`](../../engineering/architecture/workloads/network-egress.md) | The proxy parses, and the supervisor resolves, decides, and connects. The guest resets a connection over the rate | The proxy does it all. The host counts the rate, and such a connection waits |
| [`network-credentials.md`](../../engineering/architecture/workloads/network-credentials.md) | No process on the host of a workload has a provider's secret. The server adds the forge's token | That holds for model accounts and signing keys. The proxy adds all others |
| [`network-policies.md`](../../engineering/architecture/workloads/network-policies.md) | Signed revisions and heartbeats. The supervisor applies the rules. A late receipt closes the network | Plain ones over the supervisor's link. The proxy applies them. The limit of 5 minutes stays, and the one for receipts goes |
| [`network-ingress.md`](../../engineering/architecture/workloads/network-ingress.md) | The supervisor checks a published port and its generation | The proxy does |
| [`identity.md`](../../engineering/architecture/workloads/identity.md) | One certificate, for the supervisor. The proxy opens the streams on its connection | A certificate and a link for each process. The table of keys gets the proxy's key, and says who holds a credential |
| [`containment.md`](../../engineering/architecture/workloads/containment.md) | A quarantine closes the streams, then the session. The server repeats each limit | It kills the proxy. The server counts only what it alone can count. The page gets [the limits of a workload](floods.md#limits-of-a-workload) |
| [`process-identity.md`](../../engineering/architecture/workloads/process-identity.md) | The supervisor uses the guest's word about a process in the rules | The proxy does |
| [`vm-control-api.md`](../../engineering/architecture/workloads/vm-control-api.md) | The supervisor encrypts the supervisor connection, and signs the audit records | Each process encrypts its own link. Records are plain. The guest's side belongs to the design of the new API |
| [`lifecycle.md`](../../engineering/architecture/workloads/lifecycle.md) | A destroy doesn't use the supervisor connection, because a guest could control the proxy | It doesn't, because the proxy can hang and the link can be down |
| [`model.md`](../../engineering/architecture/workloads/model.md) | The loop for the containers runs in the proxy | The same, with the new sockets in its table of processes |
| [`linux-vmm.md`](../../engineering/architecture/workloads/linux-vmm.md), [`macos-vmm.md`](../../engineering/architecture/workloads/macos-vmm.md), and [`windows-vmm.md`](../../engineering/architecture/workloads/windows-vmm.md) | The proxy's sandbox has no network. On Windows, the supervisor never passes a socket | [The sandbox with a network](processes.md#the-sandbox-on-each-system), and how a socket gets there |
| [`command-path.md`](../../engineering/architecture/workloads/command-path.md) and [`command-execution.md`](../../engineering/architecture/workloads/command-execution.md) | The supervisor passes the bytes of a command to the proxy | It hands over the socket of the caller |

The diagrams of these pages change with them.

## Other architecture

| Page | Says today | Says then |
| --- | --- | --- |
| [Context](../../engineering/architecture/03-context-and-scope.md), [solution strategy](../../engineering/architecture/04-solution-strategy.md), [building blocks](../../engineering/architecture/05-building-block-view.md), and `workspace.dsl` | The supervisor checks and makes every connection, and has the one link | The proxy checks and connects. Each has a link |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | The key of the workload's certificate authority stays in the supervisor | The proxy has it too |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | A confined child reads the guest | It also connects |
| [Architecture decisions](../../engineering/architecture/09-architecture-decisions.md) | The supervisor makes every connection itself. Tokens stay out of the workload's host | Both decisions of 2026-12-30 replace that |
| Audit: [`index.md`](../../engineering/architecture/audit/index.md), [`writing.md`](../../engineering/architecture/audit/writing.md), and [`integrity.md`](../../engineering/architecture/audit/integrity.md) | Signed records go through the proxy, and a signed receipt comes back | The proxy gives the content. The supervisor numbers, stores, and sends it. Only the server still signs its own chain |
| [Audited actions](../../engineering/architecture/audit/actions.md) | A grant, once for each version of a secret | Each time that the server gives a value out |
| [Secrets: exposure](../../engineering/architecture/secrets/exposure.md) | A worker's computer has no value | It has the values of entries, in the memory of the proxy |
| [Secrets: access](../../engineering/architecture/secrets/access.md) and [rotation](../../engineering/architecture/secrets/rotation.md) | Nothing about a value outside the server | The server sends a new version, or its end, to each instance that has the old one |
| [Agent identity](../../engineering/architecture/agents/identity.md) | The proxy could misuse the launch token | The token takes the way of a credential. The sentence goes |

## Security records

| Record | Says then |
| --- | --- |
| R1, R6, C4, C5, C6, C8, C12, C14, TB2, TB6, TB8, G1, G2, and Z3 | What [the threat model afterward](threat-model.md) says for each |
| [R8](../../engineering/security/threats/data-sent-out-by-a-guest.md) and [R10](../../engineering/security/threats/attacks-on-other-computers.md) | The proxy connects, and an entry adds a repository that a guest can send out |
| [A1](../../engineering/security/assumptions/trusted-computers.md) and [TA1](../../engineering/security/actors/hostile-guest-code.md) | A link to A8. A1 also covers the values on a worker's computer |
| [The threat model's architecture](../../engineering/security/threat-model/02-architecture.md) and `trust-zones.d2` | The proxy as a component and a zone, and its links |
| [Boot key](../../engineering/security/assets/boot-key.md), [connection log](../../engineering/security/assets/connection-log.md), and [supervisor's log](../../engineering/security/assets/supervisor-log.md) | Which of the two processes has or writes it |
| New | A8, R20, R21, C20, C21, C22, Z10, and an asset for the value of an entry |

## Requirements

| Requirement | Says then |
| --- | --- |
| [`confined-reader`](../../../../../requirements/supervisor/confined-reader.yaml), approved | [The new text](machinery.md#the-new-requirement) |
| [`audit-silent-server`](../../../../../requirements/supervisor/audit-silent-server.yaml) | Goes |
| [`audit-until-receipt`](../../../../../requirements/supervisor/audit-until-receipt.yaml) | The words `with a signature` go, and the reason becomes a link that breaks |
| [`brokered-match-own-record`](../../../../../requirements/server/brokered-match-own-record.yaml) | The server gives out a value only for an entry in its own record of the instance |
| [`brokered-boot-key`](../../../../../requirements/server/brokered-boot-key.yaml) | The certificate replaces the key |
| [`brokered-secret-outside-host`](../../../../../requirements/server/brokered-secret-outside-host.yaml) | The words `and from its host` go. On the host, a value is only in memory. The key of a GitHub App and signing keys stay in the server |
| [`brokered-grant-record`](../../../../../requirements/server/brokered-grant-record.yaml) | A record each time that the server gives a value out |
| [`brokered-redirect`](../../../../../requirements/server/brokered-redirect.yaml), [`brokered-unusual-path`](../../../../../requirements/server/brokered-unusual-path.yaml), [`brokered-answer-repeats-secret`](../../../../../requirements/server/brokered-answer-repeats-secret.yaml), [`brokered-github-letter-case`](../../../../../requirements/server/brokered-github-letter-case.yaml), [`brokered-push-upload`](../../../../../requirements/server/brokered-push-upload.yaml), [`push-one-commit`](../../../../../requirements/server/push-one-commit.yaml), [`push-new-branch-only`](../../../../../requirements/server/push-new-branch-only.yaml) | The supervisor's system fulfills them, and no longer the server |
| [`brokered-right-taken-away`](../../../../../requirements/server/brokered-right-taken-away.yaml), [`brokered-instance-ends`](../../../../../requirements/server/brokered-instance-ends.yaml), [`brokered-next-request-new-value`](../../../../../requirements/server/brokered-next-request-new-value.yaml), [`removed-credential`](../../../../../requirements/server/removed-credential.yaml) | Both systems fulfill them. A new one sets the limit of 5 minutes without the link |
| [`brokered-unmatched-goes-on`](../../../../../requirements/supervisor/brokered-unmatched-goes-on.yaml) | Gets the condition that egress is open. A new one covers the refusal |
| New ones | Each [trick](tricks.md#the-tricks) without a requirement, the [flood test](floods.md#test), a supervisor that doesn't keep a value, and an encrypted link in each case |

## Faults, terms, and the manual

| Area | What changes |
| --- | --- |
| Faults | [`brokered-answer-has-secret`](../../engineering/faults/brokered-answer-has-secret.md), [`brokered-credential-refused`](../../engineering/faults/brokered-credential-refused.md), [`brokered-secret-taken-away`](../../engineering/faults/brokered-secret-taken-away.md), and [`brokered-transfer-breaks`](../../engineering/faults/brokered-transfer-breaks.md) name the server as the system, and then the supervisor's. A clone no longer goes through the server. In [`github-app-token-unavailable`](../../engineering/faults/github-app-token-unavailable.md), the entry is without a value from the start. [`server-hangs`](../../engineering/faults/server-hangs.md) gets the limit of 5 minutes. A new page covers a proxy that ends by itself |
| Terms | [`afakt-workload-proxy`](../../terms/afakt-workload-proxy.md), [`afakt-workload`](../../terms/afakt-workload.md), [`supervisor-connection`](../../terms/supervisor-connection.md), [`egress-mediator`](../../terms/egress-mediator.md), [`egress-floor`](../../terms/egress-floor.md), [`guest-connection`](../../terms/guest-connection.md), [`model-endpoint`](../../terms/model-endpoint.md), and [`workload-certificate-authority`](../../terms/workload-certificate-authority.md) say which process does it |
| Manual | [The kinds for GitHub](credentials.md#kinds-for-github), what to revoke after a takeover, and a warning about an address that returns a request's headers |

## Parts of the older designs

| Part | Fate |
| --- | --- |
| A second session after a break, a lifted quarantine, and calls that go on | **Later.** The guest signs in once for each boot. Nothing here is in the way of a second session |
| [Streams with whole IP packets](../../engineering/architecture/workloads/network-egress.md#ip-streams), and UDP | **Later,** as before. The proxy has the sockets for them |
| [Saved answers](../../engineering/architecture/workloads/network-egress.md#saved-answers) of the name servers for up to 5 minutes | **Kept,** in the proxy |
| `dns.afakt.internal` in the guest, with a certificate from the supervisor | **Kept** |
| The keys of the boot in the encrypted file with the saved memory | **Kept.** The supervisor made them, and writes them |
| The [traffic limits and circuit breakers](../../engineering/architecture/workloads/containment.md#traffic-limits) for each profile | **Later,** in the proxy. [Fixed limits](floods.md#limits-of-a-workload) come first |
| Isolation levels, the Windows service, and the hypervisor's sandbox | **Kept** |
| Support for a proxy, a server, or saved data of an older version | **Dropped,** wherever a page still plans for it |

## Left out

| What | When | Reason |
| --- | --- | --- |
| A sandbox on Linux and macOS that refuses the ports of afakt's own services | No | It would only help after a takeover. [Question 4](index.md#questions-for-the-operator) |
| A value that the proxy requests at its first use | No | The same, and it needs one more message |
| An authority for certificates that a person added to the computer | Later | Until then, a private forge with its own authority can't be a brokered host |
| Names from the computer's `hosts` file and `.local` names | No | They lead to private addresses, which afakt refuses |
| HTTP/2, gRPC, and WebSocket on a brokered host | Later | One protocol is easier to get right, and RFC-0009 leaves them out too |
| A search through the body of an answer | No | [Compression and other forms](tricks.md#the-tricks) get past it |
| One proxy for more than one workload | No | A flood or a crash would hit each of them. OpenShell has [the question open](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/rfc/0018-multi-sandbox-ha-supervisors/README.md#L282) for its shared process |
| Signing whole requests, as Amazon's services want | Later | Nobody needs it yet. The proxy could do it, with the key as the value of an entry |
