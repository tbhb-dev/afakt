---
type: RFC
title: Apple clients for running and supervising a factory
description: A Mac can run a factory or lend it capacity. An operator can answer a question on a phone and inspect the evidence beside the work on an iPad.
x-afakt-id: 01mb84n8hvff1tnazdk7a61j0y
x-afakt-label: RFC-0032
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T08:09:00Z"
  x-afakt-contributors:
    - role: generated
      harness: codex
      model: openai:gpt-6.3-astra
      at: "2027-01-01T08:09:00Z"
tags: [design-system, web-ui, deployment]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Apple clients for running and supervising a factory

## Summary

An operator starts an agent on a Mac, closes the window, and leaves. The agent needs a decision. The operator reads the question on an iPhone, opens the evidence on an iPad and answers once. Back at the Mac, the same conversation shows what the agent did next.

This RFC proposes three parts of that experience.

1. **One installation on the Mac.** A SwiftUI app shows the server's web UI in a WebKit view (`WKWebView`). The operator can also run a worker and a server. Each runs as a separate job under the macOS service manager, `launchd`.
2. **One native SwiftUI app for iPhone and iPad.** The phone helps the operator decide what needs attention. The iPad keeps a decision and its evidence side by side. Both are clients.
3. **One design system.** The apps share the meaning of an alarm, an action, and its result with the web UI. Each device gets its own layout.

This is a proposal for the clients. Workload policy and approval rights stay the same.

## What runs on this Mac?

During setup, the operator chooses a server to connect to or starts one here. They can offer the Mac as a worker in either case. Settings show the server's name and the local services separately. Switching the window to another server leaves the worker enrolled with its original server.

| What the operator wants | What runs after the app quits |
| --- | --- |
| Visit another factory | Neither service |
| Lend this Mac to another factory | The worker and its active workloads |
| Run a server with workers elsewhere | The server |
| Run a factory on this Mac | The server, the worker, and its active workloads |

