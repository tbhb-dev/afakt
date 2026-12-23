---
type: Procedure
title: Manage requirements
description: How to write, check, change, and retire a requirement for a part of afakt.
x-afakt-id: 01maggj3w0fqzaj07hs1x7dbjn
x-afakt-procedure-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:54:14Z"
x-afakt-relations:
  part-of: [index.md]
sidebar:
  order: 3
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
- **Only somebody who builds afakt would notice.** Add a rule to a [standards page](../../engineering/rules/index.md).

## What you need

- A clone of the afakt repository.
- The page or record that the requirement comes from.
- For behavior that exists already, the code or a real run of it. Don't write down what you think it does.

## Steps

### Add a requirement

1. Search the [requirements](/knowledge/engineering/requirements/) for the behavior. Change the one that covers it, if there is one.
2. Choose the part of afakt that has to do it from `docs/src/systems/`. [Add the part](#add-a-part-of-afakt) if it's missing.
3. Create `<name>.yaml` in [the folder of that part](#where-the-file-goes), and copy the form of another requirement. [Get an ID](#get-an-id) for it. In `system`, write the title of the part.
4. Write the sentence in [its parts](#the-parts-of-the-sentence). Put only one behavior in it.
5. In `x-afakt-reason`, say why, so that somebody can make a good choice without reading the need.
6. In `derived-from`, link the need, constraint, threat, host guarantee, or broader requirement that it comes from.
7. In `x-afakt-verification`, list [what would show that afakt meets it](#what-shows-that-afakt-meets-it).
8. Set `x-afakt-requirement-status` to `draft`. Use `wip` while a question is open.
9. Run `bazel test //docs:records_test`, and open a pull request.

### Approve a requirement

An agent that didn't write the requirement does this. The maintainer can do it too.

1. Read what the requirement comes from, and then the requirement.
2. Ask whether it follows from its origin. Ask what else the origin calls for that no requirement covers.
3. Ask whether two people could read the sentence in different ways.
4. Ask whether something could pass every check in the list and still break the sentence.
5. If you find no problem, set the status to `approved`. Otherwise, say in the review what's missing.

### Change a requirement

1. Edit the sentence, and set the status to `draft`. A fix to spelling doesn't need that.
2. Read its list of checks again. Tests that passed for the old sentence may not show the new one.
3. If another part has to do it now, move the file to [the folder of that part](#where-the-file-goes), and correct the links to it and in it.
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

## Where the file goes

The folders in `docs/src/requirements/` follow the parts of afakt. Each part has a folder inside the folder of the part that contains it, with the same name as its file in `docs/src/systems/`. Requirements for afakt as a whole have no folder.

For example, `delete-command.yaml` is part of `workload-commands.yaml`, which is part of `command-line-tool.yaml`. Its requirements are in `command-line-tool/workload-commands/delete-command/`. The checks refuse a file in another folder, and name the right one.

The address of a page on the site follows the folders too.

## The parts of the sentence

The site builds each sentence from its parts, in this order. The form is the [Easy Approach to Requirements Syntax (EARS)](https://alistairmavin.com/ears/).

| Part | Use it for | Example |
| --- | --- | --- |
| `where` | A feature that not every setup has | the computer runs Linux |
| `while` | A state that lasts. It can have more than one. | a command runs |
| `when` | An event | a person deletes a workload |
| `if` | Something that goes wrong, or that nobody wants | the terminal closes |
| `system` | The part of afakt. Required. | supervisor |
| `shall` | What the part does. Required. | keep the command running |

- Leave out the first four when the sentence always holds.
- Use `when` or `if`, and not both.
- Leave out `when`, `then`, and `shall` in the text of a part, because the site adds them.
- Say what happens, and not how the code does it.

## What shows that afakt meets it

Give each check a short name that doesn't change, and these fields:

| Field | Values |
| --- | --- |
| `method` | `test` runs it. `inspection` looks at a file or a setting. `analysis` works it out from numbers. `demonstration` uses the real thing and watches. |
| `level` | `whole` uses the real thing. `part` has a stand-in for something, such as the virtual machine. |
| `platforms` | The operating systems that need it. Leave it out for all three. |
| `shows` | One sentence that says what somebody sees when it works |

A draft can leave the list out. An approved requirement needs at least one check.

## Get an ID

Each record has its own ID, and it never changes. This prints a new one:

```sh
python3 -c 'import os, time
n = int(time.time() * 1000) << 80 | 7 << 76 | int.from_bytes(os.urandom(10), "big") & ~(15 << 76 | 3 << 62) | 2 << 62
print("".join("0123456789abcdefghjkmnpqrstvwxyz"[n >> i * 5 & 31] for i in range(25, -1, -1)))'
```

## Add a part of afakt

1. Create `docs/src/systems/<name>.yaml`, and copy the form of another part.
2. In `title`, write the name that requirements use. Leave out "the" at the start.
3. In `part-of`, link the one part that contains it.
