---
type: CLI Reference
title: afakt-server-start(1)
sidebar:
  label: afakt server start
  order: 3
description: Start the afakt server and run it until it's stopped.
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

# afakt-server-start(1)

## Name

afakt-server-start - start the afakt server

## Synopsis

```text
afakt server start [--port PORT] [--temporal-address ADDRESS]
                   [--temporal-namespace NAMESPACE] [--postgres-url URL]
                   [--postgres-direct-url URL] [--nats-url URL]
                   [--no-user-config]
```

## Description

Starts the server and runs it in the foreground until you interrupt it or it gets a termination signal. It listens on `127.0.0.1`, port 8080 unless you choose another.

Only one server can use a database at a time. At startup, the server takes a lock on the database (a `.lock` file beside the SQLite file, or a session advisory lock on PostgreSQL), runs secret recovery, and checks the lock at intervals while running. A second server exits with `server-already-running`, and a server that loses its lock exits with `server-lock-lost`. It can take 20 seconds to notice a lost lock, when the check waits out its time limit, and then it shuts down as it does on an interrupt. If the secret store can't be reached during recovery, the server logs a warning and continues.

You can run the server on its own. Unless the options below name other services, it uses a built-in Temporal service, message bus, and database. That database is in memory, so stopping the server erases it, unless you set `AFAKT_STORAGE_ASSETS` or, on Linux, `storage.assets` or `STATE_DIRECTORY`.

The lock on PostgreSQL needs a connection without a connection pooler, such as PgBouncer. If `--postgres-url` leads through a pooler, set `--postgres-direct-url` to reach the same database and schema directly, and the server takes its lock there. Without it, the server takes no lock and leaves secrets unavailable: it doesn't clean up after an interrupted write, and it doesn't keep a second server off the database. It logs one warning that names `AFAKT_POSTGRES_DIRECT_URL`, and does everything else as usual.

With `--postgres-url`, the server brings the database up to date before it listens. Only the server changes the database's schema. It waits up to one minute for the database, or for another server that's updating it, and then exits. It also exits if a newer `afakt` updated the database, or if an earlier update failed. The error then says what to do.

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

`--postgres-direct-url URL`
: Take the server's lock over this address, which reaches the database of `--postgres-url` without a pooler. The server refuses to start if this address leads through a pooler. It has no effect without `--postgres-url`. `afakt` rejects a URL that contains a password.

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

`AFAKT_SERVER_PORT`
: The port, from 0 to 65535, like `--port`.

`AFAKT_TEMPORAL_ADDRESS`, `AFAKT_TEMPORAL_NAMESPACE`
: The Temporal service, like `--temporal-address` and `--temporal-namespace`.

`AFAKT_POSTGRES_URL`
: The PostgreSQL database, like `--postgres-url`. Unlike the option, the variable accepts a URL that contains a password. Use `AFAKT_POSTGRES_PASSWORD_FILE` to keep the password out of the environment.

`AFAKT_POSTGRES_DIRECT_URL`
: The direct address of the database, like `--postgres-direct-url`. It accepts a URL that contains a password, as `AFAKT_POSTGRES_URL` does.

`AFAKT_POSTGRES_PASSWORD_FILE`
: A file that contains the PostgreSQL password. It replaces any password in `AFAKT_POSTGRES_URL` and `AFAKT_POSTGRES_DIRECT_URL`.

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

`AFAKT_WEBHOOKS_GITHUB_SECRET_FILE`
: The path to a protected file containing the secret that signs GitHub webhooks sent to `/webhooks/github`. The server reads the file at startup and removes one trailing line break (LF or CRLF). Without a secret, the server rejects every webhook with status 401.

`AFAKT_STORAGE_ASSETS`
: An absolute path to a folder. The server keeps its built-in database there, in `run/server.db`. On a Mac, the variable also turns on the server's support for workloads.

`STATE_DIRECTORY`
: On Linux, the server uses the first directory that systemd supplies here for `server.db` unless you set `AFAKT_STORAGE_ASSETS` or `storage.assets`. On Linux, the server refuses to use a database folder owned by another user. It sets permissions on its own folder to `0700` and warns if it changes them.

`LOGS_DIRECTORY`
: On Linux, afakt uses the first log directory that systemd supplies. Logs default to the state directory.

`RUNTIME_DIRECTORY`, `XDG_RUNTIME_DIR`
: On Linux, afakt uses the first runtime directory that systemd supplies for sockets. Otherwise it uses `$XDG_RUNTIME_DIR/afakt/`. If neither variable supplies an absolute path, afakt uses a private `run/` folder under the state directory.

`AFAKT_LINK_STUB`
: The address of a service that receives the worker's outbound connections to `pass.test`. The server drops connections to any other name. Setting it makes the server listen for a worker on a free port of `127.0.0.1`. The log shows the address. The server then also needs the three files below.

`AFAKT_LINK_CERT`, `AFAKT_LINK_KEY`
: The server's certificate and private key, for Transport Layer Security (TLS).

`AFAKT_LINK_CA`
: The certificate authority that signed the worker's certificate.

## Files

[afakt.toml(5)](afakt.toml.5.md) describes the configuration files that the server reads.

## See also

[afakt-server(1)](afakt-server.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md), [afakt.toml(5)](afakt.toml.5.md)
