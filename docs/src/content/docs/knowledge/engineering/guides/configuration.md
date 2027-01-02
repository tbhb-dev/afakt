---
type: Guide
title: Configuration folders and environment names
description: The numbers of the configuration layers, the folders on Linux and Windows, the environment variables, and the golden files that are still to come.
x-afakt-id: 01mamhckakeh9bfpd58f040taq
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T18:00:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      surface: sdk-cli
      at: "2026-12-24T05:37:04Z"
---

# Configuration folders and environment names

The [configuration rules](../../../../../rules/engineering/configuration.yaml) say what each source of a setting can do. This page has the lists that they refer to.

## Layers

A client reads eight layers in this order, and a later value replaces an earlier one:

1. Defaults in the program
2. System file
3. User file
4. Committed repository file
5. Repository-local file, for every worktree
6. File of one worktree
7. Environment
8. Flags that somebody typed

A server or worker reads only layers 1, 2, 3, 7, and 8 (`configuration-031`).

## Linux directories

Ignore a relative path in an `XDG_*` variable. Create missing directories with mode `0700`. An explicit `storage.assets` selects the workload directory. Rule `configuration-013` still applies.

| Contents | Directory | Default |
| --- | --- | --- |
| User configuration and contexts | `$XDG_CONFIG_HOME/afakt` | `~/.config/afakt` |
| Data, including workload disks | `$XDG_DATA_HOME/afakt` | `~/.local/share/afakt` |
| History and logs | `$XDG_STATE_HOME/afakt` | `~/.local/state/afakt` |
| Cached images | `$XDG_CACHE_HOME/afakt` | `~/.cache/afakt` |
| Sockets | `$XDG_RUNTIME_DIR/afakt` | The `run` subdirectory of the state directory |

For a systemd service, use the directories the unit supplies in `STATE_DIRECTORY`, `LOGS_DIRECTORY`, and `RUNTIME_DIRECTORY` for state, logs, and sockets, respectively. Without a log directory, logs follow the state directory. When neither runtime variable supplies an absolute path, put sockets in the `run` subdirectory of the state directory, with mode `0700` and without a warning. Limit Linux socket paths to 107 bytes. A unit can select `/var/lib/afakt` and `/var/log/afakt` for state and logs.

## Windows folders

In `configuration-003`, `configuration-004`, `configuration-038`, and `configuration-039`, Windows paths denote known folders. Call `SHGetKnownFolderPath` with `FOLDERID_ProgramData`, `FOLDERID_RoamingAppData`, and `FOLDERID_LocalAppData` respectively. Ignore the corresponding environment variables and all `XDG_*` variables. A roaming profile can point to a network share. Keep the defaults for disks under `FOLDERID_LocalAppData`. Explicit paths in `AFAKT_CONFIG` and `storage.assets` take precedence.

## Environment names

The first column lists the names that afakt reads on `main`. `None` means it doesn't read that name today. All other columns describe the registry. A new name replaces the old one [without an alias](../../../../../../../AGENTS.md#changes).

In a key binding, uppercase the key, replace each dot with `_`, and add the prefix `AFAKT_`. Append `_FILE` for a secret file.

A key binding supplies a setting, a loader control guides the selection of a file or path, and a command override applies to a command without a file key. An entry of the kind run environment passes from afakt to a workload or build and never supplies process configuration.

A variable for a list separates its entries with commas, without spaces, and replaces the whole list. Today, that's `AFAKT_SERVER_UNAUTHENTICATED_BINDS`.

A `_FILE` binding supplies a path. The loader checks that the file exists. For the GitHub webhook, it can also be a store reference. In `secret:NAME`, `NAME` identifies a secret through the secret store port. Each host selects the adapter, and the first one uses the operating system's keychain.

For the client, a changed flag takes precedence over `AFAKT_SERVER` for the URL or `AFAKT_TOKEN` for the token. Each variable takes precedence over the corresponding value in the selected context. The server uses the `AFAKT_SERVER_*` bindings for its own settings. Discovery ignores `GIT_COMMON_DIR`, `GIT_DIR`, and `GIT_WORK_TREE` under `configuration-012`.

