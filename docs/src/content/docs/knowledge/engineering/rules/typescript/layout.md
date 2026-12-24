---
type: Standard
id: typescript-layout
practice: software-development
title: TypeScript layout and build standard
description: Give each TypeScript project a clear boundary and repeatable builds under Bazel.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:10:49Z"
---

# TypeScript layout and build standard

<!-- cspell:words lockfile -->

## Purpose

Give each TypeScript project a clear boundary and repeatable builds from declared inputs. Stable rule IDs (`typescript-layout-NNN`) let reviews and build briefs cite the same obligation as wording evolves.

## Scope

This standard applies to the layout and build inputs of any TypeScript or web project in this repository.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `typescript-layout-001` | `must` | Put `package.json`, `tsconfig.json`, `BUILD.bazel`, `README.md` and `OWNERS` at the project root. | Authors and reviewers can find the entry points and checks. [TypeScript](https://www.typescriptlang.org/docs/handbook/tsconfig-json.html) | Pull request review |
| `typescript-layout-002` | `must` | Keep handwritten source under `src/`. | Readers and build rules find source in the same place in each project. [TypeScript](https://www.typescriptlang.org/docs/handbook/tsconfig-json.html) | Pull request review |
| `typescript-layout-003` | `must` | Expose a shared package only through the `exports` field of its `package.json`. | Consumers depend on a reviewable public surface. [Node](https://nodejs.org/api/packages.html#package-entry-points) | Pull request review |
| `typescript-layout-004` | `must` | Import dependencies through declared package names or relative paths within the package. | Build and runtime resolution agree on where to find each file. [Node](https://nodejs.org/api/packages.html#package-entry-points) | Pull request review |
| `typescript-layout-005` | `must` | Run compiler checks through the repository TypeScript Bazel module. | A bundle can succeed with a type error. [Vite](https://vite.dev/guide/features) | `tsc_test` |
| `typescript-layout-006` | `must` | Build static web artifacts with a Vite Bazel target that declares its inputs and outputs. | The build can run in a clean sandbox and produce cacheable artifacts. [Bazel](https://bazel.build/concepts/hermeticity) | Pull request review |
| `typescript-layout-007` | `must` | Pin Node, pnpm, and the compiler through repository toolchains. | Development and CI resolve compatible tools. [Bazel](https://bazel.build/concepts/hermeticity) | Pull request review |
| `typescript-layout-008` | `must` | Commit the workspace pnpm lock and consume it through `rules_js` lock translation. | Bazel resolves the same graph that reviewers approve. [rules_js](https://github.com/aspect-build/rules_js) | `npm_link_all_packages` from the translated lock and pull request review |
| `typescript-layout-009` | `must` | Disable dependency lifecycle hooks except for specifically approved packages and hooks. | Installation scripts execute with build privileges. [pnpm](https://pnpm.io/settings) | Pull request review |
| `typescript-layout-010` | `must` | Scan the locked dependency graph with the Bazel audit target. | A lock diff can add vulnerable, unlicensed, or unexpected transitive packages. [pnpm](https://pnpm.io/cli/audit) | Pull request review and `pnpm_audit_test` where declared |
| `typescript-layout-011` | `should` | Wait five days after a package release before adding it in a routine lock refresh. | A short delay gives maintainers time to withdraw compromised releases. [pnpm](https://pnpm.io/settings#minimumreleaseage) | Pull request review |

## How it's checked

Bazel provides checks for rules 005 to 010. The `tsc_test` target runs `tsc --noEmit`, the Vite target runs `vite build`, the toolchains pin Node, pnpm, and the compiler, `rules_js` translates the frozen pnpm lock, and `pnpm_audit_test` runs `pnpm audit`. Review the lock diff for source registry, integrity, license, lifecycle and advisory changes under the shared dependency standard. Build CI targets from declared inputs with the pinned toolchain. Run `pnpm_audit_test` explicitly in a network-enabled job. Verify ordinary lock refreshes use frozen installation for consumers and age policy during resolution. Follow the [known vulnerabilities standard](../vulnerabilities.md) for findings. Security updates skip the wait under [dependencies-004](../../../../../../rules/engineering/dependencies.yaml).

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [TypeScript standard](index.md)
- [Bazel standard](../../../../../../rules/engineering/bazel.yaml)
- [Dependencies standard](../../../../../../rules/engineering/dependencies.yaml)
- [Security standard](../security.md)
- [Naming standard](../../../../../../rules/engineering/naming.yaml)
