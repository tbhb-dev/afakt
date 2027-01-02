---
type: Architecture
title: Rights and promotion
description: Who may read, change, promote, and delete an artifact, what happens to it when its agent goes, and what afakt records.
x-afakt-id: 01mb1byvv3e2a9jw9mxtcr46ap
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T17:10:00Z"
tags: [afakt, artifacts, architecture]
sidebar: {order: 4}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/artifact-other-project.yaml
    - ../../../../../../requirements/server/artifact-after-agent.yaml
    - ../../../../../../requirements/server/artifact-agent-delete.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rights and promotion

An artifact belongs to the agent that created it. Other agents of the project can work on it, and somebody can promote it into the project. These points are decided, and the details on this page are a proposal.

## Who may do what

| | The agent that owns it | Another agent of the project | An agent of another project | A person |
| --- | --- | --- | --- | --- |
| Create | Yes | | | Yes |
| List, view, download | Yes | Yes | No. The answer is [`NotFound`](../../../../../../requirements/server/artifact-other-project.yaml) | Yes |
| Upload a version, edit the title | Yes | [By default](#rights-of-an-agent) | No | Yes |
| Delete | Yes, until its promotion | No | No | Yes |
| Restore an older version, promote | No | No | No | Yes |

- **The project is the border.** An agent of another project can't even learn that the artifact exists. A person can copy one over with `download` and `create`.
- **A promoted artifact belongs to no agent.** Its first maker then counts as another agent of the project.
- **A person is whoever may use the server's Unix socket today.** With a [sign-in](../web-ui/auth.md), it's a member of the project.
- **A program in the workload acts as the launch,** as for [every request from a workload](../agents/identity.md#attribution-of-a-request).

## Rights of an agent

The [agent profile](../agents/execution.md#the-agent-profile) gets two settings:

| Setting | Values | Default |
| --- | --- | --- |
| `artifacts.read` | `Project`, or `Own` | `Project` |
| `artifacts.write` | `Project`, `Own`, or `None` | `Project` |

- **They come from [the agent's profile](../agents/identity.md#rights-fixed-at-creation).** A task keeps the rights that it started with, and they can only shrink. A person can change the profile of a conversation, and its next launch gets the new rights. An agent can't widen its own.
- **`write: Project` is safe enough as a default.** An upload can't destroy anything, and each version says who made it. With `restore`, a person brings an older one back. With `Own`, a person would have to think of it for each agent that should correct a report.
- **afakt's own review profiles set `read: Own`.** A review would otherwise get the notes of the agent whose work it judges. A test for each of these profiles checks that a review can't list, view, or download that agent's artifacts.
- **`write: Own` fits an agent that reads a lot from the internet.** A hostile text could make it deface the pages of others.

**For an agent, an artifact of another one is input that nobody has checked.** It can contain text that tries to give the agent orders. `af artifact download` prints who made the version, and says that.

## Who made a version

Each version has its maker in `madeBy`, and [the server](../agents/identity.md#attribution-of-a-request) finds that out by itself:

| Maker | What's recorded |
| --- | --- |
| An agent | The IDs of the agent and its launch. The launch's record has the harness and the models |
| A task's named path | The same, and the name of the entry |
| A person | The local account, and later the signed-in person |

If somebody deletes that agent, the version stays, and its maker is an ID without a record. The view then says that somebody deleted that agent.

## Promotion

**A promotion changes the owner from the agent to the project.** The ID and the address don't change, and neither do the versions or the first maker. From then on, [the artifact lives without its agent](../../../../../../requirements/server/artifact-after-agent.yaml).

- **Only a person promotes,** at first. An agent can suggest it in its answer. Later, a rule of the project could allow it for some agents.
- **It covers the artifact, and not one version.** Agents with `write: Project` can still upload to it. Whoever wants a fixed state links to [the address of one version](serving.md#paths).
- **It can't be undone.** The way back would make the artifact depend on its agent again, and somebody may have deleted that one. If a promotion was a mistake, a person deletes the artifact.

### An artifact or a file in the repository

| | Promoted artifact | File in a repository |
| --- | --- | --- |
| For | People who read it, such as a report, a comparison, or a chart | The product itself, and whatever builds or tests it |
| Gets there | With one request of a person | With a pull, its checks, and a review |
| History | Versions 1, 2, 3 | Commits, together with the code of the same time |
| Can it run anything? | Only in a reader's browser, in a closed frame | Yes, on every computer that builds the repository |

**Bringing an artifact into a repository could be a second kind of promotion, later.** It would open a pull with the files of one version, in a folder that a person picks. Checks and a review then apply as for any other change. That needs the design for [pulls](../work-management/pulls.md) first. Until then, an agent downloads the artifact into its workspace, and its patch has the files.

## Deletion of an agent

An agent goes away when somebody deletes its [task or conversation](../agents/tasks-and-conversations.md). It takes its artifacts along, unless somebody promoted them. So that [nobody loses a report by accident](../../../../../../requirements/server/artifact-agent-delete.yaml), the request has to say it:

| Request to delete | What happens |
| --- | --- |
| The agent has no artifacts of its own | The deletion works as it does without this design |
| It has some, and the request doesn't mention them | `409 AgentHasArtifacts`. The answer has their number and their titles |
| `artifacts: Promote` | The project gets them, in the same transaction |
| `artifacts: Delete` | They go with the agent. Versions that other agents made of them go too |

The end of a launch or a workload doesn't matter here. A version that the agent added to somebody else's artifact stays there after the deletion.

## Deletion

- **It's final for everyone.** From then on, the viewer's question gets `410`, and the operations answer `NotFound`. The server closes the sessions of open pages.
- **The files stay for [7 days](storage.md#removing-unused-files),** for the backup, and in case of a mistake. In that time, an operator can still get them from the store by their digests. The database keeps the list of files for as long.
- **`--purge` removes them at once.** Only a person has it.
- **Whoever has the page open can read it** until they close it.

## Audit records

By [the rules for the audit log](../audit/actions.md#what-gets-in-and-what-doesnt), these actions get a record:

| Action | When | Kind | Holds |
| --- | --- | --- | --- |
| `artifacts.publish` | A new version, also from a task's path or a `restore` | `change` | Artifact, version, base, number of files, bytes, and the digest of the list of files |
| `artifacts.edit` | Somebody changes the title | `change` | Artifact |
| `artifacts.read` | An agent or a person downloads files, or [a session](serving.md#signing-in) for the page starts | `hand-over` | Artifact, version, and `via` |
| `artifacts.promote` | A person promotes one | `change` | Artifact, and the agent that owned it |
| `artifacts.delete` | An artifact goes, also with its agent | `change` | Artifact, the number of its versions, the digest of the newest list of files, and whether its files go at once |

- **A title never gets in,** because an agent wrote it.
- **A session has one record,** and not one for each file that the browser loads.
- **`artifacts.delete` is a `change`,** like the deletion of a [task or conversation](../audit/actions.md#life-of-a-workload), because it destroys the trace of somebody's work.
- **`list` and `view` have none,** like every ordinary read. They show titles and names, but no content.

## Events

`dev.afakt.artifact.changed` goes out for each new version, title, and owner, and `dev.afakt.artifact.deleted` at the end. As [every event](../events/envelope.md#the-data), they have only the ID and the revision. Their first readers are the lists in the web UI.
