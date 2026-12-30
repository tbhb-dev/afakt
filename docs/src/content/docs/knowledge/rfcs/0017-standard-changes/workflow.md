---
type: RFC Page
title: The page and the workflow of a standard change
description: What the procedure page of a standard change holds, what its workflow does, how a version of the steps records both, and what can go wrong.
x-afakt-id: 01mb2nb69hfe78g6f01fzjyr9s
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:08:23Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Page and workflow, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The page and the workflow of a standard change

This page is a part of [standard changes](index.md).

## The page

A standard change has a page of the type `Procedure`, like any procedure. People read its text. It says what the change is for, who looks after it, and what to watch. Programs read a new block in the frontmatter:

```yaml
x-afakt-standard-change:
  name: change-runtime-setting
  revision: 1
  inputs:
    type: object
    additionalProperties: false
    required: [setting, value]
    properties:
      setting: {type: string}
      value: {type: string}
  target-kinds: [environment]
  limits:
    targets: 1
    per-day: 5
  steps:
    - action: set-runtime-setting
      target: "{target}"
      with: {setting: "{inputs.setting}", value: "{inputs.value}"}
      check: {run: setting-loaded, within: 5m}
      way-back: Undo
```

Its names and numbers are examples.

| Key | Meaning |
| --- | --- |
| `name` and `revision` | Which standard change this is, and which form of its workflow it needs |
| `inputs` | A JSON Schema for the values that somebody has to give |
| `target-kinds` | Which [kinds of targets](../../engineering/architecture/change-management/environments.md#targets) it's for |
| `limits` | The most targets for one change, and the most changes in a day |
| `steps` | For each step, its action, target, check, and way back |

As for [any attempt](../../engineering/architecture/change-management/permission.md#access-for-one-attempt), the access comes from the actions of the steps, and the block doesn't repeat it. afakt refuses an empty selection of targets, and one that means each target there is.

Since the checks of the docs refuse an unknown frontmatter key, the first build adds this one with a schema for it. CI then checks that the workflow that a page names exists, and that both have the same inputs.

## The workflow

Each standard change has a Temporal workflow of its own, in afakt's code. It declares the same name and revision as the page. While the change is preparing, the [change workflow](../../engineering/architecture/change-management/workflows/change/index.md) starts this workflow in place of an agent for `Prepare`. The workflow does this:

1. Finds the code of the page's revision. A server without that revision doesn't guess: the change waits, and says so.
2. Compares the inputs with the schema.
3. Reads the targets, and runs the checks that come before a start.
4. Applies the limits.
5. Writes one version of the steps, or says why it can't.

It can't permit anything or alter a target. For a simple case, its code is short.

Whoever asks for such a change gives the name of the standard change, the inputs, and the reason, and the targets if the inputs don't already say them. The steps, the access, and the facts for who decides come from the page and from programs.

**The pre-approval doesn't rest on the workflow's code alone.** The program that checks every version compares it with the block. A version with more targets than the limit, or with an action that the block doesn't have, doesn't count as one from the standard change, and needs a review. Editing a version by hand has the same effect.

## Versions

A version of the steps records the commit of the page and a digest of its block, along with the revision.

| The edit | A change that waits | A running attempt | Pre-approval |
| --- | --- | --- | --- |
| Only the page's text | Goes on | Goes on | Stays |
| The block or the revision, with nothing wider | It goes back to preparing | Finishes | Stays, once both directions have worked again |
| More access, more kinds of targets, more allowed inputs, or wider limits | It goes back to preparing | Finishes | Needs both directions and a new yes |

Until both directions have worked with the new block, its changes get a review.

## The factory changing itself

Some steps alter the server that runs them. A mistake there can break the means to repair it. So these rules apply:

- **The server checks a value before it loads it,** and refuses one that isn't valid.
- **It keeps the last value that worked.**
- **The way back is a step for a program.** It doesn't wait for the launch of an agent, because a bad value could stop each launch.
- **The rules in force before a change judge it.** A change can't lower the bar for itself.
- **A setting that the way back depends on can't be in a pre-approved standard change.**

For a file, the server first goes back to the value that it loaded before. The pull that corrects the file follows with its verdict, once agents can start again. The attempt isn't over before that.

## Faults

| Fault | What happens | What prevents it, or shows it |
| --- | --- | --- |
| The server doesn't have the revision that the page names | The change waits | The change shows the reason. CI compares page and code |
| The workflow writes steps that the block doesn't allow | They need a review | The check of the version compares it with the block |
| The workflow fails, or can't read a target | The change waits without a new version | As for an agent, after the third failure in a row, the operator gets a question |
| The inputs aren't valid, or a change goes over a limit | The workflow refuses to write a version | The change says which input or which limit |
| Somebody edits the block while a change waits | The change goes back to preparing | The digest in the version no longer fits |
| The head of the pull differs from the diff in the version | The step fails | A program compares them before the merge |
| A new value isn't valid | The step fails, and the old value stays | The server checks it before it loads it |
| A new value is valid, and breaks the server | The check fails, and the old value comes back | The health check after the step |
| The old value doesn't come back | The attempt is `Halfway` | The operator gets a question. The design of runtime settings has to give them a way to set a value by hand |
| The checks pass, and the change still causes an incident | The standard change loses its pre-approval | The incident links to the change |

## Draft records

These requirements come with this design:

- [The workflow of a standard change alters nothing](../../../../../requirements/server/work-service/standard-workflow-alters-nothing.yaml)
- [A wider standard change needs a new yes](../../../../../requirements/server/work-service/widened-standard-change.yaml)
- [A change to reviews, checks, limits, or loops needs the operator](../../../../../requirements/server/work-service/judging-change.yaml)
- [After a failed setting step, a program restores the value](../../../../../requirements/server/work-service/setting-restored.yaml)
- [A change from a loop needs the yes for the loop](../../../../../requirements/server/work-service/loop-change-needs-a-yes.yaml)

The other kinds of records don't change:

- **Needs:** there isn't a new one. The operator already needs agents that work unattended without risk, and questions only where they're the one to decide.
- **Constraints:** there isn't a new one, because the design doesn't depend on a new system outside afakt.
- **Systems:** the work service covers it.
- **Alarms:** there isn't a new one. A change that can't go on says why on its record, and a failed step goes back by itself.
