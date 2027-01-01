---
type: Architecture
title: Concrete syntax
description: How people and tools write and exchange workflow definitions.
x-afakt-id: 01mb6k6zabf25agmq7kxez4791
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:32:39Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Concrete syntax, order: 17}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Concrete syntax

An editor saves a definition and another tool reads it back. Which differences in spelling or order can the tools ignore? Which would change the program?

## Use a structured language

Use JSON with comments (`jsonc`) as the [workflow authoring format](../../../terms/workflow-authoring-format.md). Keep each example valid JSON once a reader removes the comments. A comment can explain a choice. Put every choice that changes the program in the data.

For example, here is one possible way to write a wait. The field names and the rules for matching an answer remain open.

```jsonc
{
  "review": {
    "receive": "review.answer",
    "withinMinutes": 30,
    // Each outcome points to the next step.
    "on": {
      "answered": "checkRevision",
      "expired": "escalate"
    }
  }
}
```

## Case sensitivity

The workflow language must be case-sensitive. Compare strings after decoding JSON escapes. Preserve case from parsing through execution, including reference expansion and storage. The host's locale must never change a match.

| Context | Required behavior |
| --- | --- |
| Language fields and keywords | If a step accepts `kind` and the value `call`, reject `Kind` and `Call`. |
| Names and references | `build` and `Build` are distinct names. A route to `Build` fails if the graph defines only `build`. The same rule applies to `$ref` path segments. |
| Bindings and contracts | Resolve variable names, type names, and registered operation names with the declared spelling. Match event names and outcomes the same way. |
| Expressions | String equality distinguishes `"Passed"` from `"passed"`. A guard that compares the two returns false. |

### Check before decoding into typed fields

Suppose a schema declares only `budget`. A decoder that ignores case might accept `{"budget": 8, "Budget": 9}` and use the last value. Sorting the keys before saving would then change the effective budget from 9 to 8. Reject `Budget` even when it appears alone. Point to the unknown field and show the declared spelling.

The keys `steps` and `step\u0073` both decode to `steps`. Reject the duplicate even if the values agree. Report both locations before a map discards either occurrence. In a map of user-defined names, `budget` and `Budget` can coexist.

Check [INV-011](invariants.md#check-the-definition) by reversing the member order and comparing the typed values and resolved targets before and after a save.

## What does structured authoring cost?

Explicit fields give tools a common way to inspect a workflow. A longer definition can take an agent less time to edit. For example, spelling out both routes can help the agent change one outcome without disturbing the other. Count the tokens and correction attempts needed to [make and verify the edit](checking-definitions.md#how-much-work-does-a-property-cost).

- **Control flow can get verbose.** To say “ask again until the review passes,” an author might need a test and a route back to the question. Nesting the steps makes the loop easier to spot but can put the exit condition far from the start.
- **Guards need a notation.** A guard that compares two values can take a whole object to write. A string like `review.score >= 3` takes less space but needs its own parser and source locations.
- **Reuse can hide the scope of an edit.** Sharing a wait saves repetition. An edit to its default deadline can change every caller. Can the editor show which waits would change before the author saves?
- **Diagnostics need source locations.** One expanded step can draw fields from different files. A checker that reports only a path in the JSON leaves the author to find the right line. Can the Go library locate each field in the source, even in an incomplete definition?

The cost of writing a loop says little about what it can compute. A finite JSON document can describe a wait that repeats forever. Even a machine with two states can do that. Whether the workflow language is Turing complete depends on the [rules for computation](computational-model.mdx), including what state a workflow can store and how it can change that state.

## How much should a wait express?

Try writing the same wait two ways. A graph lists the steps that listen for an answer, track the deadline, and choose a route. In a structured version, give one wait a deadline and a route for each outcome. Compare the edits when a second wait needs a shorter deadline.

Give the [abstract syntax](abstract-syntax.mdx) a JSON representation. The editor and checker can exchange a definition in that form. A simulator and the Go interpreter can read the same program. Keep the choice of [internal representation](intermediate-representation.md) open. An authoring tool could expand shorthand before the Go interpreter sees the definition.

## Try a wait in CUE

This fragment explores the spelling of two waits. It omits the destination steps. A [CUE definition](https://cuelang.org/docs/tour/basics/definitions/) describes the fields once. The second wait shares the routes and narrows the choice of duration.

```cue
#Wait: {
    receive: string
    withinMinutes: *30 | (int & >0)
    on: {
        answered: string
        expired: string
    }
}

steps: {
    review: #Wait & {
        receive: "review.answer"
        on: answered: "checkRevision"
        on: expired: "escalate"
    }
    retry: review & {withinMinutes: 5}
}
```

With CUE 0.18.0, [the export command](https://cuelang.org/docs/concept/using-the-cue-export-command/) produces 30 minutes for `review` and 5 for `retry`. Change 5 to 0 and the error points to the value and the constraint. Change `escalate` to a misspelled destination and the value still satisfies the string constraint. A workflow checker needs the rest of the definition to find the missing step.

A default can resolve at authoring time. What about a guard such as `"review.score >= 3"`? In either format the author writes a string. The workflow checker can check the types before execution. The interpreter compares the score with 3 when the review arrives.

## Which alternatives deserve a trial?

Use plain JSON as a baseline. Give each tool the same routes and require the same outcomes. These alternatives test different ideas about what makes a definition easy to edit.

| Candidate | What to try |
| --- | --- |
| [CUE](https://cuelang.org/docs/) | Share constraints between a catalog of operations and a definition. |
| [`Pkl`](https://pkl-lang.org/main/current/language-tutorial/01_basic_config.html) | Amend a common wait and inspect which values the second wait inherits. |
| [`Jsonnet`](https://jsonnet.org/learning/tutorial.html) | Write a function that produces both routes. Can an agent find the call that introduced a bad destination? |
| [`Dhall`](https://dhall-lang.org/) | Give a function typed arguments for the outcomes. Which mistakes can the type checker find? |
| [HashiCorp Configuration Language](https://github.com/hashicorp/hcl) | Give a wait its own block. How much work must afakt do to interpret the fields and expressions? |

Pin the inputs to each evaluation. Repeat it without access to the author's environment. Can another tool recover the same program? Can it point from an error in an expanded step to the source an agent should edit?

Measure the [cost of a correction](checking-definitions.md#how-much-work-does-a-property-cost). Change one deadline, keep the other intact, and add a route. Compare the text an agent reads and writes and the number of attempts it takes. Check the resulting behavior as well as the spelling.
