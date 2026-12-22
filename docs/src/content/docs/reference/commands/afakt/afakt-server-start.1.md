---
type: CLI Reference
title: afakt-server-start(1)
sidebar:
  label: afakt server start
  order: 3
description: Start the afakt server and run it until it's stopped.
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

# afakt-server-start(1)

## Name

afakt-server-start - start the afakt server

## Synopsis

```text
afakt server start [--port PORT] [--temporal-address ADDRESS]
                   [--temporal-namespace NAMESPACE] [--postgres-url URL]
                   [--nats-url URL] [--no-user-config]
```

## Description

Starts the server and runs it in the foreground until you interrupt it or it gets a termination signal. It listens on `127.0.0.1`, port 8080 unless you choose another.

You can run the server on its own. Unless the options below name other services, it uses a built-in Temporal service, message bus, and database. That database is in memory, so stopping the server erases it.

Log entries go to standard error, one JSON object per line. The `listening` entry shows the address.

`GET /readyz` returns status 200 when the server is ready.

The `afakt workload` commands don't use the server yet. They run workloads on this computer with `--local`.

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
: The server stopped after an interrupt or a termination signal.

`1`
: The server couldn't start, or it failed.

## Examples

Start the server on another port:

```sh
afakt server start --port 9090
```

Check that it's ready:

```sh
curl --fail http://127.0.0.1:9090/readyz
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

[afakt-server(1)](afakt-server.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md)
