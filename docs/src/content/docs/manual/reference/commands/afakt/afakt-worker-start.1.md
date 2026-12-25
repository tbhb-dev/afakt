---
type: CLI Reference
title: afakt-worker-start(1)
sidebar:
  label: afakt worker start
  order: 5
description: Start the afakt worker and run it until it's stopped.
tags: [afakt, cli]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker-start(1)

## Name

afakt-worker-start - start the afakt worker

## Synopsis

```text
afakt worker start [--port PORT] [--name NAME] [--temporal-address ADDRESS]
                   [--temporal-namespace NAMESPACE] [--postgres-url URL]
                   [--nats-url URL] [--no-user-config]
```

## Description

Starts the worker and runs it in the foreground until you interrupt it or it gets a termination signal. It serves its health checks on port 8081 unless you choose another.

An unnamed worker only answers health checks. Workers can't run agents yet. With `--name`, startup requires a Temporal address and namespace. Even with both settings, named startup ends with an error. PostgreSQL and NATS settings have no effect on the worker.

`afakt worker start` starts `afakt-worker` from the same release directory as `afakt`. The worker reads the configuration and takes the same options when you run it directly.

Each log entry is a JSON object on standard error.

## Options

`--port PORT`
: Listen on this port, from 0 to 65535. With 0, the system picks a free port, and the log shows it.

`--name NAME`
: Worker name for Temporal agent launches. Must match `^[a-z][a-z0-9-]{0,62}$` and requires `--temporal-address` and `--temporal-namespace`.

`--temporal-address ADDRESS`
: Address of the Temporal frontend. Required with `--name`.

`--temporal-namespace NAMESPACE`
: Temporal namespace. Required with `--name`.

`--postgres-url URL`
: Accepted and ignored. `afakt` still rejects a URL that contains a password.

`--nats-url URL`
: Accepted and ignored, but a URL with credentials is an error.

`--no-user-config`
: Skip the system and user configuration files.

## Exit status

`0`
: The worker stopped after an interrupt or a termination signal.

`1`
: The worker couldn't start, or it failed. If `afakt-worker` is missing, install the full release again.

## Examples

Start a worker that serves its health checks on a port that the system picks:

```sh
afakt worker start --port 0
```

## Environment

An option takes precedence over its variable, and a variable takes precedence over the configuration files.

`AFAKT_SERVER_PORT`
: The port, from 0 to 65535, like `--port`.

`AFAKT_TEMPORAL_ADDRESS`, `AFAKT_TEMPORAL_NAMESPACE`
: The Temporal frontend address and namespace, like `--temporal-address` and `--temporal-namespace`. Required with `--name`.

`AFAKT_POSTGRES_URL`
: Accepted and ignored, like `--postgres-url`.

`AFAKT_POSTGRES_PASSWORD_FILE`
: Accepted and ignored.

`AFAKT_NATS_URL`
: Accepted and ignored, like `--nats-url`.

`AFAKT_NATS_CREDENTIALS_FILE`
: Accepted and ignored.

`AFAKT_CONFIG`
: One configuration file to read in place of all the others. It must exist.

`AFAKT_NO_USER_CONFIG`
: Set it to `true` to skip the system and user configuration files, like `--no-user-config`.

`XDG_CONFIG_DIRS`, `XDG_CONFIG_HOME`
: Where to find the system and user configuration files on Linux. Windows ignores both variables. See [afakt.toml(5)](afakt.toml.5.md#files).

## Files

[afakt.toml(5)](afakt.toml.5.md) describes the configuration files that the worker reads.

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-server-start(1)](afakt-server-start.1.md), [afakt.toml(5)](afakt.toml.5.md)