| Name on `main` | Target name | Kind | Owner | Key or use | Raw secret and reason |
| --- | --- | --- | --- | --- | --- |
| None | `AFAKT_ACCESSIBLE` | Key binding | Client | `accessible` | No |
| None | `AFAKT_BROWSER` | Key binding | Client | `browser` | No |
| None | `AFAKT_CONTEXT` | Key binding | Client | `context` | No |
| None | `AFAKT_DEBUG` | Key binding | Client | `debug` | No |
| `AFAKT_OUTPUT` | `AFAKT_OUTPUT` | Key binding | Client | `output` | No |
| None | `AFAKT_PAGER` | Key binding | Client | `pager` | No |
| `AFAKT_SERVER_API_ADDRESS` | `AFAKT_SERVER_API_ADDRESS` | Key binding | Server | `server.api_address` | No |
| None | `AFAKT_SERVER_MODE` | Key binding | Server | `server.mode` | No |
| `AFAKT_SERVER_PORT` | `AFAKT_SERVER_PORT` | Key binding | Server | `server.port` | No |
| None | `AFAKT_SERVER_SOCKET` | Key binding | Server | `server.socket` | No |
| `AFAKT_SERVER_UNAUTHENTICATED_BINDS` | `AFAKT_SERVER_UNAUTHENTICATED_BINDS` | Key binding | Server | `server.unauthenticated_binds` | No |
| `AFAKT_TEMPORAL_ADDRESS` | `AFAKT_TEMPORAL_ADDRESS` | Key binding | Server and worker | `temporal.address` | No |
| `AFAKT_TEMPORAL_NAMESPACE` | `AFAKT_TEMPORAL_NAMESPACE` | Key binding | Server and worker | `temporal.namespace` | No |
| `AFAKT_POSTGRES_PASSWORD_FILE` | `AFAKT_POSTGRES_PASSWORD_FILE` | Key binding | Server | `postgres.password` | No |
| `AFAKT_POSTGRES_URL` | `AFAKT_POSTGRES_URL` | Key binding | Server | `postgres.url` | No |
| `AFAKT_POSTGRES_DIRECT_URL` | `AFAKT_POSTGRES_DIRECT_URL` | Key binding | Server | `postgres.direct_url` | No |
| `AFAKT_NATS_CREDENTIALS_FILE` | `AFAKT_NATS_CREDENTIALS_FILE` | Key binding | Server and worker | `nats.credentials` | No |
| `AFAKT_SECRET_KEY_FILE` | `AFAKT_SECRET_KEY_FILE` | Key binding | Server | `secrets.key` | No |
| `AFAKT_NATS_URL` | `AFAKT_NATS_URL` | Key binding | Server and worker | `nats.url` | No |
| `AFAKT_STORAGE_ASSETS` | `AFAKT_STORAGE_ASSETS` | Key binding | Client and server | `storage.assets` | No |
| `AFAKT_WEBHOOKS_GITHUB_SECRET_FILE` | `AFAKT_WEBHOOKS_GITHUB_SECRET_FILE` | Key binding | Server | `webhooks.github.secret` | No |
| `AFAKT_CONFIG` | `AFAKT_CONFIG` | Loader control | Loader | Replacement file | No |
| `AFAKT_NO_USER_CONFIG` | `AFAKT_NO_USER_CONFIG` | Loader control | Loader | Skip system and user files | No |
| `HOME` | `HOME` | Loader control | Loader | Home directory. On macOS, local workloads require an absolute path. The default data folder is `$HOME/Library/Application Support/dev.afakt/`. | No |
| `XDG_CONFIG_DIRS` | `XDG_CONFIG_DIRS` | Loader control | Loader | System configuration search path | No |
| `XDG_CONFIG_HOME` | `XDG_CONFIG_HOME` | Loader control | Loader | User configuration directory | No |
| `XDG_DATA_HOME` | `XDG_DATA_HOME` | Loader control | Loader | User data directory | No |
| `XDG_CACHE_HOME` | `XDG_CACHE_HOME` | Loader control | Loader | User cache directory | No |
| `XDG_RUNTIME_DIR` | `XDG_RUNTIME_DIR` | Loader control | Loader | User runtime directory | No |
| `STATE_DIRECTORY` | `STATE_DIRECTORY` | Loader control | Loader | Service state directory | No |
| `LOGS_DIRECTORY` | `LOGS_DIRECTORY` | Loader control | Loader | Service log directory | No |
| `RUNTIME_DIRECTORY` | `RUNTIME_DIRECTORY` | Loader control | Loader | Service runtime directory | No |
| `XDG_STATE_HOME` | `XDG_STATE_HOME` | Loader control | Loader | Local state directory | No |
| `TMPDIR` | `TMPDIR` | Loader control | Loader | Temporary directory for the virtual machine | No |
| None | `AFAKT_SERVER` | Command override | Client | Target server URL | No |
| None | `AFAKT_TOKEN` | Command override | Client | Authentication token | Yes, CI callers may lack a shared file system |
| None | `AFAKT_ALLOW_ELEVATED` | Command override | Client | Permission to run with elevated privileges | No |
| `AI_AGENT` | `AI_AGENT` | Command override | `af` client | Agent output mode | No |
| `CLAUDECODE` | `CLAUDECODE` | Command override | `af` client | Agent output mode | No |
| `CODEX_THREAD_ID` | `CODEX_THREAD_ID` | Command override | `af` client | Agent output mode | No |
| `BUILD_WORKING_DIRECTORY` | `BUILD_WORKING_DIRECTORY` | Command override | `af` client | Folder where somebody typed `bazelisk run` | No |
| `TERM` | `TERM` | Command override | Workload shell command | Terminal type | No |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `OTEL_EXPORTER_OTLP_ENDPOINT` | Command override | Client, server, and worker | Collector that gets all telemetry instead (`observability-004`). Today only the client's local workloads use it | No |
| None | `AFAKT_OUTPUT_DIR` | Run environment | Workload runner | Output directory | No |
| None | `AFAKT_COMMIT` | Run environment | Build runner | Source revision | No |

## Golden files to come

The registry, its lint test, and the golden files don't exist yet. They come with the work on tbhb-dev/afakt#569. Until then, a rule cites a test that already runs, or says what to look at.

- **Setup:** each golden file runs in a hermetic home with its own environment and scratch worktrees. It has a distinct value for one repository-safe key in each layer, and records the value, the layer, and the normalized source.
- **Precedence:** without the higher layer of an adjacent pair, the origin of the lower one comes back. The cases run for each process, with conflicting values in layers 4 to 6 that only the client sees.
- **Registry lint test:** it rejects environment reads outside the loader and reads of names that the registry doesn't have. It also rejects unregistered `AFAKT_*` literals in Go source outside tests. It compares each entry with the table for a unique name, kind, and owner.
- **Secrets:** the cases try raw secrets in configuration files and in the environment, including the `AFAKT_TOKEN` exception. Credentials in a URL fail even when a later layer replaces it.
