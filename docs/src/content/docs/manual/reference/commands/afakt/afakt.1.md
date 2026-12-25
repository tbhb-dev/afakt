---
type: CLI Reference
title: afakt(1)
sidebar:
  label: afakt
  order: 1
description: Run the afakt services and manage workloads.
tags: [afakt, cli]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-22T21:36:29Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt(1)

## Name

afakt - run the afakt services and manage workloads

## Synopsis

```text
afakt [--version]
afakt COMMAND [ARGUMENT...] [OPTION...]
```

## Description

`afakt` starts the afakt server and worker, and creates, uses, lists, views, and deletes workloads. A workload is a small virtual machine with one container in it, where you can run commands apart from the rest of your computer.

The server is a program of its own, `afakt-server`. It has to be in the same folder as `afakt`, so that [`afakt server start`](afakt-server-start.1.md#description) can start it. Services and containers start it directly.

Without a command, `afakt` prints its help and exits with status 0.

<!-- TestPages wants each entry to start with the command. -->
<!-- vale ai-tells-experimental.SentenceStartRepetition = NO -->

## Commands

[`afakt config`](afakt-config.1.md)
: Inspect the configuration.

[`afakt llm`](afakt-llm.1.md)
: Manage access to LLM providers.

[`afakt server`](afakt-server.1.md)
: Start the afakt server.

[`afakt version`](afakt-version.1.md)
: Print the version.

[`afakt worker`](afakt-worker.1.md)
: Start the afakt worker.

[`afakt workload`](afakt-workload.1.md)
: Create, use, list, view, and delete workloads.

<!-- vale ai-tells-experimental.SentenceStartRepetition = YES -->

## Options

`--version`
: Print the version and exit, like `afakt version`.

`-h`, `--help`
: Print help and exit. Every command accepts it.

## Exit status

These statuses apply to every command, unless its own page says otherwise.

`0`
: The command succeeded.

`1`
: The command failed, or its arguments, options, or configuration were wrong.

`2`
: An interrupt stopped the command.

A failed command prints one line on standard error, in the form `error: KIND: MESSAGE`. A wrong argument, option, or setting has the kind `usage`. A known fault has its own name as the kind, such as `image-registry-unreachable`. Most other errors have the kind `failure`.

Error messages don't show credentials. `afakt` removes the user, the password, and everything after the path from each URL in a message. If it can't tell where a password ends, it shows `[hidden]` instead of the address. Some messages with `@`, `?`, or `#` become `invalid flag or value`, because those characters can mean that a password is in the text. That happens to an error of `afakt server` or `afakt worker`, and to an error of the kind `usage`. It also happens when `afakt` runs without a subcommand.

## Examples

Run one command in a new workload on this Mac, then delete the workload:

```sh
id=$(afakt workload create --local)
afakt workload exec --local "$id" -- uname -a
afakt workload delete --local "$id"
```

## Environment

`OTEL_EXPORTER_OTLP_ENDPOINT`
: The `http` or `https` URL of the gRPC port of an [OpenTelemetry](https://opentelemetry.io/docs/specs/otel/protocol/exporter/) collector, such as `http://localhost:4317`. [`afakt workload create`](afakt-workload-create.1.md) and [`afakt workload run`](afakt-workload-run.1.md) then send it a record of each call to an image registry. A record has the operation, the registry's host name, the number of tries, how the call ended, how long it took, the name of the fault, and the version of `afakt`. When the command ends, also after Ctrl-C, it sends the durations of these calls as a histogram, `afakt.call.duration`, without the registry's host name. Without the variable, these records don't leave the computer. `afakt` doesn't print an error if the address is wrong or the collector doesn't answer. The command then does the same as without a collector, and ends at most half a second later.

`OTEL_EXPORTER_OTLP_HEADERS`
: Headers for the collector, such as `authorization=Bearer%20TOKEN`. If they hold a token, use an `https` URL. With `http`, anyone on the way can read it.

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-server(1)](afakt-server.1.md), [afakt-worker(1)](afakt-worker.1.md), [afakt.toml(5)](afakt.toml.5.md)
