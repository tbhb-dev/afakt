---
type: Standard
id: python-security
practice: software-development
title: Python security standard
description: Start child processes from argument lists, parse untrusted input safely, and keep secrets and file modes tight.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:07:57Z"
---

# Python security standard

## Purpose

Use this standard to stop Python code from running untrusted input and from leaking secrets, and to make each connection verified. Stable rule IDs (`python-security-NNN`) let reviews and build briefs cite the same obligation as the wording evolves.

## Scope

This standard covers child processes, untrusted input, secrets, files, and outbound calls in an afakt Python project. The [security standard](../../../../../../rules/engineering/security.yaml) sets the rules that apply to every language. The [Python standard](index.md) sets the language version, typing, and lint rules that these rules build on.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `python-security-001` | `must` | Start a child process from an argument list with a timeout, through a shared subprocess helper. | A list prevents shell injection, and a timeout stops a hung child. | Pull request review |
| `python-security-002` | `must` | Pass a child process an explicit environment with only the variables it needs. | A child never inherits a secret it doesn't use. | Pull request review |
| `python-security-003` | `must` | Parse YAML with `yaml.safe_load`, and never load a pickle from outside the process. | A loader that builds objects runs code from the input. | Pull request review |
| `python-security-004` | `must` | Check untrusted input against a schema before code uses it. | A rejected input stops at the edge. | Pull request review |
| `python-security-005` | `must` | Read each secret from the secret store at the point of use, and never write one to a log, a span, an error message, or a file in the repository. | A secret that never leaves the store can't leak from a log. | Pull request review |
| `python-security-006` | `must` | Create a file for a secret with mode `0o600`, and a directory for it with mode `0o700`. | Other users on the host can't read it. | Pull request review |
| `python-security-007` | `must` | Join a path from untrusted input to a base directory, and refuse a result outside the base. | A crafted name can't leave the directory. | Pull request review |
| `python-security-008` | `must` | Verify the certificate on each outbound call, and never pass `verify=False`. | An unverified connection accepts any peer. | Pull request review |
| `python-security-009` | `must` | Give each outbound call a timeout. | A hung peer can't hang the tool. | Pull request review |
| `python-security-010` | `must` | Run `pip-audit` with fresh advisories in CI under the [known vulnerabilities standard](../../../../../../rules/engineering/vulnerabilities.yaml). | A lock file can get a finding without a code change. | Pull request review |

## How it's checked

Reviewers compare the changed code and its Bazel tests with each applicable rule. The `pip_audit_test` rule requires an explicit run where a project declares it.

## Exceptions

This standard has no exceptions.

## Related

- [Python standard](index.md)
- [Security standard](../../../../../../rules/engineering/security.yaml)
- [Go security standard](../../../../../../rules/engineering/go/security.yaml)
