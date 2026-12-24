---
type: Standard
id: go-cli
practice: software-development
title: Go command-line tool standard
description: Build every Go binary's command tree from one constructor per command under a shared root.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    surface: cli
    session: sha-256-64:a324d5a3e0a7d08f
    at: "2026-12-20T05:39:51Z"
---

# Go command-line tool standard

<!-- cspell:words cmdutil cmdutiltest testscript -->

## Purpose

Use this standard to build the command tree of every Go binary the same way, so that a reader who knows one command can find the parts of any other. Stable rule IDs (`go-cli-NNN`) let reviews and build briefs cite the same obligation as the tree grows.

## Scope

This standard covers each command in the tree of every Go binary in this repository. That includes service binaries. The [human command-line experience](../../../design/rules/ux-cli-human.md), [agent command-line experience](../../../design/rules/ux-cli-agent.md), and [configuration](../configuration.md) standards set the output, input, exit classes, and settings these commands use.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `go-cli-001` | `must` | Build the command tree under one root command that each binary creates, and register each namespace and leaf on its parent from its own constructor. | One root gives every binary the same help, flags, and error handling. | Pull request review |
| `go-cli-002` | `must` | Give each command its own constructor named `NewCmd<Name>` that takes its binary's factory and returns the command. | A reader finds the whole definition of a command in one function. | Pull request review |
| `go-cli-003` | `must` | Let a namespace construct and register only its own children. | A command can move or go away without edits elsewhere. | `go_arch_lint_test` (per-module `.go-arch-lint.yml`) and pull request review |
| `go-cli-004` | `must` | Build the tree without reading configuration, credentials, or the network, and defer those reads to the command's run function. | Help, version, and completion work with a broken environment. | Pull request review |
| `go-cli-005` | `must` | Give each command a runner argument that a test can replace, and keep the parsing in the constructor separate from the work in the runner. | A test checks the parsed request without running the command. | Pull request review |
| `go-cli-006` | `must` | Copy into a command's options only the factory fields that the command uses, and pass domain code values instead of the factory. | The options show a command's dependencies, and domain code has no import of the command layer. | `go_arch_lint_test` and pull request review |
| `go-cli-007` | `must` | Name each runnable path `<noun> <verb>` or `<noun> <noun> <verb>`, using the command vocabulary defined by the noun and verb lists in `internal/cmdutil/cmdutiltest/tree.go`. | Callers can predict a command's path. | Pull request review |
| `go-cli-008` | `must` | Return errors from the runner to the shared exit function in `internal/cmdutil`, and call `os.Exit` and `fmt.Print*` from no command. | One function maps each error to its exit class and writes each diagnostic once. | Pull request review |
| `go-cli-009` | `must` | Exercise each changed command as a built binary through `testscript`, and compare each stream and the exit status. | A linked process shows the real arguments, streams, and status. | [Linked binary check](testing.md) |
| `go-cli-010` | `must` | Put each binary's tree in `internal/cmd/<binary>/`, with its entry in `<binary>/`, its root in `root/`, its factory type in `factory/`, and one directory per command below them that mirrors the command path. Give each command directory the command word as typed, and give its package that word without hyphens. | A reader finds a command's code from its path, and a check can match each package to its directory. | Pull request review |

## How it's checked

Reviewers check the changed commands and their tests against each rule. The per-module `go_arch_lint_test` enforces the import rules.

## Exceptions

- `go-cli-007`: each binary provides a root-level `version` command. Agents and release scripts read build metadata from `af version` and `afakt version`.
- `go-cli-007`: `release-list publish`, `release-list renew`, `release-root create`, and `release-root renew` name their noun in the program's name.
- `go-cli-007`: `afakt server` and `afakt worker` with no verb run `server start` and `worker start`. Installed service units and the release images call these forms, so they stay as aliases.
- `go-cli-007`: `afakt-server` is one service, so its root command starts the server without a verb. It prints its version with `--version` and has no `version` command.
- `go-cli-010`: `afakt-server` has only its entry package, `internal/cmd/afakt-server/afakt-server/`. One constructor in `internal/cmdutil/service` builds its root command and `afakt server start`, so both have the same options and help.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [Go standard](index.md)
- [Go boundaries standard](boundaries.md)
- [Go testing standard](testing.md)
- [Human command-line experience](../../../design/rules/ux-cli-human.md)
- [Command-line UX for agents](../../../design/rules/ux-cli-agent.md)
- [Configuration standard](../configuration.md)
