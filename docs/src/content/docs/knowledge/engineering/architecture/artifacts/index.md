---
type: Index
title: Artifact architecture
description: How agents publish pages and files that people open in a browser, and how these can outlast their agent.
status: draft
updated: "2026-12-29"
tags: [afakt, artifacts, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Artifact architecture

An agent has written a report as a web page. Today, that page is only a file in a workload. When the workload ends, nobody can read it anymore. An **artifact** is such a page, or any other set of files, that an agent publishes at a lasting address. The agent can publish again, and then the address shows the new version. Other agents can go on with it too. When a person promotes the artifact into the project, it no longer needs its agent.

**These pages are a proposal, and nobody has built any of this.** The operator has decided these points:

- **Any agent can use artifacts,** whatever its harness. It gets most of the operations from afakt's own server for the Model Context Protocol (MCP).
- **The files have one store.** It's a folder of the server, or a service that speaks S3. The database has everything about them.
- **An artifact belongs to the agent that created it.** Other agents can work on it, and somebody can promote it into the project.
- **The server sends the files itself,** from an address apart from the web UI and the API. No credential for this is ever in a workload.

| Page | Covers |
| --- | --- |
| [Artifacts and versions](model.md) | The parts and versions of an artifact, two writers at once, limits, and how long afakt keeps each part |
| [Storage](storage.md) | The folder and the S3 store, the order of writes, crashes, the removal of unused files, backups, and a move to another store |
| [Publishing](publishing.md) | How files get from a workload to the server, each operation once, how an agent learns about it, and files that a task names |
| [Rights and promotion](access.md) | Who may read, change, promote, and delete, what happens when an agent goes, and the audit records |
| [Serving](serving.md) | The address, how a person signs in there, what a page may do, and what a host needs |

## The whole in five minutes

![An agent in a workload writes files. A command in the workload sends them to afakt-server, or the server collects the paths that the task names. There, a check of the rights, the limits, and the base version comes first. Then the files go into the artifact store, which is a folder or S3, and the version into the database. The artifact listener reads both. It sends the person's browser a viewer page with the files in a closed frame, at an address with the artifact's ID.](./path.d2)

An example with two agents:

1. An agent on Codex writes `report/index.html`. A chart and a CSV file are beside it. The command `af artifact create report --title "Slow tests"` gives it an ID and an address.
2. In a browser, the person opens the address and sees version 1.
3. The next day, an agent on Claude Code gets the address in its prompt. It downloads version 1 and corrects a table. Then it uploads the folder with `--base 1`, and within 5 seconds the open page shows version 2.
4. When the work is over, the person [promotes](access.md#promotion) the artifact. Then they delete both agents, and the address still works.

The main choices:

- **A version never changes.** It's a list of files, with one entry file. Everyone who opens version 1 sees the same thing.
- **The files go first, and then the version.** A crash can leave files without a version, and never a version without its files.
- **A command moves the content, and tools do the rest.** Text that goes through a tool costs the agent tokens, and a command can also send an image.
- **Each artifact has a host name of its own.** Its page is in a frame without cookies, stored data, or files from the network, and with [three known gaps](serving.md#gaps-that-stay). The agent may have read something hostile, so afakt treats each page as a stranger's.
- **The harnesses are the same as before.** The command and the tools belong to afakt, and don't alter a vendor's program.

## Compared with other parts

| Part | Difference |
| --- | --- |
| [Workspace](../workspaces/index.md) | The files that an agent works on. An artifact is a copy of some of them, and a later change in the workspace doesn't alter it |
| [Patch](../workspaces/contents.md#changes-that-come-out) | Code that should go into a repository, through review. An artifact never goes there [by itself](access.md#an-artifact-or-a-file-in-the-repository) |
| Answer of an agent | Text or data that a caller reads. For a report, it can contain the artifact's address |
| [Preview](../workloads/network-ingress.md#previews) | A web server in a workload, which ends with the workload. An artifact doesn't need one, because it's only files |
| [Release artifact](../../../terms/release-artifact.md) | A file of a release of a product, with evidence for its origin. It has nothing to do with these artifacts, and [the terms](model.md#words) keep the two apart |

## In the web UI

The design of the screens comes later. They need this from the API:

| For | From the API |
| --- | --- |
| A list in the project, and one on each agent | [`list`](publishing.md#operations), with the title, the kind, the newest version, the owner, and the times |
| One artifact with its versions | `view`, which says who made each version, and from which earlier one |
| Opening it | A [one-time code](serving.md#signing-in) for the artifact's address |
| Promote, delete, and bring back an older version | `promote`, `delete`, and `restore` |
| A list that changes by itself | The [event](access.md#events) `dev.afakt.artifact.changed` |

An artifact's page never opens inside the web UI, only in a tab of its own.

## Order of the builds

Each row is one pull request, and the aim is at most 400 added lines with tests. Nobody has measured that. The first one may be larger, because a smaller one wouldn't be of use to anyone.

| # | Pull request | Waits for |
| --- | --- | --- |
| 1 | The tables, the folder store with its [contract tests](storage.md#one-interface), and `afakt artifact create`, `list`, `view`, and `download` for a person, over the server's Unix socket. **It's useful by itself:** somebody who takes a report out of a workload can keep it there, and find it again by its ID | Nothing |
| 2 | `upload` with `--base`, `edit`, and `delete` | 1 |
| 3 | The artifact listener with the viewer, and `afakt artifact open`. From here on, a person reads a page in the browser, on the same computer. A [trial in Safari](serving.md#trials-in-browsers) comes first | 1, and [the port from launchd](serving.md#a-port-that-nobody-else-had) |
| 4 | The removal of unused files, the check for missing ones, and the limits for a whole project | 2 |
| 5 | `af artifact` in a workload, with the agent as the owner and the rights from its profile | 2, and an API that knows the [launch behind a request](../agents/identity.md#who-is-calling) |
| 6 | Promotion, `restore`, and the question about artifacts when somebody deletes an agent | 5, and the deletion of agents |
| 7 | `collect` in the spec of a workload, and `artifacts` in the spec of a task | 5, and the way of [the patch](../workspaces/index.md#order-of-the-pull-requests) to the server |
| 8 | The [tools](publishing.md#operations) | 5, and afakt's MCP server |
| 9 | The S3 store, with the same contract tests against a real one | 4 |
| 10 | The move from one store to the other | 9 |
| 11 | The lists in the web UI, and the sign-in on a host through it | 3 and 6, and [the web UI's sign-in](../web-ui/auth.md) |
| 12 | A tool that [reads the files through the guest](publishing.md#ways-for-the-content), for agents without commands | 7 and 8 |

Each row also brings its audit records and events, once afakt has a log and a stream for them.

## Changes to other designs

These pages describe artifacts only. After an approval, each of the following gets a change of its own:

| Design | What changes |
| --- | --- |
| [Events](../events/envelope.md#the-catalog) | The types `dev.afakt.artifact.changed` and `dev.afakt.artifact.deleted` |
| [Audit](../audit/actions.md#by-area) | The [actions for artifacts](access.md#audit-records), all in the class API Activity |
| [Secrets](../secrets/types.md#types) | The type `s3-access-key`, with the server itself as its user |
| [Workspaces](../workspaces/index.md) | `/output`, its archive, and their faults go away for agents (proposed) |
| [Agent execution](../agents/execution.md#the-runs-folders) | [The run's folders](../agents/execution.md#the-runs-folders) lose `/output` and declared drafts. The request to delete an agent says what becomes of its artifacts. The [agent profile](../agents/execution.md#the-agent-profile) gets the [two rights](access.md#rights-of-an-agent), and afakt's review profiles set `read: own` |
| [Agent spec](../agents/spec/fields.md) | `artifacts` in the spec of a task, and in the result. [Rendering](../agents/spec/rendering.md#instructions) adds one sentence to the instructions |
| [Workload spec](../workloads/spec/index.md) | The neutral field [`collect`](publishing.md#files-that-a-task-names), and in the [VM control API](../workloads/vm-control-api.md#files-and-repository-operations) the use of `fs.list` and `fs.read` for it at the end of a workload |
| [Project management](../project-management/index.md#parts-of-a-project) | A row for artifacts among the parts of a project |
| [Network ingress](../workloads/network-ingress.md) | Previews and artifacts share the way to pass a one-time code. A preview page counts as a stranger for an artifact, and the other way round |
| [Internal names](../workloads/network-egress.md#internal-names) | `api.afakt.internal` also takes uploads, with their size limit |
| [Web UI](../web-ui/index.md) | The lists, the route for one-time codes, and artifact hosts under `form-action` in the page's policy |
| [Sources of truth](../08-crosscutting-concepts.md#sources-of-truth) | Artifacts leave the row of the JetStream object store, and get a row of their own |
| [Building blocks](../05-building-block-view.md#server-components-level-2) and [deployment](../07-deployment-view.md) | The artifact listener and store, the wildcard name, and the store in the backup |
| [Server on Kubernetes](../../../rfcs/0004-server-on-kubernetes/index.md) | An S3 store in the chart, because the pod's own disk ends with the pod |
| [Release management](../release-management/index.md) | The word [release artifact](../../../terms/release-artifact.md) at the first mention on each page |
| [Threat model](../../security/threats/index.md) | A threat for a page that attacks its reader, and a control for its frame |

Drafts that would go with `/output`: [drafts in the result](../../../../../../requirements/server/drafts-in-result.yaml) and [invalid draft](../../../../../../requirements/server/invalid-draft.yaml).

## Not in this design

| Later | What it would need |
| --- | --- |
| Comments | A person's name at each comment, a place in the page that's still right in a new version, and a way to give an agent more work |
| Sharing with people outside | [Shares](../workloads/network-ingress.md#sharing) as for previews, a public address, and a domain of its own |
| Live data in a page | [Capabilities](serving.md#later-capabilities) that a person allows for each artifact, and calls that the viewer makes |
| Editing together | Changes smaller than a version, and a way to merge them |
| Templates | A place for them in the project, and a parameter at `create` |

## Draft records

These records belong to this design, and all have the status `draft`.

**Requirements** of the [server](../../../../../../systems/server.yaml):

- [A version only with all its files](../../../../../../requirements/server/artifact-version-whole.yaml)
- [A version never changes](../../../../../../requirements/server/artifact-version-unchanged.yaml)
- [No publish over a newer version](../../../../../../requirements/server/artifact-newer-version.yaml)
- [No version over the limit](../../../../../../requirements/server/artifact-over-limit.yaml)
- [Files that a version still has](../../../../../../requirements/server/artifact-files-in-use.yaml)
- [Files that a task names](../../../../../../requirements/server/artifact-from-task.yaml)
- [Agents of another project](../../../../../../requirements/server/artifact-other-project.yaml)
- [A promoted artifact outlasts its agent](../../../../../../requirements/server/artifact-after-agent.yaml)
- [No silent loss with an agent](../../../../../../requirements/server/artifact-agent-delete.yaml)
- [Who may open the page](../../../../../../requirements/server/artifact-only-allowed-readers.yaml)
- [A page without a network](../../../../../../requirements/server/artifact-page-no-network.yaml)
- [A page without access to afakt](../../../../../../requirements/server/artifact-page-no-access.yaml)

**Constraints:** [the browser's policy doesn't limit where a page navigates](../../../../../../constraints/csp-page-navigation.yaml), and [a page in a sandbox can't use cookies](../../../../../../constraints/sandboxed-page-cookies.yaml). They shape [the frame](serving.md#the-viewer-and-its-frame). [S3 can't change two objects at once](../../../../../../constraints/s3-one-key-at-a-time.yaml), nor an object together with the database. That shapes [the order of writes](storage.md#publishing-a-version).

**Needs:** none. Artifacts serve the needs to [see what's going on](../../../../../../needs/see-whats-going-on.yaml), and for [agents to have what they need](../../../../../../needs/agents-have-what-they-need.yaml).

**Systems:** none. Storing and serving are parts of the [server](../../../../../../systems/server.yaml), and the commands belong to `af` and `afakt`.

**Faults,** as rows until the code exists. The step of the build that adds the code adds the page:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| The artifact store doesn't answer, or refuses the server's key | Work blocked | Server | Retry, and then fail with `store-unavailable`. The artifact is as before, and the files are still in the workload | 2 | 3 | 6 |
| The artifact store is full, or the server's disk is | Work blocked | Server | Fail with `store-full`, and publish nothing | 2 | 2 | 4 |
| A version's file is missing in the store, or has another digest | Work lost | Server | Fail for this file, and never send the wrong bytes. The other files still open | 3 | 1 | 3 |
| The settings lead to another store than the database knows | Can't start | Server | Fail at the start, with both names | 2 | 1 | 2 |
| Something ends a publish partway | Not cleaned up | Server | None at first. The daily run removes the files without a version | 1 | 3 | 3 |
| A path that the task names is missing or too large | Work lost | Server | Fail the launch if the task needs it, and collect the other paths | 2 | 3 | 6 |
| Another program has the listener's port | Can't start | Server | Fail at the start, as for [its other port](../../faults/server-port-taken.md) | 2 | 1 | 2 |

**Alarms,** with the fields of [alarm definitions](../alarms/definitions.md), as a proposal:

| Alarm | `level` | `faults` | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| The artifact store doesn't work | `today` | The store doesn't answer, the store is full | `15m` | `2h` | 3 | Check the store's address and key, free some room | A write and a read of a test file have worked | `artifact-store-down` |
| An artifact lacks files | `today` | A file is missing or has another digest | 0 | `4h` | 1 | Copy the file from a backup, by its digest | The next check finds every file | `artifact-files-missing` |

For every other fault, somebody sees the error at once, and doesn't need an alarm too.

## Open questions

Each has a recommendation, and the pages describe that one.

1. **Which address do artifacts have?** Recommendation: [a name for each artifact](serving.md#the-address), with the page in a closed frame.
2. **May a click in a page lead to another site?** Recommendation: yes, in a new tab. Reports need links to their sources. A hostile page could use that one click to send out what it contains, but [two gaps](serving.md#gaps-that-stay) work without a click anyway.
3. **May agents of a project change each other's artifacts by default?** Recommendation: [yes](access.md#rights-of-an-agent). Every earlier version stays, and a profile can forbid it.
4. **What happens to artifacts that nobody promoted, when somebody deletes their agent?** Recommendation: [the request has to say it](access.md#deletion-of-an-agent), and without an answer the deletion fails.
5. **Does `/output` go away for agents?** Recommendation: yes, with [named paths](publishing.md#files-that-a-task-names) in its place.
6. **Are libraries from other sites allowed in a page?** Recommendation: [no](serving.md#libraries). They come along as files.
7. **Does the browser show an HTML page of an agent that can't send anything out itself?** Recommendation: [no, only text and images](serving.md#artifacts-of-an-agent-that-cant-send-anything-out), because the gaps would be its way out. A person can still download the page, and the operator can allow HTML for a profile. This starts with the network filter. Until then, the page shows for every agent.
