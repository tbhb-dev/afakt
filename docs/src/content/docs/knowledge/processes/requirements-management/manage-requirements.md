---
type: Procedure
title: Manage requirements
description: How to write, check, change, and retire a requirement for a part of afakt.
x-afakt-id: 01maggj3w0fqzaj07hs1x7dbjn
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T05:54:25Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 3
x-afakt-paths:
  - internal/cmd/af/kb/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Manage requirements

A requirement says in one sentence what a part of afakt must do, and gives the reason. The agent that builds it doesn't see the need, so the sentence and the reason have to be enough. This procedure is part of [requirements management](index.md).

## When to use it

- A need, a constraint, a threat, or a host guarantee calls for something that afakt must do.
- Something that afakt does already has no requirement, and people rely on it.
- A requirement is wrong, or what it comes from has changed.

Use something else in these cases:

- **You don't know who needs it.** Use [Manage needs](manage-needs.md) first.
- **Only somebody who builds afakt would notice.** Add a rule to a [standards page](/knowledge/engineering/rules/).

## What you need

- A clone of the afakt repository.
- The page or record that the requirement comes from.
- For behavior that exists already, the code or a real run of it. Don't write down what you think it does.

## Steps

### Add a requirement

1. Search the [requirements](/knowledge/engineering/requirements/) for the behavior. Change the one that covers it, if there is one.
2. Choose the part of afakt that has to do it from `docs/src/systems/`. [Add the part](#add-a-part-of-afakt) if it's missing.
3. Create `<name>.yaml` in [the folder of that part](#folders), and copy the form of another requirement. [Get an ID](#get-an-id) for it. In `system`, write the title of the part.
4. Write the sentence in [its parts](#the-parts-of-the-sentence). Put only one behavior in it.
5. Say why in `x-afakt-reason`, so that somebody can make a good choice without reading the need.
6. Link what it comes from in `derived-from`: a need, constraint, threat, host guarantee, or broader requirement.
7. List [what would show that afakt meets it](#what-shows-that-afakt-meets-it) in `x-afakt-verification`.
8. Set `x-afakt-requirement-status` to `draft`. Use `wip` while a question is open. Even then, it needs a link in `derived-from`.
9. Run `bazel test //docs:records_test`, and open a pull request.

### Approve a requirement

An agent that didn't write the requirement does this. The maintainer can do it too.

1. Read what the requirement comes from, and then the requirement.
2. Check that it follows from its origin. Look for anything else in the origin that still needs a requirement.
3. Try to read the sentence in a second way. Everybody has to understand the same thing.
4. Think of something that passes the checks in the list and still breaks the sentence.
5. Set the status to `approved` if you didn't find a problem. Otherwise, say in the review what's missing.

### Change a requirement

1. Edit the sentence, and set the status to `draft`. A fix to spelling doesn't need that.
2. Read its list of checks again. Tests that passed for the old sentence may not show the new one.
3. Move the file to [the folder of the right part](#folders) if another part has to do it now. Then correct the links to it and in it.
4. Search `docs/src/requirements/` for its filename, and read each requirement that comes from it.

### Retire a requirement

1. Set the status to `retired`, and say why in the pull request. Keep the file and its ID.
2. Search `docs/src/requirements/` for its filename. Give each requirement that comes from it another origin, or retire it too.

## Done when

- `bazel test //docs:records_test` passes.
- The sentence on the requirement's page reads well from start to end.
- Somebody who sees only that page can say what to build, and how to check it.

## When to stop and ask

- **The need itself looks wrong.** Ask the maintainer. Don't change a need to fit a requirement.
- **It conflicts with another requirement.** Ask in the pull request, and leave both as `draft` until it's settled.
- **You found what afakt does, and can't tell whether anybody wants it.** Write it as `wip`, and ask the maintainer.

## Folders

Folders in `docs/src/requirements/` follow the parts of afakt. Each part has a folder inside the folder of the part that contains it, with the same name as its file in `docs/src/systems/`. Put a requirement for afakt as a whole at the top, outside these folders.

Take `delete-command.yaml`: it's part of `workload-commands.yaml`, which is part of `command-line-tool.yaml`. Its requirements are in `command-line-tool/workload-commands/delete-command/`. If a file is in another folder, the checks refuse it and print the right one.

The address of a page on the site follows the folders too.

## The parts of the sentence

The site builds each sentence from its parts, in this order. The form is the [Easy Approach to Requirements Syntax (EARS)](https://alistairmavin.com/ears/).

| Part | Use it for | Example |
| --- | --- | --- |
| `where` | A feature that not every setup has | the computer runs Linux |
| `while` | A state that lasts. It's a list, even with only one state in it. | a command runs |
| `when` | An event | a person deletes a workload |
| `if` | Something that goes wrong, or that nobody wants | the terminal closes |
| `system` | The part of afakt. Required. | supervisor |
| `shall` | What the part does. Required. | keep the command running |

- Leave out the first four when the sentence always holds.
- Use `when` or `if`, and not both.
- Leave out `when`, `then`, and `shall` in the text of a part, because the site adds them.
- Say what happens, and not how the code does it.
- Leave out the period at the end of a part. The site adds it. `x-afakt-reason` and `shows` do end with one.

## What shows that afakt meets it

Give each check a short name that doesn't change, and these fields:

| Field | Values |
| --- | --- |
| `method` | One of the [methods](#methods) |
| `level` | Only for a check of the product. `whole` uses the real thing. `part` has a stand-in for something, such as the virtual machine. |
| `platforms` | Only for a check of the product. The operating systems that need it. Leave it out for all three. |
| `shows` | One sentence that says what somebody sees when it works |

A draft can leave the list out. An approved requirement needs at least one check of the product.

### Methods

These methods look at the product:

| Method | How it works | Example |
| --- | --- | --- |
| `test` | A program runs the product and compares the result | Delete a workload, and look for its files |
| `inspection` | Somebody reads a file or a setting | The license is in each package |
| `analysis` | Somebody works it out from measurements or samples, with a calculation or a simulation, or from something similar that has a check already | Half of all launches in a month start within a minute |
| `demonstration` | Somebody uses the real thing and watches | A shell in the workload shows colors |

These look at the design, and work before any code exists:

| Method | How it works | Use it when |
| --- | --- | --- |
| `model-checking` | A program tries every order of events in a small model of the rules | Events can come in any order, or something has to happen in the end. An example is that every incident closes. |
| `review-of-design` | Somebody who didn't write the design compares it with the requirement | You can see the answer in the design itself. An example is that only one part of afakt ever gets a credential. |
| `proof` | A program checks a proof that covers any number of cases | A small model isn't enough. An example is that two launches never get the same place, for any number of workers. |

**A check of the design says nothing about the code.** It can show that the rules contradict each other before anybody builds them. Only a check of the product shows that the code follows them.

**The link goes from the model to the requirement.** Put the requirement's ID and the name of the check into a comment above the property that shows it, and do the same in a proof. The requirement itself never has the path of a file, and the docs site doesn't show the link yet.

**Not every review of a design counts.** Its report has to name the requirement and say why the design meets it.

**Check again after a change** to the design or the requirement.

## Get an ID

Each record has its own ID, and it never changes. This prints a new one:

```sh
bazelisk run //cmd/af-next -- kb generate-id
```

## Add a part of afakt

1. Create `docs/src/systems/<name>.yaml`, and copy the form of another part.
2. In `title`, write the name that requirements use. Leave out `the`, `a`, or `an` at the start.
3. In `part-of`, link the one part that contains it.
4. Set `x-afakt-system-status` to `draft`.

An agent that didn't write the part approves it, and the maintainer can do it too. Before that, they check both of these points:

- `description` says what the part does in the finished product.
- Nobody can take it for another part.

Whoever changes `description` sets the status back to `draft`.
