---
type: RFC
title: Apple clients for running and supervising a factory
description: A Mac can run a factory or lend it capacity. An operator can answer a question on a phone and inspect the evidence beside the work on an iPad.
x-afakt-id: 01mb84n8hvff1tnazdk7a61j0y
x-afakt-label: RFC-0032
x-afakt-rfc-status: approved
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

The operator approved this charter on 2027-01-01. It covers three parts of that experience.

1. **One installation on the Mac.** A SwiftUI app shows the server's web UI in a WebKit view (`WKWebView`). The operator can also run a worker and a server. Each runs as a separate job under the macOS service manager, `launchd`.
2. **One native SwiftUI app for iPhone and iPad.** The phone helps the operator decide what needs attention. The iPad keeps a decision and its evidence side by side. Both are clients.
3. **One design system.** The apps share the meaning of an alarm, an action, and its result with the web UI. Each device gets its own layout.

Start with one operator and a personal Mac. Workload policy and approval rights stay the same. See [the Mac helper trial](findings.md) for the evidence and [changes on approval](changes.md) for the knowledge base updates.

## What runs on this Mac?

In the direct download, the operator chooses a server to connect to or starts one here. They can offer the Mac as a worker in either case. Settings show the server's name and the local services separately. Switching the window to another server leaves the worker enrolled with its original server.

| What the operator wants | What runs after Quit with consent |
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

