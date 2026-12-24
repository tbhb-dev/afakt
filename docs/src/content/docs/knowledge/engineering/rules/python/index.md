---
type: Standard
id: python
practice: software-development
title: Python standard
sidebar:
  label: Overview
description: Pinned, typed, linted Python packages with mirrored tests and explicit subprocess calls.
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

# Python standard

<!-- cspell:words bandit complexipy deptry mccabe mutmut pyrefly vulture -->

## Purpose

Use this standard to keep Python packages on one language version, under one set of type and lint gates, with a predictable layout, explicit subprocess calls, and tests that mirror the source. Stable rule IDs (`python-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

The standards for [layout](layout.md), [testing](testing.md), [boundaries](boundaries.md), [command-line tools](cli.md), [observability](observability.md), [security](security.md), and [performance](performance.md) build on it. The [language choice standard](../../../../../../rules/engineering/language-choice.yaml) decides when to use Python at all.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `python-001` | `must` | Target Python 3.15: keep `.python-version`, `requires-python`, and the ruff `target-version` on the same minor version. | One version means the code that runs in tests is the code that runs in production. | Pull request review |
| `python-002` | `must` | Declare each third-party import as a dependency in `pyproject.toml` and lock it in `uv.lock`. | A locked, declared dependency set makes builds reproducible and exposes every import. | Pull request review |
| `python-003` | `must` | Pass `pyrefly` with the `strict` preset on `src` and `tests`, checking the `linux` platform. | Strict type checking finds contract errors before a test runs. | Pull request review |
| `python-004` | `must` | Pass `ruff` with `select = ["ALL"]` and a line length of 88, and justify each ignored rule in a comment. | One broad rule set and one formatter remove style discussion from review. | Pull request review |
| `python-005` | `must` | Don't import from `__future__` to defer annotation evaluation. | Python 3.14 and later defer annotation evaluation. The import adds noise and hides real forward references. | Pull request review |
| `python-006` | `must` | Keep function cognitive complexity and `mccabe` complexity at 15 or less. | Small, shallow functions are easier to test and review. | Pull request review |
| `python-007` | `must` | Remove unused code instead of keeping it for a later caller. | Dead code costs review time and hides what callers use. | Pull request review |
| `python-008` | `must` | Pass `bandit`, give each `nosec` comment the rule IDs it silences, and follow the [Python security standard](security.md) for `pip-audit`. | Security findings in code and dependencies surface before merge. | Pull request review |
| `python-009` | `must` | Respect the `import-linter` layer and forbidden-import contracts, and fix a refused import by changing the design, not by adding an ignored import. | Layers keep domain code free of process and network modules and keep dependencies pointing one way. | Pull request review |
| `python-010` | `must` | Give each `__init__.py` a short docstring and nothing else: no imports, re-exports, or code. | Callers import from the module that defines a name. | Pull request review |
| `python-011` | `must` | Mirror the module path of `src` in `tests/unit` and `tests/integration`, omitting the top-level package folder, and move a module's tests with the module. | A reader finds the tests of a module from its path alone. | Pull request review |
| `python-012` | `must` | Don't start subprocesses or use the file system, network, or environment in a unit test. Fake the boundary. | Unit tests are fast and give the same result each time. | Pull request review |
| `python-013` | `must` | Start an external program from a list of arguments and with a timeout, never with `shell=True`, and prefer a shared subprocess helper over a direct `subprocess` call. | A list of arguments prevents shell injection, and a timeout stops a hung child from hanging the tool. | Pull request review |
| `python-014` | `must` | Keep each source module to 400 code lines and each test module to 800. | Bounded files stay cohesive and quick to review. | Pull request review |
| `python-015` | `must` | Keep branch coverage of `src` at 100%, and justify each exclusion in a comment. | Every branch of the source runs in a test. | Pull request review |
| `python-016` | `should` | Keep the count of test files that depend on a source module at or below its recorded ceiling, and lower the ceiling when the count drops. | A small change reruns a large share of the tests when a module has a high test count. | Pull request review |

## How it's checked

Reviewers check the rules that cite pull request review. When a check refuses a change, fix the code. Never raise a ceiling or budget to pass.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [Go standard](../../../../../../rules/engineering/go.yaml)
- [Language choice standard](../../../../../../rules/engineering/language-choice.yaml)
- [Python layout standard](layout.md)
- [Python testing standard](testing.md)
- [Python boundaries standard](boundaries.md)
- [Python command-line tool standard](cli.md)
- [Python observability standard](observability.md)
- [Python security standard](security.md)
- [Python performance standard](performance.md)
- [Repository instructions](../../../../../../../../AGENTS.md)
