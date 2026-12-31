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

Each new way replaces the old one in one go. With the operator's approval of this RFC, the pages of RFC-0009 and RFC-0010 got their changes, and an architecture page can describe the design now, as long as it says what nobody has built. Everything else changes with the [step](steps.md#the-steps) that builds it. The first version brings two processes and passed sockets, the sandbox brings the proxy's new rights, and each later step brings its own rows.

## RFC-0009

**[RFC-0009](../0009-credential-brokering/index.md) changes together with this RFC.** Its pages already say this:

- The proxy adds a credential and calls the site. The value comes from the server through the supervisor.
- `githubPersonalAccessToken` covers [GitHub's API](../0009-credential-brokering/rules.md#githubs-api), and not only reading with Git.
- The server doesn't parse requests with a credential anymore, and nobody has to measure a clone through it.
- An entry can have [a placeholder](../0009-credential-brokering/rules.md#placeholders), and an answer that repeats the credential gets [redacted](../0009-credential-brokering/requests.md#answers).
- [A token for each service](processes.md#connections-to-the-server) replaces the key for each boot, in a later step, as RFC-0023 has it.

The rest of an entry, the matching of a path, the types with their fixed host names, overlaps, and the destinations that the proxy decrypts stay as they were.

**[RFC-0010](../0010-secret-types/types.md#the-provider-interface) gets one more optional interface for providers,** with the method [`Placeholder()`](../0009-credential-brokering/rules.md#generated-placeholders). [RFC-0020](../0020-secret-providers/index.md#registration) then has that one too. The proxy also needs the type `secret.Data`, which prints as `[secret]`.

## Workload architecture

| Page | Says today | Says then |
| --- | --- | --- |
| [`supervision.md`](../../engineering/architecture/workloads/supervision.md) | The supervisor makes all network connections, copies bytes, and never passes a socket on | It passes sockets on, and stays out of the traffic. It gets the credentials. The table of passed sockets goes |
| [`vm-hardening.md`](../../engineering/architecture/workloads/vm-hardening.md) | A guest gains nothing from a compromise. The proxy has pipes only | It gains the network and the credentials of its workload. The sandbox keeps files and programs from it |
| [`network-egress.md`](../../engineering/architecture/workloads/network-egress.md) | The proxy parses, and the supervisor resolves, decides, and connects. The guest resets a connection over the rate | The proxy does it all. The host counts the rate, and such a connection waits |
| [`network-credentials.md`](../../engineering/architecture/workloads/network-credentials.md) | No process on the host of a workload has a provider's secret. The server adds the forge's token | That holds for model accounts and signing keys. The proxy adds all others |
| [`network-policies.md`](../../engineering/architecture/workloads/network-policies.md) | Signed revisions and heartbeats. The supervisor applies the rules. A late receipt closes the network | Plain ones over the supervisor-server connection. The proxy applies them. The limit of 5 minutes stays, and the one for receipts goes |
| [`network-ingress.md`](../../engineering/architecture/workloads/network-ingress.md) | The supervisor checks a published port and its generation | The proxy does |
| [`identity.md`](../../engineering/architecture/workloads/identity.md) | One certificate, for the supervisor. The proxy opens the streams on its connection | A connection for each process, with [tokens](processes.md#connections-to-the-server). The table of keys gets the proxy's, and says who holds a credential |
| [`containment.md`](../../engineering/architecture/workloads/containment.md) | A quarantine closes the streams, then the session. The server repeats each limit | It kills the proxy. The server counts only what it alone can count. The page gets [the limits of a workload](denial-of-service.md#limits-of-a-workload) |
| [`process-identity.md`](../../engineering/architecture/workloads/process-identity.md) | The supervisor uses the guest's word about a process in the rules | The proxy does |
| [`vm-control-api.md`](../../engineering/architecture/workloads/vm-control-api.md) | The supervisor encrypts the supervisor-server connection, and signs the audit records | Each process encrypts its own connection. Records are plain. The guest's side belongs to the design of the new API |
| [`lifecycle.md`](../../engineering/architecture/workloads/lifecycle.md) | A destroy doesn't use the supervisor-server connection, because a guest could control the proxy | It doesn't, because the proxy can hang and the connection can be down |
| [`model.md`](../../engineering/architecture/workloads/model.md) | The loop for the containers runs in the proxy | The same, with the new sockets in its table of processes |
| [`linux-vmm.md`](../../engineering/architecture/workloads/linux-vmm.md), [`macos-vmm.md`](../../engineering/architecture/workloads/macos-vmm.md), and [`windows-vmm.md`](../../engineering/architecture/workloads/windows-vmm.md) | The proxy's sandbox has no network. On Windows, the supervisor never passes a socket | [The sandbox with a network](processes.md#the-sandbox-on-each-system), and how a socket gets there |
| [`command-path.md`](../../engineering/architecture/workloads/command-path.md) and [`command-execution.md`](../../engineering/architecture/workloads/command-execution.md) | The supervisor passes the bytes of a command to the proxy | It passes the socket of the caller on |

The diagrams of these pages change with them.

## Other architecture

| Page | Says today | Says then |
| --- | --- | --- |
| [Context](../../engineering/architecture/03-context-and-scope.md), [solution strategy](../../engineering/architecture/04-solution-strategy.md), [building blocks](../../engineering/architecture/05-building-block-view.md), and `workspace.dsl` | The supervisor checks and makes every connection, and has the one connection to the server | The proxy checks and connects. Each has a connection |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | The key of the workload's certificate authority stays in the supervisor | The proxy has it too |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | A confined child reads the guest | It also connects |
| [Architecture decisions](../../engineering/architecture/09-architecture-decisions.md) | The supervisor makes every connection itself. Tokens stay out of the workload's host | [The operator's decisions](index.md#decided-already) replace that |
| Audit: [`index.md`](../../engineering/architecture/audit/index.md), [`writing.md`](../../engineering/architecture/audit/writing.md), and [`integrity.md`](../../engineering/architecture/audit/integrity.md) | Signed records go through the proxy, and a signed receipt comes back | The proxy gives the content. The supervisor numbers, stores, and sends it. Only the server still signs its own chain |
| [Audited actions](../../engineering/architecture/audit/actions.md) | A grant, once for each version of a secret | Each time that the server gives a value out |
| [Secrets: exposure](../../engineering/architecture/secrets/exposure.md) | A worker's host has no value | It has the values of entries, in the memory of the proxy |
| [Secrets: access](../../engineering/architecture/secrets/access.md) and [rotation](../../engineering/architecture/secrets/rotation.md) | Nothing about a value outside the server | The server sends a new version, or its end, to each instance that has the old one |
| [Agent identity](../../engineering/architecture/agents/identity.md) | The proxy could misuse the launch token | There's no launch token. The server [finds the launch](../0023-spiffe-identities/tokens-and-routes.md#from-a-token-to-an-agent) in its record of the instance, if there is one. The sentence goes |

## Security records

| Record | Says then |
| --- | --- |
| R1, R6, C4, C5, C6, C8, C12, C14, TB2, TB6, TB8, G1, G2, and Z3 | What [the threat model afterward](threat-model.md) says for each |
| [R8](../../engineering/security/threats/data-sent-out-by-a-guest.md) and [R10](../../engineering/security/threats/attacks-on-other-computers.md) | The proxy connects, and an entry adds a repository that a guest can send out |
| [A1](../../engineering/security/assumptions/trusted-computers.md) and [TA1](../../engineering/security/actors/hostile-guest-code.md) | A link to A8. A1 also covers the values on a worker's host |
| [The threat model's architecture](../../engineering/security/threat-model/02-architecture.md) and `trust-zones.d2` | The proxy as a component and a zone, and its connections |
| [Boot key](../../engineering/security/assets/boot-key.md), [connection log](../../engineering/security/assets/connection-log.md), and [supervisor's log](../../engineering/security/assets/supervisor-log.md) | Which of the two processes has or writes it |
| New | A8, R20, R21, C20, C21, C22, Z10, and an asset for the value of an entry |

## Requirements

| Requirement | Says then |
| --- | --- |
| [`confined-reader`](../../../../../requirements/supervisor/confined-reader.yaml), approved | Changed with this RFC, whose approval includes [the new text](compromised-proxy.md#the-new-requirement) |
| [`audit-silent-server`](../../../../../requirements/supervisor/audit-silent-server.yaml) | Goes |
| [`audit-until-receipt`](../../../../../requirements/supervisor/audit-until-receipt.yaml) | The words `with a signature` go, and the reason becomes a connection that breaks |
| [`secrets-stay-inside`](../../../../../requirements/server/secrets-stay-inside.yaml) | Changed with this RFC. The supervisor of a workload may get the values that its `credentials` name |
| [`brokered-match-own-record`](../../../../../requirements/server/brokered-match-own-record.yaml) | Changed with this RFC. The server gives out a value only for an entry in its own record of the instance |
| [`brokered-boot-key`](../../../../../requirements/server/brokered-boot-key.yaml) | A token replaces the key |
| [`brokered-secret-outside-host`](../../../../../requirements/server/brokered-secret-outside-host.yaml) | Changed with this RFC. On the host, a value is only in memory. The key of a GitHub App and signing keys stay in the server |
| [`brokered-grant-record`](../../../../../requirements/server/brokered-grant-record.yaml) | A record each time that the server gives a value out |
| [`brokered-redirect`](../../../../../requirements/server/brokered-redirect.yaml), [`brokered-unusual-path`](../../../../../requirements/server/brokered-unusual-path.yaml), [`brokered-github-letter-case`](../../../../../requirements/server/brokered-github-letter-case.yaml), [`brokered-push-upload`](../../../../../requirements/server/brokered-push-upload.yaml), [`push-one-commit`](../../../../../requirements/server/push-one-commit.yaml), [`push-new-branch-only`](../../../../../requirements/server/push-new-branch-only.yaml) | The supervisor's system fulfills them, and no longer the server |
| [`brokered-answer-repeats-secret`](../../../../../requirements/supervisor/brokered-answer-repeats-secret.yaml) | Changed with this RFC. It belongs to the supervisor's system, because the server never gets the site's answer. The credential gets redacted, and the answer goes on |
| [`brokered-right-taken-away`](../../../../../requirements/server/brokered-right-taken-away.yaml), [`brokered-instance-ends`](../../../../../requirements/server/brokered-instance-ends.yaml), [`brokered-next-request-new-value`](../../../../../requirements/server/brokered-next-request-new-value.yaml), [`removed-credential`](../../../../../requirements/server/removed-credential.yaml) | Both systems fulfill them. A new one sets the limit of 5 minutes without the connection |
| [`brokered-unmatched-goes-on`](../../../../../requirements/supervisor/brokered-unmatched-goes-on.yaml) | Gets the condition that egress is open. A new one covers the refusal |
| [`brokered-placeholder-missing`](../../../../../requirements/supervisor/brokered-placeholder-missing.yaml), new with this RFC | A request without the entry's placeholder gets `403`, apart from Git's own for reading |
| Other new ones | Each [attack](confused-deputy.md#the-attacks) without a requirement, the [test for denial of service](denial-of-service.md#test), a supervisor that doesn't keep a value, and an encrypted connection in each case |

## Faults, terms, and the manual

| Area | What changes |
| --- | --- |
| Faults | [`brokered-credential-refused`](../../engineering/faults/brokered-credential-refused.md), [`brokered-secret-taken-away`](../../engineering/faults/brokered-secret-taken-away.md), and [`brokered-transfer-breaks`](../../engineering/faults/brokered-transfer-breaks.md) name the server as the system, and then the supervisor's. A clone no longer goes through the server. In [`github-app-token-unavailable`](../../engineering/faults/github-app-token-unavailable.md), the entry is without a value from the start. [`server-hangs`](../../engineering/faults/server-hangs.md) gets the limit of 5 minutes. This RFC adds [`proxy-handover-fails`](../../engineering/faults/proxy-handover-fails.md), [`credential-delivery-breaks`](../../engineering/faults/credential-delivery-breaks.md), [`brokered-placeholder-missing`](../../engineering/faults/brokered-placeholder-missing.md), [`workload-certificate-refused`](../../engineering/faults/workload-certificate-refused.md), and [`workload-proxy-ends`](../../engineering/faults/workload-proxy-ends.md) |
| Terms | [`afakt-workload-proxy`](../../terms/afakt-workload-proxy.md), [`afakt-workload`](../../terms/afakt-workload.md), [`supervisor-server-connection`](../../terms/supervisor-server-connection.md), [`egress-mediator`](../../terms/egress-mediator.md), [`egress-floor`](../../terms/egress-floor.md), [`guest-supervisor-connection`](../../terms/guest-supervisor-connection.md), [`model-endpoint`](../../terms/model-endpoint.md), and [`workload-certificate-authority`](../../terms/workload-certificate-authority.md) say which process does it |
| Manual | [The kinds for GitHub](credentials.md#kinds-for-github), what to revoke after a compromise, placeholders, the limits, and a warning about an address that returns a request's headers |

## Parts of the older designs

| Part | Fate |
| --- | --- |
| A second session after a break, and calls that go on | **Later,** in [a step of its own](steps.md#the-steps). The guest signs in once for each boot until then |
| A lifted quarantine | **Later,** because it needs the second session |
| [Streams with whole IP packets](../../engineering/architecture/workloads/network-egress.md#ip-streams), and UDP | **Later,** as before. The proxy has the sockets for them |
| [Saved answers](../../engineering/architecture/workloads/network-egress.md#saved-answers) of the name servers for up to 5 minutes | **Kept,** in the proxy |
| `dns.afakt.internal` in the guest, with a certificate from the supervisor | **Kept** |
| The keys of the boot in the encrypted file with the saved memory | **Kept** until the guest [checks a workload's certificate](../0023-spiffe-identities/changes-and-plan.md#steps). Then only the key of the workload's certificate authority stays there |
| The [traffic limits and circuit breakers](../../engineering/architecture/workloads/containment.md#traffic-limits) for each profile | **Later,** in the proxy. [The limits of this RFC](denial-of-service.md#limits-of-a-workload) come first |
| Isolation levels, the Windows service, and the hypervisor's sandbox | **Kept** |
| Support for a proxy, a server, or saved data of an older version | **Dropped,** wherever a page still plans for it |

## Left out

| What | When | Reason |
| --- | --- | --- |
| A sandbox on Linux that refuses the ports of afakt's own services | No | It would only help after a compromise. [A proposal](index.md#first-version). The profile on macOS refuses the Mac's whole loopback anyway |
| A value that the proxy requests at its first use | No | The same, and it needs one more message |
| An authority for certificates that a person added to the host | Later | Until then, a private forge with its own authority can't get a credential |
| Names from the host's `hosts` file and `.local` names | No | They lead to private addresses, which afakt refuses |
| HTTP/2, gRPC, and WebSocket at a destination with a credential | Later | One protocol is easier to get right, and RFC-0009 leaves them out too |
| A search through the body of an answer | No | [Compression and other forms](confused-deputy.md#the-attacks) get past it |
| One proxy for more than one workload | No | Denial of service or a crash would hit each of them. OpenShell has [the question open](https://github.com/NVIDIA/OpenShell/blob/cc323cf2bf5c65111aa3a65e41291b7608bf1b94/rfc/0018-multi-sandbox-ha-supervisors/README.md#L282) for its shared process |
| Signing whole requests, as Amazon's services want | Later | Nobody needs it yet. The proxy could do it, with the key as the value of an entry |
