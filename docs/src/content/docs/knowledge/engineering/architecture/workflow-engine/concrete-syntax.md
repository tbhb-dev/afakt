---
type: Architecture
title: Concrete syntax
description: How people and tools write and exchange workflow definitions.
x-afakt-id: 01mb6k6zabf25agmq7kxez4791
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-31T22:36:26Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Concrete syntax, order: 17}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Concrete syntax

An editor saves a definition and another tool reads it back. Which differences in spelling or order can the tools ignore? Which would change the program?

## Use a structured language

Authors write structured workflow definitions. Use JSON with comments (`jsonc`) for design discussions while comparing authoring languages. Keep each example valid JSON once a reader removes the comments. A comment can explain a choice. Put every choice that changes the program in the data.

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

## How much should a wait express?

Try writing the same wait two ways. A graph lists the steps that listen for an answer, track the deadline, and choose a route. In a structured version, give one wait a deadline and a route for each outcome. Compare the edits when a second wait needs a shorter deadline.

Give the [abstract syntax](abstract-syntax.md) a JSON representation. The editor and checker can exchange a definition in that form. A simulator and the Go interpreter can read the same program. Keep the choice of [internal representation](intermediate-representation.md) open. An authoring tool could expand shorthand before the Go interpreter sees the definition.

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

The authoring tool can resolve a default when it reads the file. Only a running instance can know which answer arrived. How should an author refer to that future value so the tool preserves the expression for the interpreter?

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
