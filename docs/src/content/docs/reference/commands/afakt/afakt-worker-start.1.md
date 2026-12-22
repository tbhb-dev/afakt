---
type: CLI Reference
title: afakt-worker-start(1)
sidebar:
  label: afakt worker start
  order: 5
description: Start the afakt worker and run it until it's stopped.
tags: [afakt, cli]
status: stable
updated: "2026-12-22"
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
afakt worker start [--port PORT] [--temporal-address ADDRESS]
                   [--temporal-namespace NAMESPACE] [--postgres-url URL]
                   [--nats-url URL] [--no-user-config]
```

## Description

Starts the worker and runs it in the foreground until you interrupt it or it gets a termination signal. It serves its health checks on port 8081 unless you choose another.

With `--temporal-address`, the worker takes tasks from that Temporal service. Without it, the worker only answers health checks. The worker doesn't run workloads yet.

The worker writes its log to standard error, one JSON object per line.

## Options

`--port PORT`
: Listen on this port, from 0 to 65535. With 0, the system picks a free port, and the log shows it.

`--temporal-address ADDRESS`
: Use the Temporal service at this address.

`--temporal-namespace NAMESPACE`
: Use this Temporal namespace.

`--postgres-url URL`
: Use this PostgreSQL database. `afakt` rejects a URL that contains a password.

`--nats-url URL`
: Use this NATS server. `afakt` rejects a URL that contains credentials.

`--no-user-config`
: Skip the system and user configuration files.

## Exit status

`0`
: The worker stopped after an interrupt or a termination signal.

`1`
: The worker couldn't start, or it failed.

## Examples

Start a worker that takes tasks from a Temporal service on this computer:

```sh
afakt worker start --temporal-address 127.0.0.1:7233 --temporal-namespace default
```

## Environment

An option takes precedence over its variable, and a variable takes precedence over the configuration files.

`AFAKT_PORT`
: The port, like `--port`.

`AFAKT_TEMPORAL_ADDRESS`, `AFAKT_TEMPORAL_NAMESPACE`
: The Temporal service, like the options.

`AFAKT_POSTGRES_URL`, `AFAKT_NATS_URL`
: The database and message bus, like the options.

`AFAKT_POSTGRES_PASSWORD_FILE`
: A file that contains the PostgreSQL password.

`AFAKT_NATS_CREDS_FILE`
: A file that contains the NATS credentials.

`AFAKT_CONFIG`
: One configuration file to read in place of all the others. It must exist.

`AFAKT_NO_USER_CONFIG`
: Set it to `true` to skip the system and user files, like `--no-user-config`.

## Files

`afakt` reads these TOML files in order, and a later file overrides an earlier one. It skips a missing file.

`/etc/xdg/afakt/config.toml`
: The system file. The first absolute path in `XDG_CONFIG_DIRS` replaces `/etc/xdg`.

`~/.config/afakt/config.toml`
: The user file. An absolute `XDG_CONFIG_HOME` replaces `~/.config`.

`.afakt/config.toml`
: The file committed at the root of the current Git repository. It can set only `port`.

`afakt/config.toml`
: In the Git directory: settings for every worktree of the repository, kept out of its commits.

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-server-start(1)](afakt-server-start.1.md)
