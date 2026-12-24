---
type: Standard
id: python-boundaries
practice: software-development
title: Python boundaries standard
description: Keep Python modules in import layers, with pure decision modules and test code in their own packages.
status: active
owner: tools
updated: "2026-12-24"
---

# Python boundaries standard

## Purpose

Use this standard to keep dependencies between Python modules pointing one way, so that a module can change without edits elsewhere. Stable rule IDs (`python-boundaries-NNN`) let reviews and build briefs cite the same obligation as the wording evolves.

## Scope

This standard covers the imports between modules of an afakt Python project that runs `import-linter`. The [Python standard](index.md) sets the language version, typing, and lint rules that these rules build on.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `python-boundaries-001` | `must` | Declare the project's modules in one `import-linter` `layers` contract, with the command layer on top and shared support code at the bottom. | One contract shows the direction of every dependency. | Pull request review |
| `python-boundaries-002` | `must` | Don't add an `ignore_imports` entry to pass a contract. Change the design so that the import isn't needed. | An ignored import hides the boundary that the contract draws. | Pull request review |
| `python-boundaries-003` | `must` | Set `unmatched_ignore_imports_alerting` to `error`, and delete an ignore entry when its import goes away. | A stale entry would let the import return unnoticed. | Pull request review |
| `python-boundaries-004` | `must` | Put each decision in a pure module named `decisions` or `model` and let it import none of the process, network, or file-system modules. | A pure module tests with plain values. | Pull request review |
| `python-boundaries-005` | `must` | Give each component its own contract when domain code needs another component's types, and don't move the code to a shared module. | A shared module that holds domain code erases the layers. | Pull request review |
| `python-boundaries-006` | `must` | Put only helpers with no domain concept in a support package, the bottom layer. | A generic helper has any caller. | Pull request review |
| `python-boundaries-007` | `must` | Keep test helpers in a `testing` package that production modules never import. | Production code never loads fakes. | Pull request review |
| `python-boundaries-008` | `must` | Import under `TYPE_CHECKING` only the names that a type annotation needs. | The contract ignores those imports, so a runtime use would pass unchecked. | Pull request review |
| `python-boundaries-009` | `should` | Keep a module's imports to the modules whose names it calls. | Fewer imports mean fewer reasons to retest. | Pull request review |

## How it's checked

Reviewers check the rules that cite pull request review.

## Exceptions

This standard has no exceptions.

## Related

- [Python standard](index.md)
- [Python testing standard](testing.md)
- [Go boundaries standard](../../../../../../rules/engineering/go/boundaries.yaml)
