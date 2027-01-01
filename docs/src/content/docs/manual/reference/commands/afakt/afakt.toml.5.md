---
type: Reference
title: afakt.toml(5)
sidebar:
  label: afakt.toml
  order: 8
description: The configuration files that the afakt server and worker read.
tags: [afakt, cli, configuration]
status: stable
updated: "2026-12-30"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T17:00:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt.toml(5)

## Name

afakt.toml - configuration files for afakt

## Synopsis

```text
/Library/Application Support/dev.afakt/config.toml
~/Library/Application Support/dev.afakt/config.toml
/etc/xdg/afakt/config.toml
%ProgramData%\afakt\config.toml
%APPDATA%\afakt\config.toml
~/.config/afakt/config.toml
.afakt/config.toml
.git/afakt/config.toml
GIT_DIR/afakt/config.worktree.toml
```

## Description

[`afakt server start`](afakt-server-start.1.md) and [`afakt worker start`](afakt-worker-start.1.md) read their settings from these TOML files. Every file is optional.

`afakt` reads the files in the order below, and a later file overrides an earlier one key by key. Environment variables override the files, and options override both.

An unknown key is an error, and so is a value of the wrong type.

## Files

On Windows, the system and user files are `%ProgramData%\afakt\config.toml` and `%APPDATA%\afakt\config.toml`, in that order. The second file follows your roaming profile. `afakt` asks Windows for both locations through its known-folder API. If a required lookup fails, `afakt` reports the folder name. A service that skips these files doesn't look up their known folders. Windows also ignores `XDG_CONFIG_DIRS` and `XDG_CONFIG_HOME`. The Windows worker installer makes the system file readable by all local users. Keep credentials out of it.

`/Library/Application Support/dev.afakt/config.toml`
: The system file on macOS.

`~/Library/Application Support/dev.afakt/config.toml`
: The user file on macOS. Reading this layer requires an absolute `HOME`. On a Mac, afakt ignores all `XDG_*` variables.

`/etc/xdg/afakt/config.toml`
: The default system file on Linux. On Linux, `afakt` looks for `afakt/config.toml` in every absolute directory in `XDG_CONFIG_DIRS`. A key comes from the first directory that supplies it. With no absolute entries, it uses `/etc/xdg`.

`~/.config/afakt/config.toml`
: The user file on Linux. An absolute `XDG_CONFIG_HOME` replaces `~/.config`.

`.afakt/config.toml`
: The file at the root of the current Git repository, for settings to commit. It can set only `port`. The server and worker refuse to start if this file or its folder is a symbolic link.

`.git/afakt/config.toml`
: Settings for the repository on this computer, shared by its worktrees.

`GIT_DIR/afakt/config.worktree.toml`
: Settings for one worktree. `GIT_DIR` is the directory that `git rev-parse --git-dir` prints in that worktree.

`AFAKT_CONFIG` names one file to read in place of these. `--no-user-config` and `AFAKT_NO_USER_CONFIG` skip the system and user files.

## Keys

`port`
: A port to listen on, from 0 to 65535. With 0, the system picks a free port. The default is 8080 for the server and 8081 for the worker. If both run on one computer and listen on the same address, any other number here gives them the same port, and the second one can't start. Give one of them its own port with `--port` or `AFAKT_SERVER_PORT`.

`temporal_address`, `temporal_namespace`
: The Temporal service to use, and the namespace in it. A named worker requires both, and an unnamed worker ignores them.

`postgres_url`
: The PostgreSQL database to use. It can contain a password, but `AFAKT_POSTGRES_PASSWORD_FILE` keeps the password out of this file. The worker ignores this key.

