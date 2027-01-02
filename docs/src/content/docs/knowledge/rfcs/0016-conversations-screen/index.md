---
type: Web UI RFC
title: The conversations screen
description: One screen where a person talks with an agent and follows the work that comes out of it.
x-afakt-id: 01mb2damr0e0rtc2v9j1s3kjq1
x-afakt-label: RFC-0016
x-afakt-web-ui-rfc-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T02:50:00Z"
tags: [web-ui, sessions]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The conversations screen

## Summary

A person says here what they want, and stays while agents work on it. The chat is in the middle. Beside it are the list of conversations and everything that belongs to the open one. Right above the composer is [what needs the person](#what-needs-the-person). The [mockups](mockups.mdx) show each state. The [first version](#first-version) is only the list and the chat.

## Problem

A person who works with agents has to move between places. They ask in one and read the result in another, and a question waits somewhere else. Long work makes this worse, because it goes on for days and starts other work. afakt has no place yet where a person can say what they want and then follow it to the end.

## Proposal

### A conversation

- **It doesn't need a project.** A person can start one to ask something, or to plan a project that doesn't exist yet. Its workload, LLM profile, and secrets then come from the server's default project.
- **Any conversation can coordinate.** There's no special kind for it. A conversation can start tasks and other conversations, and gets a message when they end.
- **A conversation that coordinates doesn't write code.** Code for a pull goes through a work item or a build. The rights of the conversation's agent profile enforce this, not only its prompt.
- **It sleeps when nothing happens.** The next message wakes it, whether a person, another conversation, or an event sent it.

### Parts of the screen

Each part has one job:

| Part | Shows | On a phone |
| --- | --- | --- |
| List | The conversations that a person started, with those that need them first. It collapses | A page of its own |
| Tabs | Large views of the open conversation. Chat always comes first | Tabs |
| Chat | The messages, with a small card for each record that the agent made or changed | The page |
| Composer | The message to send, the agent profile, and the project. It names who gets the message | Without the profile and the project |
| [Attention line](#what-needs-the-person) | The most urgent thing that needs the person, right above the composer | One row, with a long title cut |
| Switcher | Whose chat or log fills the middle. That's this conversation or something that it started | A row that scrolls |
| Linked | The questions, requests, work items, builds, and artifacts of the conversation. Each opens in place, with a way back | A sheet |

- **A question shows up in the chat, in Linked, and in the attention line.** It's one record, and one answer counts everywhere.
- **A task shows its log and has no composer.** It takes no messages.
- **Messages from afakt are one quiet line,** such as `Got 3 updates from afakt`. It opens on a click. A person's own messages stand out from them.
- **A message sent during a reply waits until the reply ends.** The screen says so. Stop ends the reply at once, and then the agent gets what waits.
- **What loads shows a skeleton,** and a reply in progress shows a small spinner. Neither claims a result, and both stay still for people who prefer less motion.
- **The screen marks an interrupted reply.** afakt doesn't send the message to the agent again.

### What needs the person

In daily use, a person stays in one chat. There, a question scrolls away with the messages, and what's past its limit shows on the [Work tab](#the-work-of-a-conversation). To fix both, one line has a fixed place right above the composer, outside the messages. Control rooms keep the most urgent notices in one place that nobody has to scroll to, as the [factory summary](../../design/patterns/entry-and-return.mdx#factory-summary) does for alarms. See it in the [mockups](mockups.mdx#the-attention-line).

- **It shows the most urgent thing that needs the person,** in any conversation, with the title of the record and the time that's left. `Open` shows the record beside the chat, or in a sheet on a phone. A second button, such as `1 more`, opens the whole list in the same place.
- **A conversation counts only when the person may answer its questions.** That holds for the line and for each count. The person who runs the server can read every conversation, but doesn't see other people's questions there.
- **The line and its panel name the conversation that a question comes from,** unless that's the open one. An agent writes the title of a record, so afakt's own words have to say where it comes from. On a phone, the line has no room for the name, and the panel has it.
- **The order is [by deadline, then age](../../design/patterns/inbox-and-triage.mdx).** What has no deadline comes after what has one.
- **What's past its limit gets a quieter part,** such as `1 item past its limit`, when the person doesn't have to decide it. This part counts the items of the open conversation and opens its Work tab, without ever taking the place of something that needs the person.
- **Only settling removes an entry.** Someone answers or withdraws the record, or finishes it. Nobody can dismiss it, and reading isn't settling.
- **No line means that nothing waits.** When afakt can't read what waits, the line says that, and each count shows a question mark instead of a number.
- **Updates don't disturb.** Focus never moves on its own, and new entries don't reorder a list that's open. Screen readers hear each new entry once, at polite priority.
- **Each chat has it,** also while the middle shows a task's log or another conversation from the switcher, and above the first message of a new one. On the Work tab, it's left out, because the top of that tab says the same.

Counts show the rest. None shows a zero.

| Where | Counts |
| --- | --- |
| `Conversations`, the button for the list, even on a phone or with the list out of sight | The other conversations that need the person |
| The label of the Work tab | Its items that need the person |
| `Conversations` in afakt's navigation, and the title of the browser's tab | Each conversation that needs the person, the open one included. Every screen shows it |

A question from a conversation that another one started counts for the one that the person started.

In the chat, the question also stays at its place in the story, and Linked has it too. Because the line isn't an [alarm](../../design/patterns/alarms.mdx), it has a gray background, an icon, and nothing that blinks or looks like an alarm. Alarms look and sound as their pattern says. A new alarm of the level `now` still [interrupts](../../design/patterns/notifications.mdx), as it did before. The line doesn't interrupt anybody. Somebody who's away gets nothing more from this RFC, because the inbox and the alarms cover that.

### The work of a conversation

Tabs are for large views, and the mockup has one of them. It shows [the work of the conversation](mockups.mdx#work), and answers three questions without a click: what's held up, who has to act, and how much time is left.

- **The goal is at the top,** with the number of its criteria that hold.
- **Then it says whether anything is wrong.** One sentence counts the items that need the person and those past their limit. When there are none, it says so.
- **The stages come next, with their counts.** They're the [states of a work item](../../engineering/architecture/work-management/workflows/work-item/index.md#states), and a click shows only the items in one of them. An item in `Checking` counts under Writing, and one in `CheckingPlan` under Planning. An item with a question stays in its stage.
- **Each open item has a row with its [leading wait](../../engineering/architecture/work-management/waiting.md).** A bar shows the wait so far as a share of its limit, because limits differ. The limit is the same line in every row. A bar ends at the edge, so the time beside it gives the real amount.
- **What waits for another item is right below it,** without a bar. That shows what the item holds up.
- **Rows that need the person come first,** and then those that have used the most of their limit.
- **An item that waits for nothing still gets a row.** Nobody notices such a stall otherwise, because no question or check is open.
- **A person sees only the items that they may read,** also among those that wait for another one. Titles are plain text, because a stranger can write one.

The form follows the practice for control rooms. Related bars share one scale and one line for the limit, so a bar that crosses it stands out before anybody reads a number. [Normal work is gray](../../design/foundations/principles.mdx), and what needs attention has a mark and words and not only a color. Counts before rows is the [rule for a screen of this level](../../design/foundations/display-levels.mdx). The age of open work shows a problem while somebody can still act. No row shows a usual time worked out from the past, because the [rules for targets](../../design/data/visualization/ranges-and-targets.mdx) forbid it.

It covers one conversation. The overview of everything that afakt does is a separate design. A whiteboard could be another tab.

## First version

A person can start a conversation and send messages. They see the reply arrive and can stop it. After a reload or a restart of the server, the chat is complete. After a pause, the next message continues with the same history and files.

It comes without tabs, a switcher, a Linked panel, or the attention line, because they'd have nothing to show.

The list already puts conversations that need the person first. Before there are questions, that can only mean a conversation whose agent has ended a reply that nobody has opened yet. Storing what a person has opened is new to this design, so see the [decisions to make](#decisions-to-make).

These parts have to exist first, in this order:

1. **Workloads that the server starts and ends.** The first build run needs the same.
2. **An empty workspace,** for a conversation without a repository.
3. **The conversation in the database,** with the API's routes to create, list, read, send, and stop. Its transcript goes into the JetStream streams that all sessions share, as the [design of sessions](../../engineering/architecture/agents/execution.md#sessions-and-agent-start) says.
4. **The owner of the agent's session in the server.** It speaks the Agent Client Protocol (ACP) with the agent, and stores each update before a viewer gets it. In trials with Claude Code and Codex, another process took over as the owner without a gap in the transcript. Nobody has restarted the whole server in such a trial.
5. **Files that stay when a workload is idle.** The next launch needs the workspace, and the home folder with the agent's own session files. In a trial, Claude Code went on with its session in a new virtual machine that got both from a saved disk. Codex, `agy`, and afakt's own workloads still need such a trial.
6. **A [sign-in for the browser](../0022-passkeys-and-oauth/index.md).** The web UI can't change anything today, and sending a message is a change.
7. **The screen.**

Each later step adds one part to the screen:

| Step | Adds to afakt | Adds to the screen |
| --- | --- | --- |
| Tasks and conversations that a conversation starts | Tools in afakt's Model Context Protocol (MCP) server, and an inbox for each conversation | The switcher |
| Records | Links between a conversation and what it made | Cards, the Linked panel, and the attention line with its counts |
| Events and schedules | Subscriptions that wake a conversation | The quiet line for updates |
| Large views | A view of the work that belongs to a conversation | Tabs, the count on the Work tab, and the line's part for what's past its limit |

## Decisions to make

| Question | Proposal |
| --- | --- |
| What does the list contain? | Only conversations that a person started. The others are in the switcher of the one that started them |
| What does the list sort by? | Needs you, then Working, then Idle. The newest comes first in each group |
| How does the first version know that nobody has opened a reply? | The server stores, with each conversation, the last reply that its creator opened. Only the creator reads and writes that. Otherwise the person who runs the server would mark another person's reply as opened by looking at it. A phone and a desktop then agree. Once there are questions, an unopened reply no longer counts as needing the person |
| What happens to a message sent during a reply? | It waits for the end of the turn. ACP has no standard way yet to pass a message into a running turn |
| Can a person write to a conversation that another one started? | Yes. The composer names it, so nobody writes to the wrong one |
| How does an agent know that a message comes from the operator? | The server records the sender, and the screen shows it. The agent itself only gets text, which can imitate a sender. So the rights of its profile limit what a false message can do |
| Who can read a conversation without a project? | Its creator and the person who runs the server. Nobody else gets its events or the files of its workload, although that runs in the default project |
| Who can give it a project later? | The same people, and never an agent. From then on, the project's members can read everything, also what came before. The screen says so before the person confirms. The workload changes projects with its next launch |
| Which secrets can a conversation use without a project? | Those of the default project that its profile allows. So that project should contain only what the models need |
| Which profile does a new conversation get? | The one that the person used last |

**Still open:** which conversations may send each other messages. The step that lets a conversation start others decides it.

## Parts that the design system lacks

The mockup draws plain stand-ins with its own style sheet. The design system gets them before the build:

- **A second panel on the left.** `AppShell` has one on each side. The list needs one of its own that collapses alone, and that becomes a page on a phone.
- **A composer for a running reply.** It keeps an unsent message for each conversation, and shows Stop beside Send.
- **Messages of an agent.** They need tool calls and a sender that isn't a person. A reply can still be arriving, and a message can wait.
- **A switcher** between chats and logs.
- **A card for a record** inside a message.
- **A bar for the share of a limit,** with the limit at the same place in each row. `RangeIndicator` has a fixed scale.
- **An attention line** above a composer. There's no `BannerSection` on `main`, and [`ActionNeeded`](../../design/components/feedback/action-needed/index.mdx) is a box with a heading for a page, too tall for one row.
- **A count on the label of a tab.** `Tabs` takes only the name. The other counts are a [`CountBadge`](../../design/components/status/count-badge/index.mdx).

## Requirements and faults

These drafts come with this RFC:

- [A conversation doesn't need a project](../../../../../requirements/server/conversation-without-project.yaml).
- [Only its creator and the person who runs the server read it](../../../../../requirements/server/conversation-without-project-readers.yaml).
- [The server records who sent a message](../../../../../requirements/server/message-sender-recorded.yaml).
- [A viewer never sees an update that isn't stored](../../../../../requirements/server/conversation-stored-before-shown.yaml).
- [A conversation hears how its work ended](../../../../../requirements/server/conversation-hears-the-end.yaml).
- [A question can't scroll out of sight](../../../../../requirements/server/conversation-attention.yaml).

Approved ones already cover [the order of messages](../../../../../requirements/server/messages-in-order.yaml) and [a transcript without gaps](../../../../../requirements/server/transcript-without-gaps.yaml). Another draft covers [an interrupted turn](../../../../../requirements/server/interrupted-turn.yaml).

A fault gets its page once there's code to handle it:

| Fault | Effect | What limits it |
| --- | --- | --- |
| Conversations keep waking each other | They use up the plan's limit, and other work waits | A limit on automated messages in a row |
| The agent can't load its old session | It goes on without its history, and the person doesn't notice | The screen says so before the next reply |
| A text pretends to come from the operator | The agent acts without permission | The recorded sender, and the rights of the profile |

## Not in the first version

- Passing a message into a running turn.
- Files and images in a message.
- Conversations that people share with each other.
