---
type: RFC Page
title: Messages to a run
description: Open question about messages to a run over the Agent Client Protocol, with the proposed send command and the abilities of each harness.
x-afakt-id: 01mb7stka8eshas9etrdv6np2k
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T04:58:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T04:58:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli]
sidebar: {label: Messages to a run, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Messages to a run

**Open.** Is a run over the Agent Client Protocol (ACP) by default, so that it can take messages?

## Print mode and ACP

afakt can run a harness in either way:

- **Print mode** (`Headless`): the harness gets one prompt, and afakt reads what it prints. The run can't take any further input.
- **[ACP](https://agentclientprotocol.com/):** afakt stays connected to the harness. After a turn, it can give it another prompt. During a turn, it can cancel it.

An approved ruling already has every harness run over ACP by default, and afakt keeps support for print mode. `main` has no ACP code yet.

**ACP alone doesn't let a run take a message.** The architecture pages give messages to conversations: [a task takes none](../../engineering/architecture/agents/spec/later-launches.md#messages), and [a conversation takes them](../../engineering/architecture/agents/execution.md#more-work-for-an-agent). Should a running task take them too?

## Proposed `send`

```sh
af agent send agent_01mb7f0000e008000000000000 -p "Run the unit tests before you edit more."
```

- **`send`** stores the message, and the harness gets it as its **next turn**, once the current one has ended. It doesn't add text to a turn that's under way.
- **`send --interrupt`** **cancels the current turn,** and the message is the next turn. Files that the cancelled turn had half changed don't change back.
- **End of the run.** The run ends when a turn ends and no message waits (proposed). The server refuses a message to a run that has ended, or to one in print mode.
- **Sender.** The server records it, and a message from an agent never counts as a person's approval.

## Harness abilities

| Harness | Over ACP | Next turn | Cancel a turn |
| --- | --- | --- | --- |
| Claude Code | Through the adapter `claude-agent-acp` | Part of ACP | Part of ACP |
| Codex | Through the adapter `codex-acp` | Part of ACP | Part of ACP |
| `agy` | Built in, as `agy acp` | Part of ACP | Part of ACP |

In print mode, none of the three takes a message. Older versions of all three have [run over ACP in trials](../../engineering/architecture/agents/spec/rendering.md#evidence-and-what-the-first-build-accepts). The protocol itself defines [a further prompt and a cancel](https://agentclientprotocol.com/protocol/prompt-turn), but no trial that this RFC cites has run either one with any of the three. Each harness needs such a trial before `send` works with it.

## Measurements

In one spike, file checks passed in 43 of 45 runs with every harness on ACP, and in 30 of 45 with every harness in print mode. ACP took about 116 to 172 MiB more memory for Claude Code, and 70 to 75 MiB more for Codex. Codex's turns without work came from the prompt, which a later spike fixed.

## Recommendation

**ACP by default, and a running task takes `send`.** This changes the [tasks page](../../engineering/architecture/agents/tasks-and-conversations.md), which says that tasks don't take messages and gives them no route for any, [agent execution](../../engineering/architecture/agents/execution.md#more-work-for-an-agent), and [later launches](../../engineering/architecture/agents/spec/later-launches.md).

ACP has a price, with or without `send`. It needs more memory. A restart of the server also [interrupts the running turn](../../engineering/architecture/agents/execution.md#a-lost-session-owner), while a run in print mode goes on. A task then continues in a new launch, and [`wait`](wait-and-events.md#the-end-of-a-run) follows it.

Suppose that tasks don't take messages. To change a run's instructions, a session then has to stop it and start a new one, and this RFC drops `send` while the task pages keep their present text.
