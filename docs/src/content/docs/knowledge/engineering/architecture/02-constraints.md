---
description: The technical and organizational limits the design works within.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T06:17:29Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Constraints
type: Architecture Overview
sidebar: {order: 2}
---

# 2. Constraints

## Technical constraints

| Constraint | Background |
| --- | --- |
| Languages | The planned Apple clients use Swift. All other afakt programs use Go in the module `go.tbhb.dev/afakt` and build with cgo off, except programs that call native frameworks on macOS. |
| Linux guests on three hosts | Workload guests always run Linux. The VM providers are vz on macOS arm64, `cloud-hypervisor` on Linux amd64 for now, and the Host Compute Service on Windows amd64. afakt provides a guest kernel for the targets its CI can boot, and no others. |
| Privilege on worker hosts | Linux workers run without a root helper. Windows worker hosts install a small privileged VM service. |
| No network device in a guest | A guest has no Network Interface Card (NIC). Every byte leaves over the guest-proxy connection (until the proxy exists, the [guest-supervisor connection](../../terms/guest-supervisor-connection.md)). |
| Stock Go HTTP on the connections | The guest-proxy and supervisor-server connections use plain HTTP/2 streams from Go's standard library: no WebSocket and no extended CONNECT. Browsers and the command-line tool keep WebSockets to the server. |
| Temporal for all automation | Each stage is a Temporal workflow. Automation runs inside a workflow and nowhere else, and progress state stays in the workflow. |
| Database dialects | PostgreSQL in hosted mode and SQLite in embedded mode share one schema. Migrations move forward and never roll back. |
| No Affero General Public License (AGPL) code linked | afakt compiles in no AGPL code, so it embeds none of the Grafana stores. |
| Bazel builds and tests everything | Every check, from Go tests to lint to these pages, is a Bazel test target. See the [Bazel standard](../../../../../rules/engineering/bazel.yaml). |
| Layered packages | `domain`, `app`, `adapter`, `workflow` and `bootstrap` keep their dependency direction, which CI checks. See the [Go layout standard](../../../../../rules/engineering/go/layout.yaml). |

## Organizational constraints

| Constraint | Background |
| --- | --- |
| Public repository | The code and these pages are public under Apache-2.0. They leave out private hosts, accounts, and credentials. |
| Subscriptions first | Model access starts from subscription sign-ins, captured from each provider's own command-line tool. Provider API keys are a second source, billed per token, which need the operator's approval. |
| No ambient forge credential in a run | A run doesn't get an ambient forge credential or the workflow's authority to push. Its programs may use what the token of an explicit entry of [`credentials`](../../rfcs/0009-credential-brokering/rules.md#kinds-for-github) permits in GitHub's API. The push and the pull request of a build come from afakt's own workflows and workloads. |
| Every change reviewed | A change merges after an independent review and green CI, never before. |
| Every push to main is a release | Each push produces a signed development release. |

## Conventions

The pages follow the [repository standards](../../../../../rules/engineering/standards.yaml). Diagrams come from [workspace.dsl](workspace.dsl) and from D2. The [Terms index](/knowledge/terms/) defines the words these pages use.
