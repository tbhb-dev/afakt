---
type: Standard
id: language-choice
practice: software-development
title: Language choice standard
description: Which language to write new code in, as an ordered decision tree.
status: active
owner: tools
updated: "2026-12-24"
---

# Language choice standard

## Purpose

Use this standard to pick the language for new code before its first pull request. The rules form a decision tree: read them in order, and the first rule that matches the code decides its language. Stable rule IDs (`language-choice-NNN`) let designs and reviews cite the branch they took.

## Scope

This standard applies to each new project, binary, or top-level component in afakt. A change inside an existing component keeps that component's language, unless a design moves it or `language-choice-006` applies. Generated code and libraries, such as API clients and telemetry helpers, take the language of the code that imports them. Configuration and data files use the format their tool reads, such as YAML for Ansible, JSON or JavaScript modules for web tooling, and CUE for schemas. They aren't a language choice.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `language-choice-001` | `must` | Write Bazel rules, macros, and repository rules in `.bzl` files. | Bazel loads build logic only from its own configuration language. See the [Bazel standard](../../../../../rules/engineering/bazel.yaml). | Pull request review |
| `language-choice-003` | `must` | Write code that runs in a browser or a Cloudflare Worker in TypeScript, along with the Node build tooling of a web project. | These runtimes execute JavaScript, and the [TypeScript standard](typescript/index.md) checks it with strict types. | Design review |
| `language-choice-005` | `must` | Write a backend service or shared Go library in Go. | Services and their shared packages share a toolchain, gates, and a module graph when they use the same language. See the [Go service standard](../../../../../rules/engineering/go/service.yaml). | Design review |
| `language-choice-006` | `must` | Add afakt commands to the [Go command-line tool](../../../../../rules/engineering/go/cli.yaml). | One command-line tool provides consistent flags and exit codes. | Pull request review |
| `language-choice-007` | `should` | Write data analysis, model evaluation, or a tool whose core need is a Python-only library in Python. | Go has nothing as deep as Python's data and science libraries. See the [Python standard](../../../../../rules/engineering/python.yaml). | Design review |
| `language-choice-008` | `must` | State the Python-only library that justifies Python in the README of a tool chosen under `language-choice-007`. | A later owner can tell whether the reason still holds. | Pull request review |
| `language-choice-009` | `should` | Write a script that only starts a program and sets up its environment in shell, within the limits of `shell-001`. | Shell has no types, tests, or structured errors. See the [shell standard](../../../../../rules/engineering/shell.yaml). | Pull request review |
| `language-choice-010` | `must` | Write any other new program in Go. | Go is the repository's main language, and its gates already run in every pull request. See the [Go standard](../../../../../rules/engineering/go.yaml). | Design review |
| `language-choice-011` | `must` | Record a design and an approved decision before writing new code in a language other than the one the first matching rule picks. | Each departure adds a toolchain, gates, and review skills to maintain. | Design review |

## How it's checked

The design for a new project or component cites the rule ID that chose its language, and design review checks that no earlier rule matches. Rules 001 to 010 form the tree. `language-choice-010` matches whatever the earlier rules don't. A departure from the picked language, including a language this standard doesn't name, goes through `language-choice-011`. Pull request review checks the rules that cite it when a new directory or binary appears. A script that outgrows `language-choice-009` moves to Go under `language-choice-010`, or to Python when `language-choice-007` matches.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Go standard](../../../../../rules/engineering/go.yaml)
- [Go command-line tool standard](../../../../../rules/engineering/go/cli.yaml)
- [Go service standard](../../../../../rules/engineering/go/service.yaml)
- [Python standard](../../../../../rules/engineering/python.yaml)
- [TypeScript standard](typescript/index.md)
- [Shell standard](../../../../../rules/engineering/shell.yaml)
- [Bazel standard](../../../../../rules/engineering/bazel.yaml)
