---
type: Architecture
title: Abstract syntax
description: The parts of a workflow definition and how they fit together.
x-afakt-id: 01mb6k6zabefdbw9g7xvmdfn5t
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Abstract syntax, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Abstract syntax

A check rejects the first patch. The builder fixes the patch and sends it back to the same check. The definition contains one check. Its [history](data-flow.md) now contains two visits.

## What belongs in the tree?

Containment determines the structure of the abstract syntax tree. Routes between named steps form a graph that can contain cycles. A static reference lets an author reuse part of the tree. These relationships serve different purposes.

In this proposal, a graph has an entry and a map of steps. Use the step name as its key. The order of object members has no effect on execution. Reject duplicate keys while reading the source, before a decoder can discard one of the values. Use an array for an ordered list of guards if evaluation stops at the first match.

## Build and check a patch

This [JSON with comments](concrete-syntax.md) example shows control flow. The field names are provisional. It omits input bindings and operation contracts. Start at `build` even though `verify` appears first.

```jsonc
{
  "components": {
    "builder": { "operation": "agent.run", "profile": "builder" }
  },
  "entry": "build",
  "steps": {
    "verify": {
      "kind": "call",
      "use": { "operation": "code.verify" },
      "on": { "passed": "done", "failed": "fix" }
    },
    "build": {
      "kind": "call",
      "use": { "$ref": "#/components/builder" },
      "next": "verify"
    },
    "fix": {
      "kind": "call",
      "use": { "$ref": "#/components/builder" },
      "maxVisits": 3,
      "onLimit": "escalate",
      "next": "verify"
    },
    "done": { "kind": "return", "outcome": "passed" },
    "escalate": { "kind": "return", "outcome": "unresolved" }
  }
}
```

## Compose a definition

Resolve `$ref` before execution. Inlining the builder at each use should preserve the [routes and visit counts](control-flow.mdx). The limit belongs to `fix`. Editing the shared profile changes both calls. Keep the locations of the reference and its target so a diagnostic can show which uses an edit affects.

Start with local references that occupy a whole value. Reject a reference that expands back into itself. The route from `fix` to `verify` doesn't expand the definition and can repeat at run time. Parameterized components, references across files, and local overrides remain open.

## Where does a graph end?

A [compound step](core-language.md#which-steps-can-contain-graphs) contains a nested graph. In this proposal a route can target a peer in the current graph. The nested graph returns an outcome to its owner, which routes in the parent. A [batch](concurrency.md) can run the repair graph once per pull request. A repair can't jump to the outer report while other items still run.

A flat document could record an owner on each step instead. Nesting keeps the entry, local names, and exits together. A static reference can keep a large body out of the surrounding definition. Should the top level and every nested body accept the same fields?