`postgres_direct_url`
: The same database, reached without a connection pooler. Only the server uses it, for its lock. See [afakt-server-start(1)](afakt-server-start.1.md#description).

`nats_url`
: Which NATS server to use. This URL can also contain credentials, but `AFAKT_NATS_CREDENTIALS_FILE` keeps them out of this file. The worker ignores this key.

## The storage table

`assets`
: The workload data folder. On macOS, it defaults to `~/Library/Application Support/dev.afakt/`, and local workloads require an absolute `HOME` even when you set this folder. On Linux, set an absolute path. Set this key only in a private file. The server on Linux stores its built-in database in `run/server.db` under the folder you set. A Mac keeps that database in `~/Library/Application Support/dev.afakt/run/server.db`, and only `AFAKT_STORAGE_ASSETS` moves it, not this key. [afakt-server-start(1)](afakt-server-start.1.md#files) says how to delete it. `AFAKT_STORAGE_ASSETS` takes precedence over this key. See [afakt-workload(1)](afakt-workload.1.md#files). On Windows, the loader accepts a folder for workload data. Windows services don't need a default folder for workload data, and Windows workload commands don't use the one you set yet.

## The worker table

In `[worker]`, you set aside processors and memory of a worker's host that workloads don't get. A named worker takes this reserve off what the host has, and reports the rest as its room for workloads, never less than zero. afakt doesn't yet use that room to place launches.

`reserved_memory`
: The memory to keep, as a whole number with `B`, `KiB`, `MiB`, `GiB`, or `TiB`, such as `"16GiB"`. The default is `"8GiB"`, which leaves a computer with 8 GiB of memory without any for workloads.

`reserved_cpus`
: The processors to keep, from 0 to 65535. The default is 0.

Committed files under `.afakt/` can't set this table. For any other value, the error gives the key, also in a program that doesn't use the table. Restart a worker after a change.

## The server table

The `[server]` table sets where the server listens. With `web_origin`, the server also has a [web UI](#the-web-ui) on a listener of its own, and with `webhook_address`, one for [GitHub's webhooks](afakt-server-start.1.md#description). The variables [`AFAKT_SERVER_API_ADDRESS` and `AFAKT_SERVER_UNAUTHENTICATED_BINDS`](afakt-server-start.1.md#environment) replace `api_address` and `unauthenticated_binds`.

`api_address`
: An IP address for the API, `127.0.0.1` by default.

`socket`
: An absolute path to a Unix socket that serves the same API, and the [routes for secrets and the server's status](afakt-server-start.1.md#description). On a Mac, the default is `~/Library/Application Support/dev.afakt/run/server.sock`, and [afakt-server-start(1)](afakt-server-start.1.md#files) says when there's none. On Linux and Windows, there's no socket without this key. The path can take at most 107 bytes on Linux and Windows, and 103 on a Mac. On Linux and a Mac, only your user can open the socket.

`unauthenticated_binds`
: The addresses that the server may listen on, since it has no sign-in. An entry is `loopback`, `unix`, `100.64.0.0/10`, an IP address, or `interface:NAME`. The first three are the default. Without `unix`, the server has no default socket and none for model requests, and it refuses to start if `socket` has a path. Whatever the list says, the server refuses a public address. The list covers `web_addresses` and `webhook_address` too.

`web_origin`
: The address that people open for the web UI, such as `https://afakt.example.com` or `http://afakt.localhost:8082`. It has `http` or `https`, a host, and an optional port. A path, even only `/`, is an error. Write it as a browser does: in lowercase, and without port 80 for `http` or 443 for `https`. With `http`, use a name that ends in `localhost`. For any other name, browsers only send the header that the [web UI](#the-web-ui) needs over `https`. Without this key, which is the default, the server doesn't listen for a web UI.

`web_addresses`
: The IP addresses that the web UI listens on, `["127.0.0.1", "::1"]` by default. The server opens each of them or doesn't start.

`web_port`
: The port of those addresses, 8082 by default. It can differ from the port in `web_origin`, for example behind an ingress gateway.

`webhook_address`
: An IP address where the server listens for [GitHub's webhooks](afakt-server-start.1.md#description), such as `127.0.0.1` for a tunnel on the same computer. The key is unset by default, and the server then has no listener for webhooks. `unauthenticated_binds` has to allow the address.

`webhook_port`
: The port of that address, 8084 by default. With 0, the system picks a free port.

## Authenticated listeners in afakt-server-next

`afakt-server-next` is the server of the new program tree. Its own `[server]` table has the settings of the address for workers, of the address for supervisors and proxies, and of the address for `af`, and each key has a flag and a variable that replace it. Today's `afakt server` doesn't read these keys.

`trust_domain`
: Which name each identity has, such as `prod.example.com`, in lowercase. A scheme or a path is an error. Without this key, the server makes a name from the database's ID. A database never changes its name, so with another one the server doesn't start. Flag: `--trust-domain`. Variable: `AFAKT_NEXT_SERVER_TRUST_DOMAIN`.

`worker_api_origin`
: Where workers reach the server, such as `https://worker-api.example.com:8443`. Write `https`, a host, and perhaps a port. A path, even only `/`, is an error. A person gets this address inside the string that they paste on a worker's computer. By default, the key is unset, so there's no worker API. Set it together with `workload_api_origin`, because with only one of the two, the server doesn't start. A failing authority or listener then stops the server's start too. Flag: `--worker-api-origin`. Variable: `AFAKT_NEXT_SERVER_WORKER_API_ORIGIN`.

`worker_api_addresses`
: Which IP addresses the worker API listens on, `["127.0.0.1", "::1"]` by default. You can use an address that others reach, because each request needs a proof. Flag: `--worker-api-address`, once for each. Variable: `AFAKT_NEXT_SERVER_WORKER_API_ADDRESSES`, with commas between them.

`worker_api_port`
: Which port those addresses use, 9440 by default. With 0, the system picks a free one. Flag: `--worker-api-port`. Variable: `AFAKT_NEXT_SERVER_WORKER_API_PORT`.

`workload_api_origin`
: Where supervisors and proxies reach the server, such as `https://workload-api.example.com:8444`, in the same form as `worker_api_origin`. A worker gets it from the server and passes it on. By default, the key is unset. Set it together with `worker_api_origin`: a worker without a workload API could join and never run anything. Flag: `--workload-api-origin`. Variable: `AFAKT_NEXT_SERVER_WORKLOAD_API_ORIGIN`.

`workload_api_addresses`
: The IP addresses for supervisors and proxies, set like `worker_api_addresses`. Anybody who reaches one of them with a stolen token can use it until it ends. Flag: `--workload-api-address`. Variable: `AFAKT_NEXT_SERVER_WORKLOAD_API_ADDRESSES`.

`workload_api_port`
: The port of the workload API, 9441 by default. A 0 works as it does for `worker_api_port`. Flag: `--workload-api-port`. Variable: `AFAKT_NEXT_SERVER_WORKLOAD_API_PORT`.

`af_api_origin`
: Where `af` on another computer reaches the server, such as `https://af-api.example.com:9442`, in the same form as `worker_api_origin`. A person gets this address inside the string that signs `af` in. Set it to open the `af` API and enable creation of sign-in tokens. A sign-in token proves a login, and an `af` SPIFFE certificate proves each later request. The server terminates Transport Layer Security itself. Flag: `--af-api-origin`. Variable: `AFAKT_NEXT_SERVER_AF_API_ORIGIN`.

`af_api_addresses`
: Which IP addresses the `af` API listens on, `["127.0.0.1", "::1"]` by default. Use addresses on a private network. Flag: `--af-api-address`, once for each. Variable: `AFAKT_NEXT_SERVER_AF_API_ADDRESSES`, with commas between them.

`af_api_port`
: The listener uses port 9442 by default. Set this key to `0` to let the operating system choose. Flag: `--af-api-port`. Variable: `AFAKT_NEXT_SERVER_AF_API_PORT`.

## The web UI

The address shows afakt's web app, which has no screens yet. The app is inside `afakt-server`, so both always have the same version. There's no sign-in, so anyone who can reach the addresses can open it.

`GET` gets the page at every path, except for the page's own files below `/assets/`. Browsers keep those for a year, because a new version of a file gets a new name. Any other method gets status 405. No route of the API answers here: every path below `/api/` gets status 404, and so does one below `/assets/` that isn't a file of the page.

A request gets status 403 if its `Host` isn't the host and port of `web_origin`, or if it has an `Origin` other than `web_origin`. Below `/api/`, so does a request without `Sec-Fetch-Site: same-origin`. Such checks protect against other web pages in your browser. Since a program can send any header, only the listening address keeps programs out.

A gateway in front has to pass `Host` on unchanged. The listener never reads `X-Forwarded-*` headers.

## Examples

Run the server on another port, and serve the API on a socket too:

```toml
port = 9090

[server]
socket = "/tmp/afakt.sock"
```

Keep 16 GiB of memory and two processors of a worker's host out of its room for workloads:

```toml
[worker]
reserved_memory = "16GiB"
reserved_cpus = 2
```

Serve the web UI at `http://afakt.localhost:8082` on this computer:

```toml
[server]
web_origin = "http://afakt.localhost:8082"
```

## See also

[afakt-server-start(1)](afakt-server-start.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md)