For direct distribution, sign the app and its helpers with Developer ID, enable the hardened runtime, and submit the bundle for notarization. Use [SMAppService](https://developer.apple.com/documentation/servicemanagement/smappservice) to register each enabled service as a per-user LaunchAgent. Put the executable in the app bundle. The service runs in the login session. Show a pending or denied registration separately from a failed start.

Ask before starting work at login or keeping it running after Quit. Explain how to turn each choice off. Logging out ends the user session. A machine that must serve before login needs a different design for service identity and access to Keychain. A sleeping laptop can't promise continuous service either.

When a worker restarts, the [supervision design](../../engineering/architecture/workloads/supervision.md) calls for the new worker to adopt surviving supervisors. The Mac trial with a separate process session used a test program. Whether a VM keeps running through a service restart and an app update remains open. An update must account for jobs still using the old release before replacing it.

### Who updates the installation

Leave standalone installations with [`afaktup`](../../engineering/architecture/07-deployment-view.md#releases-and-updates). Detect an existing service before registering another. The direct download replaces the whole signed app after the operator accounts for running jobs. Neither `afaktup` nor the worker's version check may rewrite a bundled executable. Show a version mismatch when the server requests a different worker release. Only the store updates a store installation.

### Keep the store open as a choice

Use the [App Review Guidelines](https://developer.apple.com/app-store/review/guidelines/) as constraints from the start. A personal build can test these choices without a store submission.

Plan a sandboxed Mac App Store client for an existing server. Give it native windows for the inbox and its evidence (4.2). Keep its data in its container. Leave out local jobs, installers, and guest downloads (2.4.5 and 2.5.2).

Adding a worker to that build would require an approved way to confine the proxy inside App Sandbox. Test the file and process restrictions below before proposing it. App Review would also need to assess the guest images and harnesses the worker downloads.

Before submission, check the full rules again. Give App Review a working example with synthetic data. Include what leaves the device for model providers, what the app keeps, and how the operator controls it.

## Can the services use separate sandboxes?

Apple [documents the combinations](https://developer.apple.com/forums/thread/802443) for a job registered through `SMAppService`. Each job can have its own App Sandbox entitlement.

| App | Jobs it can register |
| --- | --- |
| Sandboxed | Only sandboxed jobs |
| Outside App Sandbox | Either kind, chosen separately for each job |

For the direct download, keep the app, server, worker, and supervisor outside App Sandbox. Give the supervisor and workload proxy separate custom profiles, with stricter limits for the proxy. See [the helper trial](findings.md) for the virtualization entitlement.

A job launched by `launchd` differs from a [child process](https://developer.apple.com/forums/thread/678819). Each worker passes its sandbox restrictions to the supervisor it starts, even if that supervisor starts a new process session to keep running when the worker stops. Creating a VM also requires Apple's [virtualization entitlement](https://developer.apple.com/documentation/virtualization/adding-the-virtualization-entitlement-to-your-project). Disk and socket access need separate checks.

| Process | Access the design must account for |
| --- | --- |
| App | The selected server, native sign-in and local service controls |
| Server | Listeners, local clients, persistent database and event files, artifacts, the login keychain, and installed sign-in tools |
| Worker | Enrollment key, server connection, verified image cache, workload folders, and supervisor startup |
| Supervisor and proxy | VM disks, guest transport, control sockets, handover, and the network connections each needs |

The server runs the installed `codex` and `agy` tools to [renew sign-ins](../../engineering/architecture/secrets/providers.md). Test whether the login job can find them and access the [keychain](../../engineering/architecture/secrets/stores.md) with the operator's consent. The helper trial covered neither. A locked keychain needs a recovery path. The store client leaves renewal to its server.

### The boundary with the guest

Under [RFC-0019](../0019-workload-trust-boundary/index.md), the supervisor and proxy sit on the trusted side of the boundary with a hostile guest. Test each [entry point](../0019-workload-trust-boundary/attack-surface.md) with requests from the guest that would exceed a resource limit or use a credential on the wrong connection.

RFC-0019 accepts the risk of a proxy compromise. It still keeps a last line of defense. The [proxy profile](../../../../../requirements/supervisor/confined-reader.yaml) must prevent the proxy from opening the operator's files or another workload's files and from starting programs.

The worker would pass App Sandbox to the supervisor and on to the proxy. [Mac experiments](../../engineering/architecture/workloads/macos-vmm.md) found that `sandbox_init` fails inside App Sandbox. App Sandbox alone permits too much. That rules out a sandboxed worker with the current design. At the [confinement step](../0019-workload-trust-boundary/steps.md#the-steps), refuse to start the VM if the custom profile fails to apply.

## A factory on one Mac

Even a personal installation needs local logs, traces, and metrics. **VictoriaMetrics is the preferred candidate for [embedded metrics](../../engineering/architecture/observability/embedded-trials.md#embedded-metrics).** The Mac trial also favors VictoriaLogs for logs and recent spans. The [choice of stores](../../engineering/architecture/observability/index.md#choices-that-are-open) depends on how well the collector handles crashes and retries. A Mac that only lends capacity uses its server's stores. Under the [current policy](../../engineering/architecture/observability/index.md#whats-settled), leave Loki, Mimir, and Tempo to the operator. Don't link or bundle them.

## Supervision away from the Mac

### Decisions on the phone

Start with the [inbox](../../design/patterns/inbox-and-triage.mdx). For each item, say what has stopped, who can act and what waiting costs. Open the affected record, the evidence, and the question together. Let the operator answer in the same agent conversation they left on the Mac.

Follow the [notification rules](../../design/patterns/notifications.mdx). Only a new alarm at the level `now` interrupts. Keep private details off the lock screen. Dismissing a notice removes it from the device. Acknowledging records awareness. Shelving holds back further notices for a time. None approves an action or fixes the cause.

### Approval on any device

Show the request and its scope in the app.

For [each approval](../0022-passkeys-and-oauth/sessions.md#approvals), open the server's page in the system browser. Require a fresh passkey response to a single-use challenge bound to the session, action, object, and revision. Neither a notification nor an API token can approve.

Fetch the request again if its revision changed. If another person already answered, show that result.

If the connection fails after submission, look up the receipt before offering another attempt. A stale copy never licenses an offline approval.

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

Native clients need the [sign-in flow for native apps](../0022-passkeys-and-oauth/index.md) with an authorization code and Proof Key for Code Exchange (PKCE). Use `ASWebAuthenticationSession` at the server's web address. Send the access token as `Authorization: Bearer` only to its [REST API address](../0022-passkeys-and-oauth/addresses.md). Keep it out of web pages and local command sockets.

Until afakt supports sign-in, the Mac web view shows only pages the server lets anyone read. Open any work that requires sign-in in the system browser. Once sign-in works, the web view also shows signed-in work on local and remote servers. How the web view gets its own [web session](../0022-passkeys-and-oauth/sessions.md) needs a separate design. Never copy cookies or the page's key into WebKit.

On [`afakt.localhost`](../0022-passkeys-and-oauth/enrolling.md#your-own-computer), sign-in waits for [step five](../0022-passkeys-and-oauth/steps.md). Until then, show which actions need sign-in and leave them unavailable. Once local sign-in works, the Mac web view also shows signed-in work on that server.

## Alternatives and open decisions

- **A browser alone** already serves remote readers. Operators still need the command line for installation, local recovery, and service management.
- [`Tauri`](https://v2.tauri.app/) would share a desktop shell with Windows and Linux. [On Mac it uses WebKit](https://v2.tauri.app/reference/webview-versions/). For Apple clients alone, SwiftUI lets the shell share native components with the iPhone and iPad without adding Rust.
- **SwiftUI for every Mac screen** gives tables, inspectors, menus, and keyboard commands a common native selection. Maintaining a second version of every screen would add work. Start with the screens that need the Mac itself. Revisit individual screens when a web view gets in the operator's way.

The [language constraint](../../engineering/architecture/02-constraints.md) says every afakt process uses Go. This charter calls for an exception for Swift clients. The server, worker, and workload programs stay in Go.

Before building the clients, decide which service combinations to try and what must keep running through an update or logout. Start with the experience for setup and recovery. Before building each new native screen, follow the [mockup process](../../processes/knowledge-management/web-ui-mockups.md). Describe the experience and review a runnable mockup in an RFC.