Both server choices use [embedded mode](../../engineering/architecture/07-deployment-view.md#embedded-mode). In that mode, one process runs SQLite, Temporal, and NATS. Setup guides the operator through [worker enrollment](../0023-spiffe-identities/joining.md) even on the same Mac. Regardless of location, the server schedules work through the same API for local and remote workers.

### What belongs in the app

The menu bar shows local and remote status separately.

Does the factory need attention? Can this Mac take work? Show when the server last heard from this worker. A running local process alone can't answer the second question. When the server is unreachable, keep local diagnostics available and mark the last report as old.

Settings show which jobs the operator enabled and whether macOS permits them to run. Keep Quit, stop taking new work, and stop a service separate. Before a stop, show which work it affects or say when the list is unavailable.

A future capacity control could reserve memory for the operator or pause new work on battery power. That needs worker support.

The [web UI](../../engineering/architecture/web-ui/index.md) provides the product screens. Open the selected server's web address so it serves the matching React files and answers requests at the same origin.

Let a person keep a conversation in one window and a factory overview in another. Keep the account and environment visible in each.

Keep native service controls outside the web view. A server page can't run local commands or read local files.

Links select records. The first web experiences remain read-only where their designs say so. For example, the app mustn't turn the command shown in [Workers](../../product/experiences/workers.md) into a way to run arbitrary text on the Mac.

### Who starts and stops a service

Sign the app and its helpers with Developer ID, enable the hardened runtime, and submit the bundle for notarization. Use [SMAppService](https://developer.apple.com/documentation/servicemanagement/smappservice) to register each enabled service as a per-user LaunchAgent. The executable can live in the app bundle while its lifetime belongs to the login session. Show a pending or denied registration separately from a failed start.

Closing the app leaves the services alone. Logging out ends the user session. A machine that must serve before login needs a different design for service identity and access to Keychain. A sleeping laptop can't promise continuous service either.

When a worker restarts, the [supervision design](../../engineering/architecture/workloads/supervision.md) calls for the new worker to adopt surviving supervisors. The Mac trial with a separate process session used a test program. Whether a VM keeps running through a service restart and an app update remains open. An update must account for jobs still using the old release before replacing it.

## Can the services use separate sandboxes?

Yes. Apple [documents the combinations](https://developer.apple.com/forums/thread/802443) for a job registered through `SMAppService`. Give the server and worker separate signing identities and set the App Sandbox entitlement separately on each executable.

| App | Jobs it can register |
| --- | --- |
| Sandboxed | Only sandboxed jobs |
| Outside App Sandbox | Either kind, chosen separately for each job |

This makes a sandboxed app with two separately sandboxed services a candidate. If only the server can run sandboxed, a directly distributed app outside App Sandbox could still register that server and a worker outside App Sandbox. Direct distribution leaves the choice open. The [Mac App Store](https://developer.apple.com/documentation/security/app-sandbox) requires App Sandbox.

A job launched by `launchd` differs from a [child process](https://developer.apple.com/forums/thread/678819). A worker that starts a supervisor passes its sandbox restrictions to that child. Starting a new process session changes its lifetime but doesn't remove those restrictions. The supervisor that creates the VM also needs Apple's [virtualization entitlement](https://developer.apple.com/documentation/virtualization/adding-the-virtualization-entitlement-to-your-project). That entitlement alone says nothing about access to a disk image or a socket.

| Process | Access the design must account for |
| --- | --- |
| App | The selected server, native sign-in and local service controls |
| Server | Listeners, local clients, persistent database and event files, artifacts, and keys |
| Worker | Enrollment key, server connection, verified image cache, workload folders, and supervisor startup |
| Supervisor and proxy | VM disks, guest transport, control sockets, handover, and the network connections each needs |

Separate containers raise a question for the command line too. How can both clients connect to the service without sharing the server's private files? A long container path can exceed [Go's 103-byte socket limit on macOS](../../../../../constraints/macos-unix-socket-path.yaml). The choice of locations and access rights is open.

### The boundary with the guest

Under [RFC-0019](../0019-workload-trust-boundary/index.md), the supervisor and proxy sit on the trusted side of the boundary with a hostile guest. Test each [entry point](../0019-workload-trust-boundary/attack-surface.md) with requests from the guest that would exceed a resource limit or use a credential on the wrong connection.

[Earlier Mac experiments](../../engineering/architecture/workloads/macos-vmm.md) asked how to limit a proxy after a takeover. They found that a custom profile couldn't run inside App Sandbox. That result matters only for a design that combines the two. Containing a proxy after takeover is outside the threat model. How little access to the operator's Mac does each service need? A sandbox around a worker doesn't check guest requests or separate the workloads that share it.

## Where does a local factory keep telemetry?

A person installs afakt on one Mac with no other services. When a launch fails, they should be able to follow the request from the server to the worker, see the relevant logs and tell whether the machine was short of memory. That needs a local store for traces, logs, and metrics. It doesn't require three stores or a separate dashboard.

Follow the [observability design](../../engineering/architecture/observability/index.md#storage). The server collects telemetry and checks who may read it. The apps query the server. Audit records and fault reports go directly to the database. A Mac that only contributes a worker uses its server's telemetry path and doesn't need a local stack.

### Licenses for the Mac download

| Choice | Consequence for afakt |
| --- | --- |
| Send telemetry to an operator's existing Loki, Mimir, and Tempo installation | Hosted mode already allows this. The operator supplies the stack. It doesn't meet the goal of a self-contained installation. |
| Link those stores into the server | The [architecture constraints](../../engineering/architecture/02-constraints.md) rule out linking code under the GNU Affero General Public License (AGPL). |
| Put their executables in the Mac download | Even if each program has its own process and the installer never runs it, including its binary in the download counts as distribution. The [current decision](../../engineering/architecture/observability/index.md#whats-settled) also rules out bringing those stores along. |
| Include a local store with a license that permits the intended distribution | Keep the choice common to embedded servers on every platform. Check the exact artifacts, dependencies, licenses, and notices before release. |

The upstream licenses for [Loki](https://github.com/grafana/loki/blob/main/LICENSE), [Mimir](https://github.com/grafana/mimir/blob/main/LICENSE) and [Tempo](https://github.com/grafana/tempo/blob/main/LICENSE) are AGPL version 3. Section 5 exempts the other independent works in an `aggregate`, but process boundaries alone can't establish whether the programs qualify. Redistributing binaries would still require preserving notices and meeting the corresponding source obligations in sections 4 to 6. Section 13 also covers offering source to remote users of a modified version. Review the actual release before changing policy.

### Could one download contain independent programs?

Consider a direct download of `afakt.app` with three signed executables under `Contents/Helpers`. Each project describes a mode that runs in one process ([Loki](https://grafana.com/docs/loki/latest/setup/install/local/), [Mimir](https://grafana.com/docs/mimir/latest/get-started/about-grafana-mimir-architecture/), and [Tempo](https://grafana.com/docs/tempo/latest/reference-tempo-architecture/deployment-modes/)). This doesn't establish that a specific release runs on Apple silicon with local storage.

The strongest case for independence would use unmodified stores that people can run on their own. Give them ordinary configuration files and separate data directories. Exchange telemetry and queries through published network protocols. Could an operator point the same server at an external installation without rebuilding afakt? Could another client use the stores without afakt? A private plug-in, shared internal data structures, or a dependency on changes to the stores would call that independence into question. The package layout alone can't settle the legal question.

For a release under the AGPL, review the following before distributing a copy.

| Question | Evidence to keep with the release |
| --- | --- |
| What did the recipient get? | Exact versions and checksums, the license texts, copyright notices, and a record of changes. Check that the download terms preserve recipients' rights under section 10. |
| Where can people get the source? | Under section 6(d), put clear links next to the binary download to the matching Corresponding Source at no extra charge. Include required build and installation scripts. Keep that source available even if upstream removes a release. A link to the latest branch won't do. |
| Who can use a modified store remotely? | If afakt modifies a store, check who interacts with that version over the network and how to offer those users its source under section 13. A local listener alone doesn't settle this if afakt forwards queries from other devices. |

[Apple's signature](https://developer.apple.com/library/archive/technotes/tn2206/_index.html) covers nested code. Replacing a helper can invalidate the enclosing app's signature. An external endpoint would let the operator run another build without changing the signed app. Section 6 ties its extra requirement for installation information to a transaction that transfers possession and use of a user product. Downloading software onto an existing Mac doesn't transfer the Mac. Supplying a computer with afakt on it could trigger that requirement. Review the actual transaction before drawing conclusions about signing keys.

This analysis concerns direct distribution. The [Mac App Store rules](https://developer.apple.com/app-store/review/guidelines/#hardware-compatibility) add restrictions on background processes and updates. A separate installer still distributes the binaries. For the current design, leave those three stores with the operator.

### What fits on a Mac?

The existing proposal pairs [VictoriaLogs](https://github.com/VictoriaMetrics/VictoriaLogs/blob/master/LICENSE) for logs and spans with [VictoriaMetrics](https://github.com/VictoriaMetrics/VictoriaMetrics/blob/master/LICENSE) for metrics. Both projects publish Apache 2.0 licenses. Can the first reconstruct a trace by ID and preserve parent and child spans for the queries afakt needs? If it can't, [VictoriaTraces](https://github.com/VictoriaMetrics/VictoriaTraces/blob/master/LICENSE) is another Apache 2.0 candidate with the cost of a third process.

Count the store's memory and disk use before offering capacity to the worker. The proposed retention periods are 14 days for logs and spans and 90 days for metrics, subject to a disk limit. Show when the store delays writes or drops data. A gap in observations must never look like a period without faults.

If the server starts the stores as children, they inherit its sandbox. Include their files, listeners, and restart behavior in the service decision. The choice of store, its resource budget, and its packaging remain open.

## Supervision away from the Mac

### Decisions on the phone

Start with the [inbox](../../design/patterns/inbox-and-triage.mdx). For each item, say what has stopped, who can act and what waiting costs. Open the affected record, the evidence, and the question together. Let the operator answer in the same agent conversation they left on the Mac.

Follow the [notification rules](../../design/patterns/notifications.mdx). Only a new alarm at the level `now` interrupts. Keep private details off the lock screen. Dismissing a notice removes it from the device. Acknowledging records awareness. Shelving holds back further notices for a time. None approves an action or fixes the cause.

A decision opens in the app. Sign in, fetch the current request and show the exact scope before confirmation. If another person already answered, show that result. If the connection fails after submission, look up the receipt before offering another attempt. A stale copy never licenses an offline approval.

### Alarms during an outage

[Alarm delivery](../../engineering/architecture/alarms/delivery.md#requirements-for-the-ios-app) has to work even if the server fails. The watchdog or observer needs a connection to a sender outside the failed service. Whoever controls escalation during the outage must receive the operator's answer.

[Apple Push Notification service](https://developer.apple.com/documentation/usernotifications/viewing-the-status-of-push-notifications-using-metrics-and-apns) can delay or discard a notification. Acceptance by Apple, arrival at a phone and an operator's answer are three different events. Keep the existing escalation path until the sender can tell which answer stops it. Opening a notice alone can't stop a call.

Receiving a push doesn't give the phone a route back to a private server. Show the outage. Leave the choice of private connectivity and the operator of the push service open.

### Review on the larger screen

Use the [display levels](../../design/foundations/display-levels.mdx) to decide what to keep visible. For example, select a worker in a list, inspect its last report beside it and open the evidence for a failed check in a third column. In a narrow window, stack those views. Back returns to the same worker and scroll position. A keyboard and a pointer should offer the same actions as a tap.

## Shared design and contracts

Start with the [objects and experiences](../../product/experiences/index.md). Keep one identity for each record across links, notifications, and windows. A client returning from sleep fetches current state and preserves the selection. Apply the freshness rule of the experience. [Server](../../product/experiences/server.md) refreshes every 30 seconds while visible. Workers refreshes on return without a timer.

Generate Swift values for light and dark appearances from the [token sources](../../design/foundations/tokens.mdx). Use native controls for navigation, text entry, and ordinary buttons. Build SwiftUI versions of the state chip, alarm badge, evidence card, approval request, and command receipt as the experiences need them. Let type scale with the device. Keep the symbol and word that distinguish alarm levels without color.

### Common examples

Check what a screen reader announces and what actions remain available in each case.

- The selected worker's report goes stale.
- The operator acknowledges an alarm while its cause persists.
- The operator requests a stop while the workload still runs.

### Sign-in

Native clients need the [sign-in flow for native apps](../0022-passkeys-and-oauth/index.md) with an authorization code and Proof Key for Code Exchange (PKCE). Generate Swift API types from the published contract. The server checks authority for every action. A native sign-in doesn't open extra web routes.

## Alternatives and open decisions

- **A browser alone** already serves remote readers. Operators still need the command line for installation, local recovery, and service management.
- [`Tauri`](https://v2.tauri.app/) would share a desktop shell with Windows and Linux. [On Mac it uses WebKit](https://v2.tauri.app/reference/webview-versions/). For Apple clients alone, SwiftUI lets the shell share native components with the iPhone and iPad without adding Rust.
- **SwiftUI for every Mac screen** gives tables, inspectors, menus, and keyboard commands a common native selection. Maintaining a second version of every screen would add work. Start with the screens that need the Mac itself. Revisit individual screens when a web view gets in the operator's way.

The [language constraint](../../engineering/architecture/02-constraints.md) says every afakt process uses Go. Adopting this proposal would need an explicit exception for Swift clients. The server, worker, and workload programs stay in Go.

Before building the clients, decide which service combinations to try and what must keep running through an update or logout. Setup and recovery still need an experience design.
