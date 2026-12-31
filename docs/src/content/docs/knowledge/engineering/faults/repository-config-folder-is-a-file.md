---
type: Fault
title: A file takes the place of the repository's .afakt folder
description: A repository has a regular file named .afakt, so afakt can't read the configuration and doesn't start.
x-afakt-id: 01mb5fzmv9e2er1yd5c9ysn1s0
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-31T07:28:00Z"
x-afakt-fault-step: config
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/config/repository_test.go#TestRepositoryFileForFolder"
    shows: stand-in
  - test: "internal/platform/config/repository_test.go#TestRepositoryMetadata"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
x-afakt-code:
  - file: internal/config/repository.go
    names: [checkout, checkLinks]
  - file: internal/platform/config/repository.go
    names: [checkout, checkLinks]
---

# A file takes the place of the repository's .afakt folder

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 2 | 1 | 2 | Reproduced | Stand in |

afakt reads a repository's configuration from `.afakt/config.toml` at the root of the checkout. A regular file named `.afakt` can't hold it, and afakt refuses it on every system.

## Effect

A command that reads the configuration in that checkout stops, and a server or worker that starts there doesn't run. Your files stay. Severity is 2, because work stops until someone moves the file.

## Cause

Someone, or a program, creates a file named `.afakt` at the root of a checkout, or a commit adds one. It takes something unusual, so probability is 1.

On macOS, `afakt workload list --local` in a checkout with such a file printed the message under Detection and exited with status 1. Nobody has tried it with the built program on Linux or Windows.

## Prevention

None.

## Detection

The command fails with a line that starts with ``inspect config:`` and ends with ``.afakt: not a directory``.

## Handling

### What afakt does

It stops before it reads any configuration file of the repository. It doesn't change the file.

### What to do

1. Open the file, and keep what you need from it.
2. Move it away. To give the repository settings, create the folder `.afakt` and put `config.toml` into it.

### Not built yet

Nothing.
