---
type: Standard
id: shell
practice: software-development
title: Shell standard
description: Where shell fits, strict mode, linting, portability, and operator scripts.
status: active
owner: tools
updated: "2026-12-21"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# Shell standard

<!-- cspell:words shfmt shellcheck pipefail -->

## Purpose

Use this standard to write shell scripts that are short, strict, linted, and portable. Stable rule IDs (`shell-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

This standard applies to every shell script in this repository: files named `*.sh` or `*.sh.tpl`, and files with a `sh` or `bash` shebang. It covers build helpers, test scripts, hooks, and operator scripts.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `shell-001` | `should` | Use shell to start a program and set up its environment. Write a script that parses data or tracks state in Python or Go, and do the same for one that branches over more than one screen. | Shell has no types, tests, or structured errors, so logic grows costly to review and to change. | Pull request review |
| `shell-002` | `must` | Start a Bash script with `#!/usr/bin/env bash` and `set -euo pipefail`. Start a `sh` script with `#!/bin/sh` and `set -eu`. | Failing on an error, an unset variable, or a broken pipe stops a script before it acts on bad input. | Pull request review |
| `shell-003` | `must` | Pass `shellcheck` with `-o check-extra-masked-returns`, and explain each `shellcheck disable` comment. | Static analysis catches quoting, masked exit status, and portability defects before review. | `//:shellcheck_test` (the root `shellcheck_test`) |
| `shell-004` | `must` | Format scripts with `shfmt` using the style in `.editorconfig` (two-space indent, Bash variant). | One layout keeps diffs free of style noise. | `//:shfmt_test` (the root `shfmt_test`) |
| `shell-005` | `must` | Follow the [temporary file standard](temporary-files.md) and remove scratch files on exit. | Scripts respect the caller’s scratch directory. | Pull request review |
| `shell-006` | `must` | In a script that runs on Linux and macOS, use options that Linux and macOS tools both accept, or Bash builtins. | Hermetic checks and developer machines run the same script on both systems. | Pull request review |
| `shell-007` | `must` | Take the inputs of an operator script as arguments, check them with `${1:?message}` or a usage message, and exit nonzero on bad input. | An operator sees at once what a script needs, and a caller can tell a failed start from success. | Pull request review |
| `shell-008` | `should` | Make an operator script that changes a host safe to run twice, and print each change it makes. | A rerun after a partial failure repairs the host, and the operator can see what changed. | Pull request review |

## How it's checked

The root `shellcheck_test` and `shfmt_test` targets find scripts by name and by shebang. Both targets check a new script without a build change. `@afakt_rules//repo/tests:mktemp_test` rejects a bare `mktemp` in tracked scripts and templates. Reviewers check the other rules against this page: where shell fits, strict mode, `trap` cleanup, portability, and the behavior of operator scripts.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](standards.md)
- [Go standard](go/index.md)
- [Repository instructions](../../../../../../../AGENTS.md)
