---
type: Standard
id: temporary-files
practice: software-development
title: Temporary files
description: Temporary file paths and the shell source check.
status: active
owner: tools
updated: "2026-12-24"
---

# Temporary files

## Purpose

Temporary files stay in the selected directory.

## Scope

Shell scripts and workflow steps.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `temporary-files-001` | `must` | Pass an explicit template to `mktemp`. | Temporary files stay in the selected directory. | Pull request review |

## How it's checked

Pass a template to `mktemp`. Shell scripts and templates use `mktemp "${TMPDIR:-/tmp}/<name>.XXXXXX"` for files and add `-d` for directories, while GitHub workflows and their fetch script use `${RUNNER_TEMP:-${TMPDIR:-/tmp}}` as the directory. Bazel tests can use `${TEST_TMPDIR:-${TMPDIR:-/tmp}}`. The template keeps macOS temporary files inside the chosen directory. Run `bazel test @afakt_rules//repo/tests:mktemp_test` to scan tracked `*.sh`, `*.sh.tpl`, and `*.yml` files across nested modules and check clean and failing fixtures. The check reports the file, line, and fix.

## Exceptions

No other exceptions apply.

## Related

[Repository standards](../../../../../rules/engineering/standards.yaml)
