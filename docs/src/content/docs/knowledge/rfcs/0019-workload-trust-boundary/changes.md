---
type: RFC Page
title: Dropped, later, and pages to update
description: What this RFC replaces in RFC-0009 and in the workload design, what it leaves out and why, and each page, requirement, and term to update after approval.
x-afakt-id: 01mb38ej2ffwx8a47hp1rd733v
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security, secrets]
sidebar: {label: Changes, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dropped, later, and pages to update

Each new way replaces the old one. [Machinery](machinery.md) has the pieces that expect a hostile proxy, and this page has everything else.

## Parts of RFC-0009

The entries, their kinds and fields, the paths, the secret types, signing, and the workflow with three workloads don't change. These parts do:

| Part | Where | Fate |
| --- | --- | --- |
| The proxy sorts, and the server adds and calls the site | [The proxy](../0009-credential-brokering/proxy.md#who-adds-the-credential) | **Replaced by** [the proxy for both](credentials.md#the-answer), if the operator agrees |
| Private clones pass through the server | [Overview](../0009-credential-brokering/index.md) | **The same.** Until the operator answers, it stands |
| A token that lasts an hour goes to the supervisor if the server is too slow | [Alternatives](../0009-credential-brokering/proxy.md#alternatives) | **Replaced by** such a token in the proxy, from the start |
| The measurement of a clone through the server | The same page | **Dropped.** T4 measures the proxy |
| The route `POST /v1/brokered/requests` | The same page | **Replaced by** a request for a grant, which has only an entry's name |
| The shared client to sites in the server | The same page | **Changes.** It moves to the proxy. For models, the gateway still has one in the server |
| A key for each boot | [The link](../0009-credential-brokering/security.md#the-link-to-the-server) | **Replaced by** the certificate |
| Limits for bodies in the server | [The server's parser](../0009-credential-brokering/security.md#the-servers-parser) | **Dropped.** The proxy streams a body and doesn't hold it. The limit on the head stays |
| 16 brokered requests at a time, and 32 new ones per second | The same page | **Kept,** in the proxy |
| Brokered requests fail while the server is down | [Changes to a running instance](../0009-credential-brokering/requests.md#changes-to-a-running-instance) | **Replaced by** the limit of 5 minutes |
| After somebody removes an entry, its requests go on without the credential | The same page | **Kept,** while egress is open |
| A request that doesn't match goes on | [Requests](../0009-credential-brokering/requests.md#a-request-that-doesnt-match) | **Kept,** while egress is open. With a list of allowed destinations, it [gets `403`](credentials.md#a-request-that-matches-no-entry) |
| The server's record of each request | [Records](../0009-credential-brokering/requests.md#records) | **Changes.** The proxy writes the line with the same fields, and sends it to the server |
| The refusal of an answer whose head has the value | [Answers](../0009-credential-brokering/requests.md#answers) | **Kept,** in the proxy |

## Parts of the workload design

| Part | Where | Fate |
| --- | --- | --- |
| A second session after a break, a lifted quarantine, and calls that go on | [Supervision](../../engineering/architecture/workloads/supervision.md#unresponsive-guest), [containment](../../engineering/architecture/workloads/containment.md#lift-a-quarantine) | **Later.** The guest signs in once for each boot. This RFC doesn't bring it back, and nothing here is in its way |
| Streams with whole IP packets | [Network egress](../../engineering/architecture/workloads/network-egress.md#ip-streams) | **Later,** as before. The proxy unpacks them and connects by itself |
| UDP | [Network egress](../../engineering/architecture/workloads/network-egress.md#udp-streams) | **Kept,** later. The proxy has the socket. The form of the stream belongs to the guest's API |
| Old answers of the name servers for up to 5 minutes | [Saved answers](../../engineering/architecture/workloads/network-egress.md#saved-answers) | **Kept,** in the proxy |
| `dns.afakt.internal` in the guest, with a certificate from the supervisor | [Network egress](../../engineering/architecture/workloads/network-egress.md#internal-names) | **Changes.** The proxy signs it |
| Keys in the encrypted file with the saved memory | [Identity](../../engineering/architecture/workloads/identity.md#certificate-of-a-supervisor) | **Kept.** For a suspension, the proxy gives both keys to the supervisor through the pipe, which writes them. The new proxy gets them at the resume |
| One authority of the workload for each boot | [Network credentials](../../engineering/architecture/workloads/network-credentials.md#certificates-for-the-proxy) | **Kept.** The proxy makes it |
| The loop that starts and restarts containers runs in the proxy | [Workload model](../../engineering/architecture/workloads/model.md) | **Kept.** It reads what the guest reports |
| Limits on traffic, and the circuit breakers | [Containment](../../engineering/architecture/workloads/containment.md#traffic-limits) | **Kept,** all in the proxy |
| Isolation levels, the Windows service, and the hypervisor's sandbox | [VM hardening](../../engineering/architecture/workloads/vm-hardening.md#isolation-levels) | **Kept.** This RFC doesn't change them |

## Left out

| What | When | Reason |
| --- | --- | --- |
| An authority for certificates that a person added to the computer | Later | The first brokered hosts are public. Until then, a private forge with its own authority can't be a brokered host |
| Names from the computer's `hosts` file and `.local` names | No | They lead to private addresses, which afakt refuses |
| HTTP/2, gRPC, and WebSocket on a brokered host | Later | One protocol is easier to get right, and RFC-0009 leaves them out too |
| A search through the body of an answer | No | [Compression and other forms](tricks.md#the-tricks) get past it |
| One proxy for more than one workload | No | After a takeover, the guest would have the traffic of each one. OpenShell has [that question open](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/rfc/0018-multi-sandbox-ha-supervisors/README.md#L282) for its shared process |
| Signing whole requests, as Amazon's services want | Later | Nobody needs it yet. The proxy could do it, with the key as the value of an entry |
| A filter for addresses around the proxy on Linux | No | It needs root, or the supervisor's word on each connection. That's the machinery that goes |

## Pages to update after approval

| Area | Pages |
| --- | --- |
| Workload architecture | `supervision.md`, `vm-hardening.md`, `network-egress.md`, `network-credentials.md`, `network-policies.md`, `network-ingress.md`, `identity.md`, `containment.md`, `process-identity.md`, `linux-vmm.md`, `macos-vmm.md`, `windows-vmm.md`, `lifecycle.md`, `model.md`, `vm-control-api.md`, `command-path.md`, and `command-execution.md`, with the diagrams of each |
| Other architecture | The arc42 pages 03, 04, 05, 06, 07, and 09, `model-request.d2`, and `workspace.dsl` with its generated files. The audit pages `index.md`, `writing.md`, and `integrity.md` with `path.d2` and `checkpoint.d2`. The secrets pages `exposure.md`, `access.md`, and `rotation.md`, since a worker's computer then has values of entries. Also `agents/identity.md`, `alarms/faults-without-alarm.md`, and `workspaces/volume.md` |
| RFC-0009 | Its overview, `proxy.md`, `requests.md`, `security.md`, `changes.md`, `trials.md`, and `request.d2` |
| Threat model | `01-business-context.md`, `02-architecture.md`, and `trust-zones.d2` |
| Security records | R1, R8, and R10. TB2, TB6, TB8, and Z3. C4, C5, C6, C8, C12, and C14. G1 and G2. A1 and TA1 for their links. The assets for the [boot key](../../engineering/security/assets/boot-key.md), the [connection log](../../engineering/security/assets/connection-log.md), and the [supervisor's log](../../engineering/security/assets/supervisor-log.md). The index of each kind |
| New security records | A8, R20, R21, C20, C21, C22, TB14, Z10, and an asset for the value of an entry |
| Faults | `brokered-answer-has-secret.md`, `brokered-credential-refused.md`, `brokered-secret-taken-away.md`, `brokered-transfer-breaks.md`, `github-app-token-unavailable.md`, and `server-hangs.md`. A new one for a proxy that ends by itself |
| Terms | `afakt-workload-proxy.md`, `afakt-workload.md`, `supervisor-connection.md`, `egress-mediator.md`, `egress-floor.md`, `guest-connection.md`, `model-endpoint.md`, and `workload-certificate-authority.md` |
| Manual | The advice on tokens for `credentials`, and what to revoke after a takeover |

### Requirements

| Requirement | Change |
| --- | --- |
| [`confined-reader`](../../../../../requirements/supervisor/confined-reader.yaml), approved | The words `or to the network` go, with the test `network`. It says that the process can't start a program |
| [`audit-silent-server`](../../../../../requirements/supervisor/audit-silent-server.yaml) | Goes |
| [`audit-until-receipt`](../../../../../requirements/supervisor/audit-until-receipt.yaml) | The words `with a signature` go, and the reason becomes a link that breaks |
| [`brokered-match-own-record`](../../../../../requirements/server/brokered-match-own-record.yaml) | The server gives a value only for an entry in its own record of the instance |
| [`brokered-boot-key`](../../../../../requirements/server/brokered-boot-key.yaml) | The certificate replaces the key |
| [`brokered-secret-outside-host`](../../../../../requirements/server/brokered-secret-outside-host.yaml) | The words `and from its host` go. The value is only in the proxy's memory. The key of a GitHub App and signing keys stay in the server |
| [`brokered-redirect`](../../../../../requirements/server/brokered-redirect.yaml), [`brokered-unusual-path`](../../../../../requirements/server/brokered-unusual-path.yaml), [`brokered-answer-repeats-secret`](../../../../../requirements/server/brokered-answer-repeats-secret.yaml), [`brokered-github-letter-case`](../../../../../requirements/server/brokered-github-letter-case.yaml), [`brokered-push-upload`](../../../../../requirements/server/brokered-push-upload.yaml), [`push-one-commit`](../../../../../requirements/server/push-one-commit.yaml), [`push-new-branch-only`](../../../../../requirements/server/push-new-branch-only.yaml) | The supervisor's system fulfills them, and no longer the server |
| [`brokered-right-taken-away`](../../../../../requirements/server/brokered-right-taken-away.yaml), [`brokered-instance-ends`](../../../../../requirements/server/brokered-instance-ends.yaml), [`brokered-next-request-new-value`](../../../../../requirements/server/brokered-next-request-new-value.yaml), [`removed-credential`](../../../../../requirements/server/removed-credential.yaml) | Both systems fulfill them. A new one sets the limit of 5 minutes without the link |
| [`brokered-unmatched-goes-on`](../../../../../requirements/supervisor/brokered-unmatched-goes-on.yaml) | Gets the condition that egress is open. A new one covers the refusal |
| [`launch-token-outside-guest`](../../../../../requirements/supervisor/launch-token-outside-guest.yaml), [`resume-keys-only-in-memory`](../../../../../requirements/supervisor/resume-keys-only-in-memory.yaml) | Their text stays, because the proxy belongs to the supervisor's system |
| New ones | Each row of the [tricks](tricks.md#the-tricks) without a requirement, the sandbox without files and programs, and an encrypted link in each case |
