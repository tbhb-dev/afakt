---
type: RFC Page
title: Changes on approval
description: Which knowledge base pages to update for the Apple clients and which decisions need more evidence.
x-afakt-id: 01mb85skdmfnrak7dr2s5pjzmw
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T08:28:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [design-system, web-ui, deployment]
sidebar: {label: Changes, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Changes on approval

The operator approved [RFC-0032](index.md) on 2027-01-01. These tables list the changes to make in the knowledge base. Mark the clients as planned until a release includes them. The [trials](findings.md) describe what worked with sample programs.

## Architecture

| Page | Says today | Says then |
| --- | --- | --- |
| [Constraints](../../engineering/architecture/02-constraints.md) | Every afakt process uses Go | Allow Swift for the Apple clients. Keep the Go constraint for the server, worker, and workload programs. |
| [Context and scope](../../engineering/architecture/03-context-and-scope.md) | Lists operators and callers | Add the Mac app and the native iPhone and iPad client. Show how the operator connects to the server and controls services on this Mac. |
| [Deployment](../../engineering/architecture/07-deployment-view.md) | A local worker joins a server like any other worker | Keep enrollment. Add the Mac installation choices, separate jobs for the login session, and consent for work after Quit. Describe the App Store constraints alongside direct distribution. |
| [Releases and updates](../../engineering/architecture/07-deployment-view.md#releases-and-updates) | Workers follow a desired version | Leave standalone installs to `afaktup`. Update the signed bundle as a unit and flag version differences. |
| [Secret stores](../../engineering/architecture/secrets/stores.md) | The server uses the login keychain | Cover a locked keychain and access to installed sign-in tools from the login job. |
| [Trust boundaries](../../engineering/security/threat-model/04-trust-boundaries.md) | Describes the boundary with the guest | Keep the proxy trusted under [RFC-0019](../0019-workload-trust-boundary/index.md) and use its profile as a last line of defense. |
| [Web UI](../../engineering/architecture/web-ui/index.md) | A browser loads the app from the server | Until afakt supports sign-in, use the browser for work that requires it. Then show signed-in work in the Mac web view too. Design the web session separately. Require a fresh passkey for each approval. |
| [Virtual machines on macOS](../../engineering/architecture/workloads/macos-vmm.md) | The proxy profile fails inside App Sandbox | Explain why the direct download keeps the worker outside App Sandbox. Link the [helper trial](findings.md) and describe the store client without local jobs. |
| [Observability](../../engineering/architecture/observability/index.md#choices-that-are-open) | Proposes VictoriaMetrics and VictoriaLogs together | Record the preference for VictoriaMetrics in embedded mode and link the [detector queries](../../engineering/architecture/observability/embedded-trials.md#embedded-metrics). Keep the choice of span storage separate. |
| [Alarm delivery](../../engineering/architecture/alarms/delivery.md) | Proposes an iOS app for alarms and approvals | Link to the phone experience in this charter. Continue to escalate by text and phone until a trial covers delivery and answers during an outage. |

## Design and product

| Page | Says today | Says then |
| --- | --- | --- |
| [Experiences](../../product/experiences/index.md) | Each experience describes a web screen | Reuse the same objects and actions. Require an experience and an RFC with a [runnable mockup](../../processes/knowledge-management/web-ui-mockups.md) before building each new screen. Start with Mac setup and recovery, phone triage, and review on iPad. |
| [Tokens](../../design/foundations/tokens.mdx) | Describes the CSS and JavaScript forms | Name Swift as a planned output from the same sources. Keep rules for behavior separate from values. |
| [Notifications](../../design/patterns/notifications.mdx) | Distinguishes dismissing a notice from acknowledging an alarm | Apply the same meanings to native notifications. Keep private details off a locked screen and open decisions in the app. |

## Limits of approval

Choosing a [telemetry store](../../engineering/architecture/observability/index.md#choices-that-are-open) needs more evidence. Approval leaves the license policy in place. It doesn't replace the sign-in design in [RFC-0022](../0022-passkeys-and-oauth/index.md) or the enrollment rules in [RFC-0023](../0023-spiffe-identities/index.md).

Leave the installation manual, release jobs, and app code alone. Signing a release and submitting an app for review come later.
