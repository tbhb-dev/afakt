---
type: RFC Page
title: Product boundaries and ownership
description: Matrix of the six provisional afakt products, current evidence on main versus proposed behavior, and concrete boundary examples.
x-afakt-id: 01mba0ye6tfdhagc4w4sejqjxw
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-02T01:43:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Products, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Product boundaries and ownership

## Continuous development lifecycle

![Foundry sets delivery policy and releases changes. Knowledge records needs and requirements. Workflows runs durable steps, approvals, and retries. Agents code and review. Sandboxes run builds and checks. Operations tracks service health and error budgets. User feedback and defects inform planning.](./lifecycle.diagram.svg)

## Product matrix

All six product names are provisional.

| Product | User | Responsibility | Standalone use | Required product dependencies | Optional for this product |
| --- | --- | --- | --- | --- | --- |
| **Foundry** | Delivery teams | Projects, products, work items, plans, pulls, reviews, merges, releases, forge sync, and building afakt | Runs as the integrated software factory | **Knowledge**, **Operations**, **Agents**, **Sandboxes**, and **Workflows** | None |
| **Knowledge** | Engineers, writers, and agents | Knowledge base schemas, relation checks, queries, export, indexing, and search | Check, query, export, index, and search a repository knowledge base alone | None | **Foundry** (requirement links), **Operations** (fault catalogs), **Workflows** or **Sandboxes** (re-indexing) |
| **Operations** | Operators and responders | Fault correlation, recovery runs, alarm rules, escalation, watchdogs, and internal Service Level Objectives (SLOs) | Collect fault reports, track budgets, and page responders for any service | None for core correlation, alarms, and objectives | **Workflows** (durable recovery), **Agents** (remediation), **Foundry** (deployment holds), **Knowledge** (catalog docs) |
| **Agents** | Developers and delivery loops | Agent tasks, conversations, launches, Agent Client Protocol (ACP) sessions, model routing, and Model Context Protocol (MCP) mediation | Run interactive or headless agents with an execution provider, model profiles, and MCP grants | One execution provider (**Sandboxes** first, leaving room for hosted agents, cloud sandboxes, and kernel-sandboxed host runs) | **Workflows** (launch loops), **Knowledge** (context), **Operations** (fault telemetry), **Foundry** (caller) |
| **Sandboxes** | Developers, CI, and Agents | Generic workloads, instances, workspaces, microVMs, host workers, supervision, egress rules, and credential brokering | Run any isolated workload, build, or script in a microVM via command-line tool or API | None | **Workflows** (lifecycle), **Agents** (first consumer), **Foundry** (verify or push runs), **Operations** (fault reports) |
| **Workflows** | Teams and products | Reusable workflow engine, definitions, durable state, timers, retries, and workflow workers | Run durable multi-step automations and approval flows without Foundry policy | None | **Foundry**, **Agents**, **Sandboxes**, **Operations**, and **Knowledge** as workflow authors |

## Evidence on main versus proposed behavior

On `main`, the [RFC 0018](../0018-module-layout/index.md) migration remains unfinished. Fifteen folders sit under `internal/modules/`: `afaktdistrib`, `agents`, `audit`, `faults`, `forge`, `github`, `identity`, `knowledge`, `models`, `projects`, `secrets`, `watchdog`, `web`, `workflows`, and `workloads`. Legacy packages (`internal/domain`, `internal/app`, `internal/adapter`, `internal/bootstrap`, and `internal/workflow`) still run beside `-next` binaries.

- **Foundry:** `projects`, `forge`, and `github` hold initial records and webhook intake on `main`. Work items, plans, reviews, and delivery loops exist only in [architecture drafts](../../engineering/architecture/work-management/index.md).
- **Knowledge:** `internal/modules/knowledge` checks, queries, and exports a checkout through `af-next kb`. Indexing and search remain proposed inside Knowledge without selecting an embedding host here.
- **Operations:** `internal/modules/faults` defines failure-mode types and `Report`/`Reporter`, and `watchdog` restarts a hung server locally. Correlation, an `alarms` module, response runs, and the internal OpenSLO-based [service-levels model](../../engineering/architecture/service-levels/index.md) remain proposed. Draft health designs don't become rulings here.
- **Agents and Sandboxes:** `workloads`, `models`, and `agents` have `-next` packages on `main`, while legacy Mac workers still poll Temporal for `AgentLauncher`. Full [agent-workload separation](../../engineering/architecture/agents/index.md), the [MCP gateway](../../engineering/architecture/mcp-gateway/index.md), and non-sandbox providers remain proposed.
- **Workflows:** `internal/modules/workflows` holds only `doc.go` on `main`. A reusable engine independent of Foundry remains proposed.

## Data ownership and boundary examples

Each product controls its database tables, records, and policy decisions. One concrete example clarifies each ambiguous boundary:

- **Foundry versus Workflows.** Foundry sets delivery rules and work records, while Workflows runs durable steps, timers, and replay. When CI fails a pull request three times, Workflows runs the retries and waits on signals, while Foundry decides that a third failure opens a human question.
- **Workflow workers versus sandbox workers.** A worker for workflows polls queues for control-plane steps, while a sandbox worker (`afakt-worker`) manages host compute, image caches, and microVM supervisors (`afakt-workload`). Instead of a sandbox worker polling Temporal for agent runs as legacy code does today, a workflow worker runs the launch workflow and reserves compute over Sandboxes' worker API.
- **Agents versus Sandboxes.** Agents manages tasks, launches, model rights, and tool grants, while Sandboxes manages workloads, workspaces, microVMs, and brokered credentials without knowing about agents. When a harness calls `llm.afakt.internal`, Sandboxes proves only the workload and boot over the proxy-server connection, while Agents maps that boot to the launch for model permission checks.
- **Remote sandboxes versus hosted agents.** Remote sandbox services run generic commands on external compute, whereas hosted agent services run the agent loop itself, and provider capabilities differ. A hosted cloud agent uses an Agents provider adapter directly without Sandboxes, while a remote cloud sandbox provides workload lifecycle operations without local hypervisors.
- **MCP gateway setup versus runtime calls.** Within Agents, setup (server registration, accepted tool catalogs, and grants) remains separate from runtime calls (argument checks, credential injection, and auditing), leaving gateway internals to their own design. An operator accepts a forge server's tool catalog once during setup, while the call path checks repository arguments on each call.
- **Operations versus shared declarations.** Following existing rulings, `faults` remains a full module of its own rather than returning to `internal/platform`, while `watchdog` placement remains undecided. Each product declares failure modes and alarm rules in public packages, and Operations runs correlation, recovery, alarms, and error budgets. Sandboxes declares and reports a short-memory mode, while Operations correlates three guest failures on one host into one root cause and one alarm.
- **Operations versus Foundry.** Operations manages objectives, budgets, and incidents, while Foundry controls merge and release gates. When a service uses up its error budget, Operations opens a problem and marks the budget spent, while Foundry holds deployments without blocking merges.
- **Foundry versus Knowledge.** Knowledge manages repository files, schemas, rules, and search indexes, while Foundry manages mutable work state. A pull request edits a requirement that Knowledge checks, while Foundry links a work item criterion to that requirement's ID and records verification results.
- **Shared foundations.** Cross-cutting `identity`, `secrets`, and `audit` serve all products without becoming a seventh product. Worker join tokens remain in Sandboxes (`workloads`), while `af` sign-in tokens live in `identity`.
