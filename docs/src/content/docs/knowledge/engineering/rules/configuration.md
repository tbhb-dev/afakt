---
type: Standard
id: configuration
practice: software-development
title: Configuration standard
description: Configuration layers, their permissions, and how the tool reports where a setting came from.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    surface: sdk-cli
    at: "2026-12-24T05:37:04Z"
---

# Configuration standard

## Purpose

Use this standard to explain which input supplied each setting of the command-line tool across hosts and worktrees. A client reads eight layers, while a server or worker reads five. This standard defines what each layer can set and how the tool reports a value's origin.

## Scope

This standard covers macOS, Linux, and Windows. The configuration loader alone reads the environment, flags, and files for the configuration model. Other config packages operate on supplied values. Rule IDs use the prefix `configuration`.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `configuration-001` | `must` | For a client, apply defaults, system file, user file, committed repository file, repository-local file, worktree file, environment, and changed flags in order. For a server or worker, apply only defaults, system file, user file, environment, and changed flags. Later layers win. | Starting a service in a checkout must never let that checkout control the service. | Pull request review and golden file `precedence` for each process |
| `configuration-002` | `must` | Take layer 1 values from the schema embedded in the binary. | A default doesn't depend on the host. | Pull request review and golden file `defaults` |
| `configuration-003` | `must` | Read layer 2 from `SYS/afakt/config.toml`, where `SYS` is the first absolute entry in colon-separated `XDG_CONFIG_DIRS`, or `/etc/xdg` when none is absolute. On Linux, read all absolute entries from last to first so the first entry with a value for a key supplies its value. On macOS, read layer 2 from `/Library/Application Support/dev.afakt/config.toml`. On Windows, use `%ProgramData%\afakt\config.toml` instead. Keep service state in `%ProgramData%\afakt\state` and service logs in `%ProgramData%\afakt\logs`. | Hosts with and without an override find the same file. | Pull request review and golden file `system` |
| `configuration-004` | `must` | Read layer 3 from `$XDG_CONFIG_HOME/afakt/config.toml`, or `$HOME/.config/afakt/config.toml` when `XDG_CONFIG_HOME` is unset, empty, or relative. On Linux, follow the [Linux directories](#linux-directories) table. On macOS, read layer 3 from `~/Library/Application Support/dev.afakt/config.toml`. Default `storage.assets` to `~/Library/Application Support/dev.afakt/`. Keep the server's built-in database in `run/server.db` there. Only `AFAKT_STORAGE_ASSETS` moves that database, to `run/server.db` under the folder it names, and `storage.assets` in a file doesn't. Without `server.socket`, put the server's socket in `run/server.sock` in the default folder, which neither setting moves. Put the socket for supervisors, `link.sock`, beside the database, so that it moves with it. Keep state in its `state/` subfolder, logs in `~/Library/Logs/dev.afakt/`, and the image cache in `~/Library/Caches/dev.afakt/`. Ignore `XDG_*` on macOS. Use `afakt/ID/control` under the temporary directory that macOS assigns to the user so local workload sockets fit the 103-byte path limit. On Windows, read `%APPDATA%\afakt\config.toml` instead and save contexts beside it. Use `%LOCALAPPDATA%\afakt` for workload disks and other data, with `state`, `cache`, and `logs` beneath it. Use named pipes for local connections. | The user file has a predictable location on each system. | Pull request review and golden file `user` |
| `configuration-005` | `must` | Read layer 4 from `ROOT/.afakt/config.toml` and accept only keys explicitly marked safe for repository configuration. | A committed file can't change a setting that nobody reviewed as repository-safe. | Pull request review and golden file `committed` |
| `configuration-006` | `must` | Read layer 5 from `COMMON/afakt/config.toml` so that every worktree of one repository sees it. | One file sets a value for all linked checkouts. | Pull request review and golden file `repository-local` |
| `configuration-007` | `must` | Read layer 6 from `GITDIR/afakt/config.worktree.toml` so that it applies to one worktree. | Each worktree has its own values. | Pull request review and golden file `worktree` |
| `configuration-008` | `must` | Read layer 7 through the binding registered for each environment name and no other, and tell unset, empty, zero, and malformed values apart. | An unregistered or empty variable can't override a setting. | Pull request review and golden file `environment` |
| `configuration-009` | `must` | Read layer 8 from the registered flags that the invocation changed and from no others. | A parser default can't hide a lower layer. | Pull request review and golden file `flags` |
| `configuration-010` | `must` | For clients, pass `load` the worktree root (`ROOT`), absolute Git directory (`GITDIR`), and common directory (`COMMON`), or none, from one walk to the nearest `.git` entry. | Every client command and hook finds the same layers 4 to 6. | Pull request review and golden file `discovery` |
| `configuration-011` | `must` | For clients, skip layers 4 to 6 outside Git or inside a Git directory, and fail on unreadable or invalid Git metadata. | A command reads each repository file from its own place and reports a broken checkout. | Pull request review and golden file `discovery` |
| `configuration-012` | `must` | Ignore `GIT_DIR`, `GIT_WORK_TREE`, and `GIT_COMMON_DIR` during discovery. | An inherited Git override can't move the repository layers. | Pull request review and golden file `discovery` |
| `configuration-013` | `must` | When `AFAKT_CONFIG` is nonempty, use it to replace layers 2 to 6 for a client or layers 2 and 3 for a server or worker. Fail if the file specified by `AFAKT_CONFIG` is missing, unreadable, or invalid. | An isolated run reads the file it names. | Pull request review and golden file `replacement` |
| `configuration-014` | `must` | When `--no-user-config` or `AFAKT_NO_USER_CONFIG` is true, skip only the system and user files (layers 2 and 3) for clients, servers, and workers. A changed flag takes precedence over the variable. | Agent and CI runs get an isolated host configuration. | Pull request review and golden file `skip-user` |
| `configuration-015` | `must` | Reject in layer 4 any secret and any reference to one, including a credential path or nested entry, before merging. | A committed file doesn't store a credential or a pointer to one. | Pull request review and golden file `committed-secret` |
| `configuration-016` | `must` | Give a raw secret no file binding, so that layers 2, 3, 5, and 6 hold credential references and credential paths. | A raw secret stays out of every file on disk. | Pull request review and golden file `file-binding` |
| `configuration-017` | `must` | Treat a replacement file, or its resolved target, inside a checkout as tracked for permissions, even when Git doesn't track it. | A symlink or untracked file can't bypass the committed-layer limits. | Pull request review and golden file `replacement` |
| `configuration-018` | `must` | Reject a symlink redirect in the committed configuration path. | The committed file is the file in the checkout. | Pull request review and golden file `committed` |
| `configuration-019` | `must` | Reject a file that selects another layer. Reject a file that changes its own permissions or supplies process context. | A file can't widen its own authority. | Pull request review and golden file `file-authority` |
| `configuration-020` | `must` | Reject an unknown or forbidden key in every layer, including a key that a later layer shadows. | A bad key stays an error when a later layer overrides it. | Pull request review and golden file `rejection` |
| `configuration-021` | `must` | Merge maps recursively by literal key and replace lists, including with an empty list, and scalars. | The result of a merge follows from the types alone. | Pull request review and golden file `merge` |
| `configuration-022` | `must` | Record the layer and the normalized source for each winning leaf value. | A reader can find the input that supplied any setting. | Pull request review and golden file `origin` |
| `configuration-023` | `must` | Make `config show` report each requested key's value and origin and mask every secret. | Inspection explains a value without exposing a secret. | Pull request review and golden file `show` |
| `configuration-024` | `must` | Make `config check` check offline and report the source, key, and fix for each failure. | A user can correct a file without a service call. | Pull request review and golden file `check` |
| `configuration-025` | `must` | Load the configuration once per work command, and never for help or version. | A command works from one immutable snapshot. | Pull request review and golden file `load-once` |
| `configuration-026` | `must` | Embed one registry in each binary. Give one entry with a kind and an owner to every environment variable that afakt reads or supplies to a run. | A reader can trace each name to the code responsible for it. | Pull request review and registry lint test |
| `configuration-027` | `must` | Route every environment read through the configuration loader. | A direct read can bypass validation and precedence. | Pull request review and registry lint test |
| `configuration-028` | `must` | Accept a secret setting only as a path to a secret file or a store reference (`secret:NAME`). Never accept the secret itself in a configuration file. Linux servers often lack a system keychain, so they usually specify a secret file by path. | Copying a configuration file mustn't copy the secret. | Pull request review and golden file `file-binding` |
| `configuration-029` | `must` | Allow a raw secret in the environment only when the registry marks the name as raw and records why. The first exception is `AFAKT_TOKEN` for CI jobs that can't share a file. | Child processes can inherit credentials from the environment. | Pull request review and golden file `environment` |
| `configuration-030` | `must` | Reject credentials in URL settings in every layer before merging. | A URL can expose credentials wherever the tool displays the setting. | Pull request review and golden file `rejection` |

For rules `configuration-003` and `configuration-004`, Windows paths denote known folders. Call `SHGetKnownFolderPath` with `FOLDERID_ProgramData`, `FOLDERID_RoamingAppData`, and `FOLDERID_LocalAppData` respectively. Ignore the corresponding environment variables and all `XDG_*` variables. A roaming profile can point to a network share. Keep the defaults for disks under `FOLDERID_LocalAppData`. Explicit paths in `AFAKT_CONFIG` and `storage.assets` take precedence.

**Retired IDs (never reused):** none.

### Linux directories

Ignore a relative path in an `XDG_*` variable. Create missing directories with mode `0700`. An explicit `storage.assets` selects the workload directory. Rule `configuration-013` still applies.

| Contents | Directory | Default |
| --- | --- | --- |
| User configuration and contexts | `$XDG_CONFIG_HOME/afakt` | `~/.config/afakt` |
| Data, including workload disks | `$XDG_DATA_HOME/afakt` | `~/.local/share/afakt` |
| History and logs | `$XDG_STATE_HOME/afakt` | `~/.local/state/afakt` |
| Cached images | `$XDG_CACHE_HOME/afakt` | `~/.cache/afakt` |
| Sockets | `$XDG_RUNTIME_DIR/afakt` | The `run` subdirectory of the state directory |

For a systemd service, use the directories the unit supplies in `STATE_DIRECTORY`, `LOGS_DIRECTORY`, and `RUNTIME_DIRECTORY` for state, logs, and sockets, respectively. Without a log directory, logs follow the state directory. When neither runtime variable supplies an absolute path, warn once on first socket use. Limit Linux socket paths to 107 bytes. The unit can select `/var/lib/afakt` and `/var/log/afakt` for state and logs.

## How it's checked

The registry, its lint test, and the new golden files don't exist yet, and come with the work on tbhb-dev/afakt#569.

Each golden file runs in a hermetic home with its own environment and scratch worktrees. It gives every layer a distinct value for one repository-safe key, then saves the value, the layer, and the normalized source. Removing the higher layer of an adjacent pair must bring back the lower layer's origin.

Run the precedence cases for each process. Put conflicting values in layers 4 to 6 and verify that only the client sees them.

The registry lint test must reject environment reads outside the loader and reads of names missing from the registry, as well as unregistered `AFAKT_*` literals in Go source outside tests. Check each registry entry against the table for a unique name, kind, and owner.

Test raw secrets in configuration files and in the environment, including the `AFAKT_TOKEN` exception. Check that credentials in a URL fail even when a later layer replaces it.

### Environment names

The first column lists the names that afakt reads on `main`. `None` means it doesn't read that name today. The remaining columns describe the registry. A new name replaces the old one without an alias.

For a key binding, uppercase the key, replace each dot with `_`, and add the prefix `AFAKT_`. Append `_FILE` for a secret file.

A key binding supplies a setting, a loader control guides the selection of a file or path, and a command override applies to a command without a file key. An entry of the kind run environment passes from afakt to a workload or build and never supplies process configuration.

A `_FILE` binding supplies a path. The loader checks that the file exists and that other users can't read it. The GitHub webhook accepts a path to a file or a store reference. In `secret:NAME`, `NAME` identifies a secret through the secret store port. The host selects the adapter. The first adapter uses the operating system's keychain.

For the client, a changed flag takes precedence over `AFAKT_SERVER` for the URL or `AFAKT_TOKEN` for the token. Each variable takes precedence over the corresponding value in the selected context. The server uses the `AFAKT_SERVER_*` bindings for its own settings. Discovery ignores `GIT_COMMON_DIR`, `GIT_DIR`, and `GIT_WORK_TREE` under `configuration-012`.

| Name on `main` | Target name | Kind | Owner | Key or use | Raw secret and reason |
| --- | --- | --- | --- | --- | --- |
| None | `AFAKT_ACCESSIBLE` | Key binding | Client | `accessible` | No |
| None | `AFAKT_BROWSER` | Key binding | Client | `browser` | No |
| None | `AFAKT_CONTEXT` | Key binding | Client | `context` | No |
| None | `AFAKT_DEBUG` | Key binding | Client | `debug` | No |
| `AFAKT_OUTPUT` | `AFAKT_OUTPUT` | Key binding | Client | `output` | No |
| None | `AFAKT_PAGER` | Key binding | Client | `pager` | No |
| None | `AFAKT_SERVER_API_ADDRESS` | Key binding | Server | `server.api_address` | No |
| None | `AFAKT_SERVER_MODE` | Key binding | Server | `server.mode` | No |
| `AFAKT_SERVER_PORT` | `AFAKT_SERVER_PORT` | Key binding | Server | `server.port` | No |
| None | `AFAKT_SERVER_SOCKET` | Key binding | Server | `server.socket` | No |
| None | `AFAKT_SERVER_UNAUTHENTICATED_BINDS` | Key binding | Server | `server.unauthenticated_binds` | No |
| `AFAKT_TEMPORAL_ADDRESS` | `AFAKT_TEMPORAL_ADDRESS` | Key binding | Server and worker | `temporal.address` | No |
| `AFAKT_TEMPORAL_NAMESPACE` | `AFAKT_TEMPORAL_NAMESPACE` | Key binding | Server and worker | `temporal.namespace` | No |
| `AFAKT_POSTGRES_PASSWORD_FILE` | `AFAKT_POSTGRES_PASSWORD_FILE` | Key binding | Server and worker | `postgres.password` | No |
| `AFAKT_POSTGRES_URL` | `AFAKT_POSTGRES_URL` | Key binding | Server and worker | `postgres.url` | No |
| `AFAKT_POSTGRES_DIRECT_URL` | `AFAKT_POSTGRES_DIRECT_URL` | Key binding | Server | `postgres.direct_url` | No |
| `AFAKT_NATS_CREDENTIALS_FILE` | `AFAKT_NATS_CREDENTIALS_FILE` | Key binding | Server and worker | `nats.credentials` | No |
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
| None | `OTEL_EXPORTER_OTLP_ENDPOINT` | Command override | Client, server, and worker | Collector that gets all telemetry instead (`observability-004`) | No |
| None | `AFAKT_OUTPUT_DIR` | Run environment | Workload runner | Output directory | No |
| None | `AFAKT_COMMIT` | Run environment | Build runner | Source revision | No |

## Exceptions

Help and version skip configuration file discovery.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Repository instructions](../../../../../../../AGENTS.md)
