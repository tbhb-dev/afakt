---
type: Architecture
title: Incident workflow
description: How afakt takes one incident from its first signal to its end, with the states and moves of the workflow, later signals, steps, the handover to the operator, the end, activities, waits, faults, and records.
x-afakt-id: 01mb0eakq0e78830xz3ahsvj76
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Incident, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Incident workflow

This workflow takes one [incident](../incidents.md) from `open` to `closed`. A [responder](../response.md) picks one step after the other, and the server does it. Checks decide whether the product works again. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), as soon as an incident is there |
| ID | `incident/INCIDENT`, with the ID of the incident's record |
| Ends | With the incident `closed` or `dismissed`. Neither opens again |
| Starts | Agents for `respond`, `verify`, and `reproduce`, and a review of each containment. Everything else that it needs, it writes as a record, and [others start the work](index.md#who-starts-what) |

## States

![An incident starts in responding. A step for the server leads to acting, and an outage outside or a repair to waiting. If no agent can go on, the incident is handed over. A false alarm or a duplicate is dismissed. After a step, or once a wait is over, checking follows. If a check still fails, the next step is up to responding, or to the operator after the third step without an effect. Acting leads back to responding after a containment or a refusal, and to handed-over if the step needs the operator. From there, an answer leads to responding, and a step that the operator picks to acting. When every check passes, watching begins. If a check fails again, responding follows. After a day, the incident is closing, and it's closed when the conditions hold.](./incident.d2)

| State of the record | State | What happens |
| --- | --- | --- |
| `open` | `responding` | An agent for `respond` looks at the incident, and picks [the next step](#steps) |
| `open` | `acting` | The server does that step, or waits for the change or the withdrawal behind it. If the step would destroy logs, the server [saves them first](#evidence-before-a-step) |
| `open` | `waiting` | Nothing in the incident can help. An outage outside has to end, or a repair of the code has to be in use |
| `open` | `checking` | The [end condition](../incidents.md#end-condition) shows whether the step helped |
| `open` | `handed-over` | The operator has the incident, because agents can't go on or because they want to do it |
| `restored` | `watching` | The end condition holds. For a day, afakt watches whether that lasts, and [what's left](#after-the-product-works-again) gets its records |
| `restored` | `closing` | The day is over. A condition for the end may still be missing |

The checks go on in every state. The diagram shows each move only from the state where most of them start. The table also has the other states, the way back from `closing`, and what the operator can do at any time.

## Moves

“Starts `respond`” means a new agent the first time. After that, [the same one](index.md#agents) gets the work, as long as it may.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The incident is `open` | `responding` | Runs `ReadProblem`, and then starts `respond` with the workarounds |
| `responding` | The responder picks an action, a containment, a change, or a withdrawal | `acting` | Does it, or writes the record for it. Before anything that would destroy logs, runs [`SaveEvidence`](#evidence-before-a-step) |
| `responding` | Only the end of an outage outside or a repair of the code can help | `waiting` | Stores what it waits for. For a repair, it links to [the work item for it](#one-work-item-for-the-repair), or writes a `defect` |
| `responding`, `watching` | The responder says that it isn't an incident, and the [conditions for that](#not-an-incident) hold | `dismissed` | Runs `DismissIncident` |
| `responding`, `watching` | The responder says that it's the same as an earlier incident, and it meets the [conditions for a merge](#duplicate-incidents) | `dismissed` | Runs `MergeIncidents` |
| `responding` | The launch left nothing that afakt can use | `responding` | Counts a failed launch, and starts the next one with the timeline |
| `responding` | The responder has a question or gives up, a third launch in a row has failed, or [no agent can start](#when-no-agent-can-go-on) | `handed-over` | Runs `HandOver` with the reason |
| `acting` | The step is over | `checking` | Runs the checks |
| `acting` | The step only contained something, or it didn't happen, such as a change that somebody dropped | `responding` | Starts `respond` with the result or the reason |
| `acting`, `waiting` | What it waits for needs an answer from the operator | `handed-over` | Runs `HandOver` with the open question |
| `waiting` | The outage is over, or the release with the repair is in use | `checking` | Runs the checks |
| `waiting` | The incident gets worse, or somebody dropped the work item for the repair | `responding` | Starts `respond` with that |
| `checking` | A check still fails or has no result after [its time](#signals-and-waits) | `responding` | After a step, counts one without an effect. Starts `respond` with the results |
| `checking` | The same, but it's the third step without an effect, or the operator has the incident | `handed-over` | Runs `HandOver`, if the operator doesn't have it yet |
| `handed-over` | The operator picks a step | `acting` | The same as for a step by the responder, under the same rules |
| `handed-over` | The operator has answered what the step or the wait needed | `acting` or `waiting` | Goes on as before |
| `handed-over` | The operator answers the responder, or gives the incident back | `responding` | Starts `respond` with their words. All counts start again |
| `handed-over` | The incident gets worse, or there was no agent and now one can start. The operator hasn't taken over, and fewer than three launches in a row have failed | `responding` | Starts `respond` |
| `handed-over` | The incident gets worse after the third failed launch in a row | `handed-over` | Starts nothing. The operator gets [another message](#the-message-to-the-operator) |
| `responding`, `waiting`, `handed-over`, `checking` | The [end condition](#checks-for-the-end) holds | `watching` | Runs `SetRestored`. If [nobody knows the cause](#after-the-product-works-again), runs `AddCase` at once. Starts `respond` for the summary |
| `watching`, `closing` | A check fails again | `responding` | Runs `OpenAgain`, and starts `respond` with what's new |
| `watching`, `closing` | A check fails again, for the third time or while the operator has the incident | `handed-over` | Runs `OpenAgain`, and then `HandOver` if the operator doesn't have it yet |
| `watching` | The [time to watch](#after-the-product-works-again) is over | `closing` | Runs `AddCase` if no `defect` has an approval and there's no case yet. Works out what's missing |
| `closing` | The [conditions for closed](../incidents.md#conditions-for-closed) hold | `closed` | Runs `CloseIncident` |
| Any while the record is `open` | The operator takes over | `handed-over` | Starts nothing more. A step that's under way goes on to its end |
| Any | The operator [ends it](#ended-by-the-operator) with a reason, or merges it | `closed` or `dismissed` | Keeps the cleanup of its temporary steps. Cancels its agents and reviews, and waits until they have stopped |

**An incident gets worse** when its level goes up, or when a second place joins. Only these two count. Otherwise, an alarm that comes and goes would start launches without an end.

**A step always runs to its end,** even if the end condition holds in the meantime. Nobody leaves a change halfway.

**Sometimes a launch is too late.** The end condition holds before it's over, or the operator takes over. Its notes still count then. The server leaves out its step, which the operator sees as a recommendation.

## Signals

**Whoever has a signal calls `JoinOrOpen` in the work service.** In one transaction, it looks for an incident of the same product and place that isn't over. The signal joins that one. Without one, the same call opens an incident and sets its level and its time, together with [its hold](#the-hold-while-its-open). Alarms that arrive at the same moment still make one incident this way. For an alarm with `affects-users`, that's the transaction that stores the alarm.

A signal that joins adds its check to the end condition. The workflow gets a wake:

| State | What a new signal changes |
| --- | --- |
| `responding`, `acting`, `checking` | The next launch gets it. The one that runs doesn't change |
| `waiting`, `handed-over` | Nothing, unless the incident gets worse. After three failed launches in a row, only the operator hears about that |
| `watching`, `closing` | If its check fails, the incident is `open` again |
| `closed`, `dismissed` | Another incident opens, with a link to this one |

### Duplicate incidents

**Sometimes, two incidents turn out to be one.** An example is an outage of two environments for the same reason. Either the responder of the later one says so in its result, or the operator does. `MergeIncidents` then sets that one to `dismissed`, with a link to the earlier one.

A merge doesn't need the [conditions for dismissing](#not-an-incident), because the earlier incident takes over the failed checks and the temporary steps. These count instead:

1. Neither incident is over.
2. The later one has no step under way. A merge by the operator waits until that step has ended.
3. If the later one is one of the five cases, the operator has agreed.

**Everything moves in one transaction:** the signals, places, checks, holds, saved logs, temporary steps, open reviews, and work items. The earlier one also takes the higher level and the shorter time. Meanwhile, each environment stays on hold. The end condition then has the checks of both. If the earlier one was `restored` and a check that moved fails, it's `open` again.

Signals can also move the other way, to a new incident.

## Steps

**A responder picks one step, and the server does it** (proposed). Its launch ends with that step as part of the result. This way, two steps can't overlap, and the server compares each one with the rights that the agent got at its creation. It also works in the first build, where the answer of an agent is its result.

| Step | Who does it | It's over when |
| --- | --- | --- |
| An `action` from the definition of one of its alarms | The server, with `TakeAction` | The server has the result |
| A [containment](../../change-management/permission.md#containment) | The server, with `Contain`. Only at the targets of this incident | At once |
| A [change](../../change-management/changes.md) | The change's own workflow. This one only writes the record | The change is `done` or `dropped` |
| The [withdrawal](../../release-management/publishing.md#withdrawals) of a release | Release management. This one only writes the withdrawal | It's done at each destination |

- **An incident doesn't permit anything.** `TakeAction` compares the action with the approved definition at that moment. A change needs its verdict or its yes, [as always](../../change-management/permission.md#who-decides), and again after each edit.
- **The operator's steps take the same way.** Picking a step isn't the yes to a reserved change. That needs an answer to the question about the change.
- **After a step without an effect, the responder has to undo it, or say why it stays.** That [departs from the response page](#departures-from-the-response-page). `StoreResponse` refuses a result with neither. The undoing is a step too, but doesn't count as a try. Whatever stays is temporary until a change or a work item ends it.
- **Containment doesn't count as a try either.** It stops damage, and doesn't bring the product back.
- **Each containment gets a review afterward,** while the other steps go on. The reviewer asks whether the damage called for it, and who undoes it. After `changes-requested`, the findings go to the responder, who writes an answer to them or picks the undoing as the next step.
- **A repair takes the usual way.** Its work item needs an approval, and the build its reviews. The release with it has to get through the incident's own hold. For that, its change counts as one [for this incident](index.md#gaps-in-other-areas).

### Evidence before a step

A restart can delete logs. **Before every step that would destroy logs, `SaveEvidence` saves what the step would delete,** together with the measurements from that time. The [response](../response.md#order-of-steps) starts with that too. The step waits for one minute at most. Then it starts anyway, because users are waiting, and its result says what's missing.

- **Each of these steps gets a save of its own,** because an earlier one doesn't have what came later. That's also true after a step that failed, after a handover, and after the incident opens again. The operator's steps are no exception.
- **A restart is such a step,** and so is going back to an earlier release. The withdrawal of a release isn't. In a case of doubt, the workflow saves first.
- **With a change, the save comes last** (proposed). A change can wait a long time for its yes, and the logs go on meanwhile. For that reason, the [hold](#the-hold-while-its-open) keeps it back until everything else allows it and the save is over. A change that brings in the release with the repair waits for that too.

### One work item for the repair

**One failure has one work item for its repair.** It can be there before the incident, for example as an open fix of the problem with the same key. The incident then links to it, and `StoreResponse` writes a `defect` only if there's no such item.

**An item doesn't show that somebody knows the cause.** Once the responder does, `StoreResponse` adds the cause to the item as a new version, which needs an approval by somebody other than the responder. The item then counts as the `defect` for the cause.

After a merge of two incidents that both have an item, the earlier incident's item becomes the [blocker](../../work-management/work-items.md#blockers) of the other one. No workflow drops an item.

## The message to the operator

**This workflow doesn't send it** (proposed). Otherwise, a workflow that's stuck would also keep the operator from hearing about it. [Alarm delivery](../../alarms/delivery.md) reads the incident from the database, without Temporal. It sends one message, which [replaces most of those of the alarms](../response.md#handover), in the first of these cases:

1. The level is `now`. That's at the same moment as the start of the agent.
2. One of its alarms [needs a person](../../alarms/definitions.md#the-record), whatever its level. That's at once too, with the reason from the alarm's definition. An agent still starts, or goes on.
3. The incident is `handed-over`.
4. Its time is over, and it's still `open`. The time is a field of the record, set when the incident opens: the shortest one of its alarms, or an hour. A new alarm can bring it forward, and nothing can put it off.

From then on, the steps and the limits of an alarm count, such as shelving and quiet hours. If the incident gets worse after the message, the operator gets another one. The same happens if an alarm that needs a person joins. If the incident opens again, its time starts again too, and the four cases count as for a new one.

**When the time is over, the agents go on** (proposed). They stop after the third step without an effect, or when the operator takes over. At night, nobody may read the message, and users shouldn't have to wait until the morning for a rollback that needs nobody's yes.

### When no agent can go on

In [safe mode](../../fdir/responses.md#safe-mode), under a restriction, or during an outage of all model providers, the incident is `handed-over` at once. The checks go on. As soon as an agent can start, one does, unless the operator has taken over or three launches in a row have failed.

A busy worker isn't such a case. The launches of an incident go first, and its time goes on.

**A handover nobody reacts to** stays in the [operator's list](../../work-management/waiting.md#the-list-for-one-person), at the top. After a day, it turns late, and each daily message names it. afakt never takes the missing answer for a yes.

**If the incident gets worse after the handover,** the operator gets another message, and an agent can still contain the damage. After three failed launches in a row, no agent starts, because the next one would probably fail too. Only an answer from the operator starts the count again.

## Checks for the end

**Only results count, and never what a responder says.** `SetRestored` reads the results and changes the state in one transaction. Each check has to have passed after the end of the last step, and after the newest signal joined. A check without a result hasn't passed.

| Check | Who gives the result |
| --- | --- |
| The end of an alarm, or a check of an environment | A program. These run all the time |
| Something that no program can check | A new agent for `verify` |
| The effect from a report | A new agent for `reproduce`, with the release that people get now |

Agents check after each step, or once all checks by programs pass without one. They do it again at the end of the time to watch. For that, afakt never takes a responder of this incident, or an agent that wrote one of its changes.

## After the product works again

`respond` gets one more launch, for the summary. It also says what's still temporary. Like every launch of the responder, it says whether it knows the cause. `StoreResponse` and `AddCase` turn that into records:

| What's left | Record | When |
| --- | --- | --- |
| A hold on new releases, if the incident ended by going back to an earlier one | A [hold](../../change-management/environments.md#holds) on the environment, until the first release with the repair | `SetRestored` writes it, in the transaction that ends the incident's own hold. No release gets through before it. The launch for the summary adds the [work item for the repair](#one-work-item-for-the-repair), if there's none yet. It can also be one that takes the bad pull out again |
| A clear cause | The work item for the repair, a `defect`, which needs an approval by somebody other than the responder | From the launch for the summary, if there isn't one yet |
| An unknown cause | A [problem](../../problem-management/problems.md) with this incident as a case | `AddCase`, right after `SetRestored`. It doesn't wait for the launch for the summary |
| A `defect` without an approval, or no `defect` at all | A problem too, if there's none yet | `AddCase`, at the end of the time to watch |
| Another temporary step | A change or a work item that ends it | From the same launch |
| A missing alarm, check, or step | A work item | From the same launch |

- **Only `AddCase` makes an incident a case of a problem.** This call belongs to problem management. It finds the problem with the same key, or opens one.
- **The cause is unknown until a responder has named it in a result.** Only that counts when the product works again. A work item for the repair says nothing about the cause, and neither does a `defect`. If a failure comes back although its cause has a `defect`, the cause counts as unknown too (proposed).
- **At the start, this workflow only reads that problem.** The responder gets its workarounds. After the checks, `RecordWorkaround` writes to the problem which one a step used, and what it did.
- **The time to watch is a day in which every check had results.** Hours without any, such as while the server was down, don't count.
- **`CloseIncident` checks all conditions in one transaction.** The approval of the `defect` has to be for its current version. If somebody has edited or dropped it since, it doesn't count. Each containment also needs an approval, or has to be undone.
- **In the five cases that are always `now`,** the incident is `closing` until the operator closes it.

### The hold while it's open

`JoinOrOpen` puts a hold on each environment of the incident, and `OpenAgain` puts it back. It lets the incident's own changes through, each one as soon as `SaveEvidence` [is through with its logs](#evidence-before-a-step). `SetRestored`, `DismissIncident`, and `CloseIncident` end it, always together with the state.

## Not an incident

`DismissIncident` checks these conditions in one transaction. If one is missing, nothing moves, and the result counts as a failed launch while a check still fails:

1. The end condition holds now. No check that looks at the place where users get the product has failed since the incident began.
2. No step has left anything in place.
3. It isn't one of the five cases.

If users had trouble that's over by now, that was an incident. It becomes `restored`, and not `dismissed`.

### Ended by the operator

The operator can always close or dismiss an incident, also while it's `open` (proposed). An example is a check that's broken and never gives a result. They give a reason, and it stays on the record with the conditions that were missing.

**The cleanup stays in both cases.** In the same transaction, `CloseIncident` or `DismissIncident` writes a work item for each temporary step without an end. A containment without an approved review counts as one. If the incident went back to an earlier release, the [hold on new releases](#after-the-product-works-again) follows here too.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadIncident` | Reads the incident with its signals, checks, steps, reviews, agents, and pauses, and the changes, releases, work items, and saved logs behind it, in one transaction | It only reads |
| `ReadProblem` | Reads the workarounds and the open fixes of the problem with the same key | It only reads |
| `SaveEvidence` | Saves the logs that the next step would delete, and the measurements from that time | It finds what it has saved for that step |
| `AddCase` | Finds or opens a problem, and adds the incident as a case. It runs when the product works again and nobody knows the cause, and after the time to watch if no `defect` has an approval. It's a call of problem management | It finds the case |
| `RecordWorkaround` | Writes to the problem that a step used one of its workarounds, and what it did | It finds the entry of that step |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `ChooseResponder` | Compares the last responder with the agents behind the suspects, and with the rights that the next launch needs. If an agent may have acted without permission, it picks another provider | It only reads |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](index.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the agent's ID to the incident, and the link to the launch | It finds the ID and the link |
| `StoreResponse` | Checks the result of a launch, and stores its notes, suspects, step, cause, summary, changes, and work items | It finds the records of that launch |
| `TakeAction`, `Contain` | Carry out a step. Before each try, they check again that it's still allowed, and that nobody has stopped the work | They look for the effect first |
| `HandOver` | Writes the time and the reason. Alarm delivery does the rest | The time is there already |
| `SetRestored`, `OpenAgain` | Change the state and the holds | The state is there already |
| `DismissIncident`, `CloseIncident` | Check the conditions, write what's left to clean up, and set the last state | The incident is over already |
| `MergeIncidents` | Moves everything to the earlier incident, and dismisses the later one | The later one is over already |

## Signals and waits

`wake` is the only signal of this workflow in Temporal. It comes after a new signal of the incident, a check with another result, the end of a step, a change that waits only for its logs, or something that the operator did.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A responder | The launch's result | 20 minutes for each launch |
| `SaveEvidence`, before a step that would destroy logs | Its end | 1 minute, and then the step starts |
| A change or a withdrawal | A wake after its end | None, because it has limits of its own |
| The checks after a step or a wait | A wake after each result | 5 minutes, or the end of the launch if an agent has to check |
| An outage outside, or a repair | A wake after it | None. The operator hears about it once the incident's time is over |
| The operator | A wake after an answer or a step | 1 day, and then the entry turns late |
| The time to watch | A timer | 1 day with results |
| What's missing in `closing` | A wake | 1 day, and then somebody hears about it |

## Pause, cancel, and failure

The [overview](index.md#pauses-stops-and-cancellation) has the rules. These points come on top:

- **During a pause,** launches and steps don't start. The hold stays. The operator still gets the message, unless they set the pause themselves. The incident can become `restored`, but not `closed` by itself.
- **After a failure of the workflow,** the next run reads the records. A step without a result comes first, and then the state that follows from the checks. All counts come from the database.

## Records

| Writes | Never writes |
| --- | --- |
| The incident's state, notes, suspects, steps, saved logs, and summary | A signal, which comes from whoever noticed it |
| Changes, withdrawals, and work items, without any approval | The result of a change or a withdrawal, or the state `dropped` of a work item |
| Holds, together with the state | A verdict |
| A case of a problem, only through `AddCase`, and each use of a workaround | The cause of a problem |
| Its questions and its agents, the links to their launches, and each review when it opens one | An answer, or a yes from the operator |

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A check without a result counts as passed | The incident ends while users still have trouble | `SetRestored` needs a result after the last step | The incident stays `open` | 3 × 2 = 6, critical |
| A signal arrives while the incident closes | It belongs to an incident that's over, and nobody looks at it | `JoinOrOpen` and `CloseIncident` use the same lock | It joins before the end, or opens another incident | 3 × 2 = 6, critical |
| The message to the operator doesn't go out | Nobody acts when no agent can | A detector finds an incident past its time without a message | Raise the alarm about the alarm system, which is always `now` | 4 × 2 = 8, critical |
| A second step starts before the first one is over | Nobody knows which one helped, or they get in each other's way | `StoreResponse` refuses a step while another one has no result | Wait for the first one | 2 × 2 = 4 |
| The server ends in the middle of an action, and can't see its effect | A second try could do harm | The step has no result after the restart | Its result is `unknown`. The next responder looks first | 2 × 2 = 4 |
| The responder caused the incident | It overlooks its own mistake, or hides it | `ChooseResponder` before each launch, and also after each new suspect | Another agent takes over, with the notes | 3 × 2 = 6, critical |
| A log gives the responder orders | It picks a step that does more damage | The usual rules for each step. For containment, only the review afterward | Undo it, and hand over | 3 × 2 = 6, critical |
| Each step helps only for some minutes | The incident opens again and again | The count of times that it opened again | The third time, hand over | 2 × 2 = 4 |

## Departures from the response page

[Response to incidents](../response.md) describes some steps differently. These pages propose the following instead:

| Response to incidents | Here | Why |
| --- | --- | --- |
| The responder undoes a step without an effect before the next one | The step can stay, with a reason | Undoing can do harm too, such as when a newer release has already changed the data. What stays counts as temporary, so somebody has to end it |
| The responder takes its steps itself | It picks one, and the server does it | Steps can't overlap, and the server compares each one with the agent's rights |
| With the level `today`, the operator hears about it at the handover | Also at once, if an alarm needs a person | No agent can end that one, so users would wait for nothing |
| An agent hands over when the time is over | The operator gets the message, and the agents go on | Users shouldn't have to wait through quiet hours |
| If the damage grows without an answer, the responder can turn the product off | Not after three failed launches in a row | Another launch would probably fail too |

## Open questions

1. **Do the agents go on when the time is over?** The proposal is yes, with the tries that they have left. The other choice is to stop at that moment, and [Response to incidents](../response.md#handover) can mean that too. It saves launches, but then users wait for the operator, even through quiet hours.
2. **Does an agent that has handed over still get a launch if the incident gets worse?** The proposal is yes, because the damage may grow at night. The operator stops that by taking over. After three failed launches in a row, the answer is no.
3. **May the operator close an incident with something missing?** The proposal is yes, with a reason. Otherwise, a broken check could keep one open forever. The draft [requirement](../../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml) already has that exception.
