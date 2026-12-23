---
type: CLI Reference
title: afakt-worker-start(1)
sidebar:
  label: afakt worker start
  order: 5
description: Start the afakt worker and run it until it's stopped.
tags: [afakt, cli]
status: stable
updated: "2026-12-23"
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

With `--postgres-url`, the worker reads the database's version before it does anything else, and never changes the database. If the database is older than the worker, empty, or out of reach, the worker waits up to one minute for the server, then exits. It doesn't answer health checks while it waits. If the database is newer than the worker, or an update of it failed, the worker exits at once. Each error says what to do.

The worker writes its log to standard error, one JSON object per line.

## Stopping

On an interrupt or a termination signal, the worker takes no new tasks and gives the running ones up to 45 seconds to finish. It then cancels the rest, which fails them so that Temporal retries them, on this worker or another, as their retry policy says. It exits after the last task has ended. A task that's still running 10 seconds after its cancellation ends with the process, and Temporal retries it only after the task's timeout. A second signal ends the worker at once.

On Windows, the signal is Ctrl+C or Ctrl+Break, which is also what the Windows service sends.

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
: The worker couldn't start, or it failed, or a task ignored its cancellation during a stop. A second signal ends the process without a status of its own.

## Examples

Start a worker that takes tasks from a Temporal service on this computer:

```sh
afakt worker start --temporal-address 127.0.0.1:7233 --temporal-namespace default
```

## Environment

An option takes precedence over its variable, and a variable takes precedence over the configuration files.

`AFAKT_SERVER_PORT`
: The port, from 0 to 65535, like `--port`.

`AFAKT_TEMPORAL_ADDRESS`, `AFAKT_TEMPORAL_NAMESPACE`
: The Temporal service, like `--temporal-address` and `--temporal-namespace`.

`AFAKT_POSTGRES_URL`
: The PostgreSQL database, like `--postgres-url`. Unlike the option, the variable accepts a URL that contains a password. Use `AFAKT_POSTGRES_PASSWORD_FILE` to keep the password out of the environment.

`AFAKT_POSTGRES_PASSWORD_FILE`
: A file that contains the PostgreSQL password. It replaces any password in the URL.

`AFAKT_NATS_URL`
: The NATS server, like `--nats-url`. Unlike the option, the variable accepts a URL that contains credentials. Use `AFAKT_NATS_CREDENTIALS_FILE` to keep them out of the environment.

`AFAKT_NATS_CREDENTIALS_FILE`
: A NATS credentials file.

`AFAKT_CONFIG`
: One configuration file to read in place of all the others. It must exist.

`AFAKT_NO_USER_CONFIG`
: Set it to `true` to skip the system and user configuration files, like `--no-user-config`.

`XDG_CONFIG_DIRS`, `XDG_CONFIG_HOME`
: Where to find the system and user configuration files on Linux. Windows ignores both variables. See [afakt.toml(5)](afakt.toml.5.md#files).

`AFAKT_LINK_ADDRESS`
: The address of the server's worker link. When you set it, the worker connects there as it starts. The worker then also needs the three files below.

`AFAKT_LINK_CERT`, `AFAKT_LINK_KEY`
: The worker's certificate and private key, for Transport Layer Security (TLS).

`AFAKT_LINK_CA`
: The certificate authority that signed the server's certificate.

## Files

[afakt.toml(5)](afakt.toml.5.md) describes the configuration files that the worker reads.

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-server-start(1)](afakt-server-start.1.md), [afakt.toml(5)](afakt.toml.5.md)
