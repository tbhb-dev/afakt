---
type: Architecture
title: Abstract syntax
description: The parts of a workflow definition and how they fit together.
x-afakt-id: 01mb6k6zabefdbw9g7xvmdfn5t
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T03:38:55Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Abstract syntax, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Abstract syntax

**Abstract syntax** describes the parts of a workflow definition and how they fit together. It gives the checker and interpreter a common structure to work with after parsing. The use of quotation marks and the placement of comments belong to the [authoring format](concrete-syntax.md).

## What belongs in the tree?

Containment determines the structure of the **abstract syntax tree**. Each graph contains steps. A compound step can contain another graph, which belongs to that step alone.

Routes answer a different question. They identify which step can run next. A route can lead back to a previous step without copying that step into the tree. Even a finite tree can describe a cycle.

In this proposal, a graph has an entry and a map of steps. Use the step name as its key. The order of object members has no effect on execution. Reject duplicate keys while reading the source, before a decoder can discard one of the values. Use an array for an ordered list of guards if evaluation stops at the first match.

## Build and check a patch

Each step appears once in its own graph. During execution the interpreter can visit that step more than once.

:::note[Example 1. A repair cycle]

Start at `build` even though `verify` appears first. Follow the `failed` route to `fix` and then return to `verify`. The example uses provisional field names and omits input bindings and operation contracts.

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

The graph contains one `verify` step. If the first check rejects the patch and the second accepts the repair, the [history](data-flow.md) contains two visits to that step.

:::

## Compose a definition

A static reference supplies part of the tree before execution. In the example, `$ref` uses the URI fragment form of JSON Pointer to identify a value (Internet Engineering Task Force, 2013, section 6).[^pointer] The workflow language determines what to do with that value.

Inlining the builder at each use should preserve the [routes and visit counts](control-flow.mdx). The limit belongs to `fix`. Editing the shared profile changes both calls. Keep the locations of the reference and its target so a diagnostic can show which uses an edit affects.

Start with local references that occupy a whole value. Reject a reference that expands back into itself. The route from `fix` to `verify` doesn't expand the definition and can repeat at run time. Parameterized components, references across files, and local overrides remain open.

## Where does a graph end?

A [compound step](core-language.md#which-steps-can-contain-graphs) contains a nested graph. In this proposal a route can target a peer in the current graph. The nested graph returns an outcome to its owner, which routes in the parent. A [batch](concurrency.md) can run the repair graph once per pull request. A repair can't jump to the outer report while other items still run.

A flat document could record an owner on each step instead. Nesting keeps the entry, local names, and exits together. A static reference can keep a large body out of the surrounding definition.

## Open question

Should the top level and every nested body accept the same fields?

## Related pages

- [Control flow](control-flow.mdx#count-the-work-that-has-a-limit) traces the repair cycle through its visit limit.
- [Core language](core-language.md#which-steps-can-contain-graphs) explores which steps can own nested graphs.
- [Concrete syntax](concrete-syntax.md) describes how authors write the tree.

## References

Internet Engineering Task Force. (2013). *[JavaScript Object Notation (JSON) Pointer](https://www.rfc-editor.org/rfc/rfc6901.html#section-6)* (RFC 6901). RFC Editor.

---

[^pointer]: In `#/components/builder`, `components` names a member of the root object and `builder` names a member of that object. The reference identifies the shared settings. Each call site retains its own visit count.
