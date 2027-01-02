---
type: CLI Reference
title: afakt-server-start(1)
sidebar:
  label: afakt server start
  order: 3
description: Start the afakt server and run it until it's stopped.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
x-afakt-paths:
  - internal/cmd/afakt/server/start/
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

Starts the server and runs it in the foreground until you interrupt it or it gets a termination signal. It listens on port 8080 of `127.0.0.1`, unless you choose another port or [address](afakt.toml.5.md#the-server-table).

The command starts the program `afakt-server`, which has to be in the same folder as `afakt`. Every release has both. If the program isn't there, the command exits with status 1 and `afakt-server is missing from FOLDER: install the release again`. Services and containers start `afakt-server` directly, with the same options and without `server start`.

On Linux and macOS, `afakt-server` takes the place of `afakt` and keeps its process ID. On Windows, `afakt` waits for the server and exits with its status. There, the server keeps running after you end `afakt` in Task Manager.

The server can also listen on a Unix socket, which only your user can open. On a Mac, it does so by default, at the path under [Files](#files). On Linux and Windows, it needs the `socket` key in [the `[server]` table](afakt.toml.5.md#the-server-table).

With the `web_origin` key in that table, the server also listens for [the web UI](afakt.toml.5.md#the-web-ui), on port 8082 of `127.0.0.1` and `::1` by default. It doesn't start if it can't open each of those addresses.

With the `webhook_address` key in that table, the server also listens for GitHub's webhooks, on port 8084 of that address by default, and logs `listening for webhooks` with the address. That port has `POST /webhooks/github` and no other route, and neither the API's address nor its socket has that route. The port takes at most 100 connections at once. A header can have up to 16 KiB and has to arrive within 2 seconds, and a body then has 3 seconds. The server doesn't start if it can't open the port, or something already answers there. Webhooks don't delay the server's end after `SIGHUP`.

The routes for secrets, LLM profiles, workloads, agent launches, and the server's status answer only on that socket, and only to the user that runs the server. A request on the TCP address or from another user gets status 403 with `not-allowed`. On Windows, every request does.

`GET /api/v1/secrets` lists the secrets by name, and `GET /api/v1/secrets/{id}` shows one. No route returns a value.

`GET /api/v1/workloads/{id}` shows the ID, name if present, spec, and state of one workload in the server's project. The ID works with or without `workload_`. An unknown ID gives `not-found`. `GET /api/v1/workloads/{id}/starts/{start}` shows when the server recorded one start, its command, any deadline, and whether a launcher uses the workload alone. It also shows the state of the start, and what a worker has said about how it ran. `POST /api/v1/workloads/{id}/starts/{start}/stop` asks a start to stop, with a `terminationGrace` from `0s` to `60s`, or `10s` without one. A repeated request doesn't change anything. Before a claim, the start ends at once. The server can't create workloads or starts yet.

`GET /api/v1/server` shows the server's version (`version`), its process number (`pid`), and the number of API requests and model requests that it's working on (`requests`). That number leaves out webhooks, worker reports, and requests for the status itself, `/healthz`, and `/readyz`.

`POST /api/v1/secrets` stores a credential from the `data` object. The type decides its fields: `claude-code-oauth-token` has `token`. [`afakt llm profile create`](afakt-llm-profile-create.1.md#sign-in-to-claude) uses it. For `claude-code-oauth-token`, the server checks the token with `claude` and keeps it in its [store for secrets](#environment): your login keychain, or its database. It refuses a token with spaces or line breaks inside it, and `tr` in [the example](#examples) removes them. With `?dryRun=true` and no `data`, it doesn't store a secret. It then says whether it could create the secret, and which `claude` it accepts. Creating a secret works on a Mac with the built-in database on disk, and on any server with [`AFAKT_SECRET_KEY_FILE`](#environment) and a folder for data. Otherwise, such as with `--postgres-url` and without the variable, the response has status 503 and `secret-store-unavailable`, and its message gives the reason and what to change. When you stop the server while it saves a secret, it waits up to one minute for that.

To store a `codex-login`, send the contents of Codex's `auth.json`. The server checks the file locally, and takes it also when its access token has ended. It [renews the sign-in](afakt-llm-profile-create.1.md#renewal) when a model request needs that. [See how to import a Codex sign-in.](afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server)

To store a `github-packages-token`, use the same route with a classic GitHub token. The server checks the token each time you create a record. See [afakt-secret-create(1)](afakt-secret-create.1.md#store-a-github-packages-token-through-the-server).

To store an `ssh-key` or a `github-app`, send the key from its file. [See how to store an SSH key](afakt-secret-create.1.md#store-an-ssh-key-through-the-server) and [the key of a GitHub App](afakt-secret-create.1.md#store-the-key-of-a-github-app-through-the-server). afakt doesn't use these keys yet.

To store an `agy-login`, send the file of `agy`'s sign-in with `skipCheck` set to `true`, because the server can't check it yet. [See how to send it.](afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server)

`afakt workload create` and `run` call this route for each start from [afakt's private image](afakt-workload-create.1.md#afakts-private-image). A [named worker](afakt-worker-start.1.md#connecting-a-remote-mac-worker) reads only its Mac's cache and doesn't call this route. No other workload command uses the server for an image. `POST /api/v1/image-pulls` downloads that image into your user's cache and answers with the signed SHA-256 digest (`digest`). Its body is `{"reference":"TAG_OR_DIGEST"}`, and it doesn't specify a package. The server checks the publishing workflow's signature on every pull before any part of the image arrives, and a pull can take up to 30 minutes. After each successful pull, the server cleans that cache down to 50 GB, unless somebody is using it. It never returns the token or a link. Every server on macOS and Linux has this route, also one that starts without `afakt server start`. On Windows, it answers 404. Storing the token needs the built-in database on disk and the login keychain of a Mac, so on Linux the route answers `image-token-missing`.

An LLM profile is a name for one secret of a model provider, such as `claude-code:primary`. `POST /api/v1/llm-profiles` creates one from a `provider`, a `name`, and a `secretID`. `GET /api/v1/llm-profiles` lists them with the newest first, and `?secretID=` limits the list to one secret. Any other name in the query gets status 400. `GET /api/v1/llm-profiles/{ref}` shows one, and `{ref}` is its ID or its name. This request also loads the secret, so your Mac can ask for permission. The `state` in the response is then `ready`, or `stateReason` says why not. After that, model requests use the loaded secret without asking you. A `ready` profile can have the `stateReason` `secret-refused`. In that case, the provider answered 401 to the last request with this secret, and the server still uses it. To stop them all, or after a token leaked, see [Stop all model use at once](../../../guides/workloads/stop-model-use.md).

`PATCH /api/v1/llm-profiles/{ref}` points a profile to another secret, such as after the model provider refused the old one. The body is a JSON Patch with one operation, `[{"op":"replace","path":"/secretID","value":"SECRET_ID"}]`. Running workloads use the other secret from their next model request, and the profile loses a `stateReason` about the old secret at once. `DELETE /api/v1/llm-profiles/{ref}` deletes a profile, and its name is free again. The secret stays. Both need the `ETag` from a view of the profile in `If-Match`. Without it, the response has status 428. If the profile has changed since that view, the response has status 412 and `revision-mismatch`, and nothing happens.

`GET /api/v1/workers` lists the [workers](afakt-worker-start.1.md#description) that the server knows from their reports, by name. Each item has the worker's `id`, `name`, and `labels`, and `spec.unschedulable`, which is `true` once someone closes the worker to new workloads. Its `status` has the `capacity`, the `allocatable` room, the `workloadOverhead`, the `version`, the time of the last report (`reportedAt`), and one condition, `Ready`. The labels are `os`, `architecture`, and `hypervisor` from the worker, and any that people gave it. The server works out `Ready` at each read. After more than 30 seconds without a report, it's `unknown`, with the reason `NoReports`. A worker with another version than the server has `false`, with the reason `VersionMismatch`. One that took no work from its queue has `false`, with the reason `NotPolling`. Otherwise, the worker's own statement counts. Without a lock on its database, the server answers 503 with `workers-unavailable`.

`GET /api/v1/workers/{ref}` shows one of them, and `{ref}` is its name or its ID. The `ETag` of the response comes from the ID and the worker's revision, and a report doesn't change it. A name or ID that no worker has, or that belongs to a removed one, gets 404 with `worker-not-found`.

`PATCH /api/v1/workers/{ref}` changes the labels that people set on a worker. The body is a JSON Patch with 1 to 64 operations, each `add`, `replace`, or `remove` on `/labels/KEY`, such as `[{"op":"add","path":"/labels/network","value":"home"}]`. Each key starts with a lowercase letter and has 63 characters at most: lowercase letters, digits, `_`, `.`, and `-`. Values can be empty, and have 63 letters, digits, `_`, `.`, and `-` at most. For one worker, the server keeps up to 64 labels from people. `os`, `architecture`, and `hypervisor` belong to the worker, so no operation can name them. All operations apply, or none. As in JSON Patch, `replace` and `remove` need a label that's there. The request needs the `ETag` in `If-Match`, with status 428 without it and 412 with `revision-mismatch` for an old one. A request that breaks one of these rules gets 400 with `invalid-request`. The response has status 200, the worker, and its new `ETag`. A patch that leaves the labels as they were keeps the revision.

`POST /api/v1/workers/{ref}/cordon` closes a worker to new workloads, and `POST /api/v1/workers/{ref}/uncordon` opens it again. `spec.unschedulable` shows the state. What runs on the worker goes on, and its `Ready` condition doesn't change. A launch still says which worker runs it, and it runs on a closed one too, until the server chooses workers. Both take no body, and a request with one gets 400 with `invalid-request`. As a `PATCH` does, they need the `ETag` in `If-Match`. The response has status 200 with the worker and its new `ETag`. Repeating one is no error and keeps the revision.

`DELETE /api/v1/workers/{ref}` removes a worker, such as one whose computer never comes back, and its name is free at once. It needs that `ETag` in `If-Match`, and gets status 428 without it. A worker that has changed gets status 412 with `revision-mismatch`, as does a name that belongs to another worker by now. In both cases, the server doesn't remove any worker. If the server still has workloads on the worker, the status is 409 with `worker-has-workloads`, and `workloads` lists them all. With `?force=true`, the server marks them as lost and removes the worker. After a removal, the response has status 200 with the worker's `id`, its `name`, and in `workloads` the ones that the removal marked as lost. The server keeps the removed ID, so that no report brings it back.

`POST /api/v1/agent-launch-requests` [starts an agent launch](#start-an-agent-launch) on a named worker, and `GET /api/v1/agent-launches/{id}/result` [reads its result](#read-the-result-of-a-launch).

On macOS and Linux, the server takes model requests from local workloads on `link.sock`. Workers download repositories on the same socket. The LLM gateway sends each model request to the provider, with the secret of the request's LLM profile in place of the placeholder. The rest of the request and the provider's answer don't change. It closes a connection from another user. Such requests come from workloads that you started with [`--llm-profile`](afakt-workload-create.1.md#options). If the server can't open this socket, it logs a warning and runs without it. When the server stops, open model answers break off at once, even while it still saves a secret.

On `link.sock`, a program running as your user can send a worker's report over HTTP/2 with `POST /v1/worker-reports`. The first report registers the worker. A [named worker](afakt-worker-start.1.md#description) on a Mac or Linux reports for as long as it runs. Each report gives its ID, name, run number, sequence number, afakt version, operating system, processor architecture, and hypervisor. A worker on a Mac reports `Ready` as true, or as false with the reason `LegacyWorkloadBusy` while a workload has its slot. One on Linux reports it as false, with the reason `TakesNoLaunchesYet`. Either one reports it as false with the reason `WorkloadFoldersUnread` while it can't read all the folders of its workloads. On both, the capacity is the computer's processors and memory, and the room for workloads is what's left of it after [the owner's reserve](afakt.toml.5.md#the-worker-table). The memory overhead is 512 MiB.

For the same ID, the server saves a report with a higher `run`, or with the same `run` and a higher `sequence`. It records the time and takes the new name if it's free. The server ignores older reports and repeats, even if another worker now has the old name. A report can also list the starts on the worker and say whether that list is complete. Beside the list, it repeats the last control number. A complete list without a claimed start can end that start as `lost`. For a claimed start, the same socket takes `POST /v1/starts/{id}/outcome` and, once the virtual machine is gone, `POST /v1/starts/{id}/end`.

The answer has status 200. It has the worker's control number and the starts that it has to stop, as far as there are any. For a report that a newer one has replaced, it's `{}`. Every report of a [removed](#description) worker gets `{"removed":true}`, and the server doesn't save it.

The server answers ten seconds after the report arrives. Those ten seconds include the time to read and save it. A waiting report gets its answer at once if the server saves a newer one for the same ID or starts to shut down. A stop that the worker doesn't know of does the same. A removal also ends the wait of that worker's open report. Older reports and repeats get an immediate answer if the server has seen the same or a higher pair of numbers since it started.

The server sends these errors without waiting:

- **400** with `invalid-request` means the report is invalid or larger than 64 KiB.
- **409** with `name-in-use` means another worker already has that name. The server leaves both records as they were. The other worker can be one that never comes back, and `afakt worker remove NAME` frees its name.
- **503** with `workers-unavailable` means the server is stopping or lacks the database lock. Try again after the restart. Behind a connection pooler, set `--postgres-direct-url` to reach the same database and schema directly.
- **503** with `database-unavailable` means the server couldn't save the report. Check the database and send the report again.

Each folder and each database can have only one server at a time. At startup, the server first locks its folder for data, if it has one, with the file `server.db.lock`. It does that with `--postgres-url` too. On PostgreSQL, it then takes a session advisory lock on the database too. After that, it runs secret recovery, and checks the lock on the database at intervals while running. A second server exits with `server-already-running`, and the error says whether the folder or the database is in use. A server that loses its lock exits with `server-lock-lost`. It can take 20 seconds to notice a lost lock, when the check waits out its time limit. The server then shuts down as it does on an interrupt. If the secret store isn't available during recovery, the server logs a warning and continues. The database has an ID, which is part of the name of each secret value. If the server can't read that ID, it logs an error and continues without secrets.

On shutdown, the server stops retrying saves of renewed `agy` and Codex sign-ins. It gives an active renewal and save up to two minutes to finish, then logs that the wait ran out, and ends. Losing the database lock interrupts the renewal.

A server that's killed leaves its socket file behind. On Linux and macOS, the next server replaces that file if nothing answers on it, and if both the file and its folder are yours and the folder has mode `0700`. In any other folder, such as `/tmp`, it keeps the file and exits with an error, and you have to delete the file. If a program answers on the socket, the new server exits with `server-already-running`. For `link.sock`, it logs a warning instead of exiting.

You can run the server on its own. Unless the options below name other services, it uses a built-in Temporal service, message bus, and database. On every system, the built-in database keeps its records on disk across restarts, and the message bus keeps its events. [Files](#files) names both places.

The lock on PostgreSQL needs a connection without a connection pooler, such as PgBouncer. If `--postgres-url` leads through a pooler, set `--postgres-direct-url` to reach the same database and schema directly, and the server takes its lock there. Without it, the server takes no lock and leaves secrets unavailable, also to LLM profiles: it doesn't clean up after an interrupted write, and it doesn't prevent a second server from using the database. It also refuses worker reports and logs a warning that names `AFAKT_POSTGRES_DIRECT_URL`. If another server is updating the database, it then waits up to one minute for that.

With `--postgres-url`, the server brings the database up to date before it listens. Only the server changes the database's schema. It doesn't wait for a database that's still starting. It exits at once if nothing listens at the address, and after about 5 seconds if nothing answers there. If both can start together, have your service manager start the server again after a failure. The server also exits if a newer `afakt` updated the database, and the error says what to do. If an update fails, the server exits with the reason and leaves the database unchanged. The next start tries the update again.

On `SIGHUP`, the server goes on taking requests, and stops at the first moment when `requests` in its status is 0. If a request arrives while the server stops, it gets status 503. A report waiting for its answer doesn't delay an update. Before it closes the database, the server waits for each save of a worker report to finish, even if it canceled the save. The server ignores more of these signals while it waits. Closing its terminal also sends `SIGHUP`, unless you started the server with `nohup`. Before the server listens, and once it has closed its sockets, the signal ends it at once.

Log entries go to standard error, one JSON object per line. The `listening` entry shows the address, and `listening for the web UI` shows each address of the web UI.

If the server doesn't answer, send it the signal `SIGQUIT` with `kill -QUIT PID`. The server writes a [stack dump](#files), which says what each of its parts is doing. It then logs `stack-dump` with the file's name, and goes on running. In a terminal, Ctrl-\\ sends the same signal. The dump has the names of functions and files, and no values from the server's memory. If you use PostgreSQL without a server folder, the signal ends the server. Windows doesn't have this signal.

`GET /readyz` returns status 200 when the server is ready. It returns 503 while the database file, its lock file, `server.sock`, or (when the server has a path for it and allows Unix sockets) `link.sock` is missing, failed to open, or while another file is in its place. A log entry with the file's name follows within 15 seconds. After you move the original file back, the server is ready again. If you deleted it or it failed to open, restart the server. `GET /healthz` returns status 200 while the server can handle a request, and `pid` in its JSON is the server's process ID.

The `afakt workload` commands run workloads on this computer with `--local`. They use the server only for `--llm-profile`, and for a start from [afakt's private image](afakt-workload-create.1.md#afakts-private-image).

### Start an agent launch

`POST /api/v1/agent-launch-requests` takes a JSON object with these fields, in a body of up to 1600 KiB. `model`, `effort`, `harnessSettings`, `timeLimitSeconds`, and `repository` are optional. Every other field is a required string. [The worker's page](afakt-worker-start.1.md#connecting-a-remote-mac-worker) shows a request with `curl`.

`worker`
: The worker's [configured name](afakt-worker-start.1.md#options): 1 to 63 of a-z, 0-9, and hyphens, starting with a letter.

`harness`
: `claude` for Claude Code, `codex` for Codex, or `agy` for Antigravity, which runs the Gemini models.

`llmProfile`
: A ready profile of the harness's provider: `claude-code:NAME` for `claude`, `codex:NAME` for `codex`, or `agy:NAME` for `agy`. `NAME` has 1 to 63 of a-z, 0-9, and hyphens, and starts with a letter.

`model`
: Optional: the model that the harness uses, which Claude Code and `agy` get as `--model`, and Codex as `-m`. It has 1 to 64 letters, digits, and `. _ : / [ ] -`, and starts with a letter or digit. The server checks only this form. Only the provider knows which models it has. For `agy`, use a name from the first column of `agy models`, such as `gemini-4-neon-high`, because the names in its second column don't have this form. Without `model`, the harness uses its default.

`effort`
: Optional: how hard the model reasons: `low`, `medium`, `high`, `xhigh`, or `max`, which every harness gets as `--effort`. Without it, the harness uses its default.

`harnessSettings`
: An optional object with one optional field, `allowedCommands`. Without a list, the harness can run any shell command. An empty list (`[]`) allows none. For example, `{"allowedCommands":[{"command":"git diff","refusedOptions":["--output"]},{"command":"cat"}]}` allows `git diff` without `--output`, and `cat`. Each command can appear once. The list that [the hook](../af/af-agent-check-command.1.md) gets as JSON can take up to 8 KiB. A refusal tells the model why, and the run goes on. The list helps prevent mistakes. An allowed program can start other programs, and the agent can still edit files. `agy` takes no list, because nothing enforces one in it. With `agy`, a list, even `[]`, gets status 400 with `harnessSettings.allowedCommands` in `errors[].field`.

`imageDigest`
: The private image's digest: `sha256:` and 64 of 0-9 and a-f.

`prompt`
: At most 256 KiB of UTF-8, not blank, and without a NUL character. The agent reads it from its standard input. For `agy`, the limit is 184 KiB (188,416 bytes), because `agy` cuts a longer message and still reports success. `agy` gets the prompt as one line of JSON.

`timeLimitSeconds`
: The longest that the run may take, as a whole number from 60 to 7200. Without it, the server puts in 1800, which is 30 minutes. The time counts from the moment when the worker takes the launch, so it includes the start of the workload. A run that reaches the limit has the outcome `timed-out` and the reason `time-limit`, and time spent [waiting for the worker](afakt-worker-start.1.md#how-long-a-launch-can-wait) doesn't count toward it.

`repository`
: Optional: an object with the strings `folder`, the absolute path of a Git repository on the server's computer, and `commit`, the whole ID of one of its commits. The agent then starts in a checkout of that commit. The commit goes into the workload with its history, so also the files, messages, and authors of earlier commits, and the workload checks it out without a branch. Neither the repository's settings nor other branches, uncommitted changes, or the files of submodules go along. A shallow repository, or one that lacks objects of the history, fails the launch with `repository-unavailable`. Leave the folder and the commit in place until the agent runs, because the worker fetches them only when it starts the launch. If they're gone by then, the launch fails with `repository-unavailable`. It also fails like that if the server restarts before the worker has fetched them, because the server keeps the folder and the commit only in memory.

**A list needs an image that afakt has tested.** Each release knows the digests of the images whose hook passed the tests in a workload, so far only for `arm64`. Give the digest of the `arm64` image, and not the one of the index for both CPU types. With any other digest, a request with a list, even `[]`, gets status 400 with `harnessSettings.allowedCommands` in `errors[].field`. Leave the list out to start a launch with that image.

Update the workers first, then the server. To go back, change the server first, then the workers. An [older worker](../../../../knowledge/engineering/faults/worker-older-than-server.md) can miss a restriction.

The agent uses its shell and changes files without asking, because its workload keeps it away from the computer. It can reach the internet, so everything in the prompt can leave the workload. With `claude`, the agent starts none of the Model Context Protocol (MCP) servers that a repository names. With `codex`, it runs without a sandbox of its own, and ignores the settings in the home folder of the workload's user. With `agy`, it runs without a sandbox of its own, reads the settings in that home folder, and can start MCP servers that a repository names.

A field that's missing, unknown, repeated, or outside its limit gets status 400 with `invalid-request`. For most bad values and for an unknown field, such as `llm_profile`, `errors[].field` in the response has the field's name, such as `model`. It doesn't for a field that's missing, repeated, `null`, or of the wrong type, for a `timeLimitSeconds` or `commit` outside its limit, or for a text far over its length. Without a name, check each field against this list. Only a prompt that's too long has a code of its own, `prompt-too-large` with status 413. A missing profile gives 404, and an unready one gives 422 with `profile-not-ready`. A folder or commit that the server can't read gives 422 with `unsupported-repository`. The profile check may wait for the keychain. Without an answer about the profile after 35 seconds, the status is 504 with `timeout`. If the server can't read its database, the status is 500 with `internal-error`. These answers mean that the launch didn't start. An interrupted request may have started one, but only if the server had finished checking the profile.

When Temporal accepts the launch on `agents/<worker>`, the server replies with 202, a `launchID`, and a `Location` header, `/api/v1/agent-launches/LAUNCH_ID/result`, where you [read the result](#read-the-result-of-a-launch). No `afakt` command starts a launch yet. Each request starts new work. Sending one again runs the agent, with its model requests, a second time.

A 503 with `temporal-unavailable` includes the same header, because the launch may already have started. The server's `request failed` log entry has the launch's ID and the error from Temporal. Keep the ID and read the result at `Location` before you submit again. A 404 there means that Temporal has no record of the launch. Keep credentials out of the prompt and the command list. Temporal stores both with the result.

### Read the result of a launch

`GET /api/v1/agent-launches/LAUNCH_ID/result` answers only on the server's Unix socket, to its own user, and waits up to two seconds for the launch to end. A read doesn't change the launch. Repeat it as often as you like, or interrupt it, and the launch goes on. A script can ask in a loop until it has the answer, as [this example](#run-an-agent-on-a-worker-and-wait-for-it) does.

While the launch waits or runs, the response has status 202, the `launchID`, and the `outcome` `running`. Once it has ended, the response has status 200 and these fields:

`launchID`
: The launch that you asked for.

`worker`, `workloadID`
: The worker that ran it, and its workload. Either is empty if nobody knows it.

`outcome`
: `succeeded`, `failed`, `timed-out`, or `lost`. A run has `succeeded` only if the agent's exit status was 0, its answer fit within 256 KiB, and the worker removed its workload. A `codex` run also has to complete its last turn, because Codex can end with status 0 without that. An `agy` run also has to end with a result whose status is `SUCCESS` and whose response isn't blank.

`exitCode`
: The agent's exit status, or `null` if nobody knows it.

`stdout`, `stderr`
: What the agent wrote. `stdout` keeps the first 256 KiB, and `stderr` the first 16 KiB. A harness can write more than 16 KiB to standard error without failing the launch. Each field is empty if nobody knows it. For `codex`, `stdout` has only the last answer of the last turn, without Codex's events and without an added line break. `stderr` has Codex's own standard error. After a failed turn, it starts with Codex's message about the failure, such as a reached usage limit, and both together keep within 16 KiB. For `agy`, `stdout` has only the response of its last result, as `agy` wrote it, and not its events. If that result has an error, `stderr` starts with it, within the same 16 KiB.

`reason`
: Why the launch didn't succeed. It's empty after `succeeded`.

The worker gives these reasons:

`harness-failed`
: The agent ended with another exit status than 0. For `codex`, also: it ended with status 0, but its last turn failed or didn't complete. For `agy`, also: it ended with status 0 without a last result that has the status `SUCCESS` and a response.

`output-too-large`
: The answer went over 256 KiB. Excess standard error never causes this failure.

`workload-not-started`, `invalid-launch`, `wrong-worker`
: The agent didn't run. The worker's log says why a workload didn't start. With `invalid-launch`, `stderr` has afakt's own sentence about the field that it refused. `unknown field` means that the worker doesn't know a field that the launch has, as when the worker is older than the server.

`repository-unavailable`, `repository-not-copied`
: The worker didn't get the launch's repository, or couldn't check it out. The agent didn't run.

`workload-not-removed`
: The agent ended, but the worker couldn't confirm that its workload is gone.

`time-limit`, `exit-unknown`
: The run took too long, or its end got lost.

If the workflow ended without a result from a worker, the server gives one of these:

`activity-not-started`
: The time ran out before a worker got the launch, so the agent didn't run.

`execution-timeout-workload-may-still-run`, `heartbeat-timeout-workload-may-still-run`
: The time ran out after the launch got to the worker's queue, or the worker stopped reporting.

`execution-failed-workload-may-still-run`, `result-invalid-workload-may-still-run`
: The workflow failed, somebody ended it in Temporal, or its result doesn't belong to this launch.

After `timed-out` and `lost`, look at how the reason ends. With `workload-may-still-run`, nobody has confirmed the removal, so check the worker and follow [a workload left running](../../../../knowledge/engineering/faults/workload-left-running.md). Any other reason means that the workload has ended or never started.

The status is 404 with `launch-not-found` when the ID isn't a launch ID, or when Temporal doesn't know the launch, as after [a restart of a server whose built-in Temporal keeps its history in memory](../../../../knowledge/engineering/faults/agent-result-lost.md), which forgets every earlier one. You may also see 503 with `temporal-unavailable`, which means that Temporal didn't answer the server and that a later read may work.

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
: Use this NATS server. The server needs JetStream and the rights to read, create, and update the stream `AFAKT_EXTERNAL_EVENTS` and the bucket `AFAKT_CONTENT`. In the bucket, the server also writes and reads objects. On its stream `OBJ_AFAKT_CONTENT`, it also creates consumers and purges messages. If it can't set up [the stream](../../../../knowledge/engineering/faults/event-stream-unavailable.md) or [the bucket](../../../../knowledge/engineering/faults/content-store-unavailable.md), it logs the error and starts anyway. `afakt` rejects a URL that contains credentials.

  For [session transcripts](../../../../knowledge/rfcs/0031-acp-sessions/storage.md#shared-streams), the server needs rights to read, create, and update `AFAKT_SESSION_CONTROL` and `AFAKT_SESSION_OUTPUT`. A session delete needs permission to publish to `$JS.API.STREAM.PURGE.AFAKT_SESSION_CONTROL` and `$JS.API.STREAM.PURGE.AFAKT_SESSION_OUTPUT` and receive their replies. Each request purges just the subject of the session being deleted.

`--no-user-config`
: Skip the system and user configuration files.

## Exit status

`0`
: The server stopped after an interrupt, a termination signal, or `SIGHUP`.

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

On a Mac, show the version that runs, and whether it's busy:

```sh
curl --unix-socket "$HOME/Library/Application Support/dev.afakt/run/server.sock" \
  http://localhost/api/v1/server
```

On a Mac, ask whether the server could create a secret:

```sh
curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
  --json '{"name":"claude","type":"claude-code-oauth-token"}' \
  'http://localhost/api/v1/secrets?dryRun=true'
```

Copy a token from `claude setup-token`, and create a secret from the clipboard. The token isn't in a command line this way:

```sh
pbpaste | tr -d '[:space:]' |
  jq -Rs '{name: "claude", type: "claude-code-oauth-token", data: {token: .}}' |
  curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
    --json @- http://localhost/api/v1/secrets
```

### Run an agent on a worker and wait for it

You need a Mac with a ready profile `claude-code:primary`, and [a worker](afakt-worker-start.1.md#connecting-a-remote-mac-worker) `alpha` that polls. Set `image` to the image's digest. Then start a launch, which shows the server's answer and keeps the place of the result in `location`:

```sh
socket="$HOME/Library/Application Support/dev.afakt/run/server.sock"
location=$(jq -n --arg image "$image" '{worker: "alpha", harness: "claude",
    llmProfile: "claude-code:primary", imageDigest: $image,
    prompt: "Reply with exactly READY-A", timeLimitSeconds: 600}' |
  curl --silent --show-error --max-time 60 --unix-socket "$socket" --json @- \
    --output /dev/stderr --write-out '%header{location}' \
    http://localhost/api/v1/agent-launch-requests)
```

Read until the launch ends. The loop stops when the server says how the launch ended, or that it doesn't know the launch (404). After any other error, such as a 503 because Temporal was slow, it reads again. It gives up after 3700 reads. While a launch runs, they take longer than the 3 hours and 2 minutes that any launch can last. Be careful with the output. The model and the workload choose what's in `stdout` and `stderr`, so either can hold control characters that your terminal obeys. Keep the answer as JSON, and let `jq` escape them:

```sh
if [ -n "$location" ]; then
  for read in $(seq 3700); do
    answer=$(curl --silent --show-error --max-time 10 --write-out '\n%{http_code}' \
      --unix-socket "$socket" "http://localhost$location")
    case $answer in *200 | *404) break ;; esac
    sleep 1
  done
  printf '%s\n' "$answer" | sed '$d' | jq --ascii-output .
fi
```

To read a result again later, keep the value of `location`. Don't send the launch request again for that, because it starts a second run.

## Environment

An option takes precedence over its variable, and a variable takes precedence over the configuration files.

`AFAKT_SERVER_PORT`
: The port, from 0 to 65535, like `--port`.

`AFAKT_SERVER_API_ADDRESS`
: The IP address for the API, like the [`api_address`](afakt.toml.5.md#the-server-table) key. It has to be on the list of addresses that the server may listen on. An empty variable has no effect.

`AFAKT_SERVER_UNAUTHENTICATED_BINDS`
: The same list as the [`unauthenticated_binds`](afakt.toml.5.md#the-server-table) key. Separate its entries with commas, and leave out spaces. The variable replaces the whole list and doesn't add to it, so include `unix` if you want a socket. An empty variable has no effect. The server checks both variables as it checks the files. For example, it refuses `0.0.0.0` and a public address, even if the list names it. If a container gets its address only at its start, set both variables to that address.

`AFAKT_TEMPORAL_ADDRESS`, `AFAKT_TEMPORAL_NAMESPACE`
: The Temporal service, like `--temporal-address` and `--temporal-namespace`.

`AFAKT_POSTGRES_URL`
: The PostgreSQL database, like `--postgres-url`. Unlike the option, the variable accepts a URL that contains a password. Use `AFAKT_POSTGRES_PASSWORD_FILE` to keep the password out of the environment.

`AFAKT_POSTGRES_DIRECT_URL`
: The direct address of the database, like `--postgres-direct-url`. It accepts a URL that contains a password, as `AFAKT_POSTGRES_URL` does.

`AFAKT_POSTGRES_PASSWORD_FILE`
: A file that contains the PostgreSQL password. It replaces any password in `AFAKT_POSTGRES_URL` and `AFAKT_POSTGRES_DIRECT_URL`.

`AFAKT_SECRET_KEY_FILE`
: The path of a file with a key of 32 random bytes in base64, as `openssl rand -base64 32` prints them. With it, the server keeps the values of secrets [encrypted in its database](../../../../knowledge/engineering/architecture/secrets/stores.md#linux-server), on every system. Without it, a Mac's server uses the keychain, and a Linux server can't create secrets. A file that's missing, has another length, or isn't base64 stops the start of the server. It doesn't check who can read the file, so make it readable only for the server's user. The server doesn't copy values between the two stores. After you set or remove the variable, it doesn't find the secrets that you saved before. Keep the key out of the backups of the database. afakt can't replace a key yet.

`AFAKT_NATS_URL`
: The NATS server, like `--nats-url`. Unlike the option, the variable accepts a URL that contains credentials. Use `AFAKT_NATS_CREDENTIALS_FILE` to keep them out of the environment.

`AFAKT_NATS_CREDENTIALS_FILE`
: A NATS credentials file.

`AFAKT_CONFIG`
: One configuration file to read in place of all the others. It must exist.

`AFAKT_NO_USER_CONFIG`
: Set it to `true` to skip the system and user configuration files, like `--no-user-config`.

`OTEL_TRACES_EXPORTER`
: Set it to `otlp`, and the built-in Temporal service sends its traces to an [OpenTelemetry](https://opentelemetry.io/docs/specs/otel/protocol/exporter/) collector. When the server stops, Temporal sends traces that it still holds, but it can still drop some from the last seconds. Without the variable, or with `none`, it doesn't send traces. An empty value counts as unset.

`XDG_CONFIG_DIRS`, `XDG_CONFIG_HOME`
: Where to find the system and user configuration files on Linux. Windows ignores both variables. See [afakt.toml(5)](afakt.toml.5.md#files).

`AFAKT_WEBHOOKS_GITHUB_SECRET_FILE`
: The path to a protected file containing the secret that signs GitHub webhooks sent to `/webhooks/github` on the [port for webhooks](#description). The server reads the file at startup and removes one trailing line break (LF or CRLF). Without a secret, the server rejects every webhook with status 401. The server turns each signed `pull_request` webhook into an event in the NATS stream `AFAKT_EXTERNAL_EVENTS`. A 202 means that NATS has the event. The status 503 also stands for the two limits: ten bodies are already in memory, or more than 100 signed webhooks arrive each second. Its other cause is that NATS didn't confirm the event within four seconds. GitHub doesn't send that webhook again by itself. The server answers 204 for other events, 413 for a body over 5 MiB, and [422 for a value that it can't read](../../../../knowledge/engineering/faults/github-webhook-unreadable.md). At most once a minute, it logs the warning `refused webhooks`. The warning counts the answers 401, 413, 422, and the 503 of those two limits since the last one, and `field` names the latest value that it couldn't read. afakt doesn't read these events yet. Don't open this route to the internet yet, because the server still reads this secret from a file.

`AFAKT_STORAGE_ASSETS`
: An absolute path to a folder. The server keeps its built-in database there, in `run/server.db`, and the streams of its built-in NATS in `run/nats/`, in place of any other location.

`STATE_DIRECTORY`
: On Linux, the server uses the first directory that systemd supplies here for `server.db` and `nats/` unless you set `AFAKT_STORAGE_ASSETS` or `storage.assets`.

## Files

`~/Library/Application Support/dev.afakt/run/server.db`
: The built-in database on a Mac. This path needs an absolute `HOME`.

`~/.local/state/afakt/server.db`
: The built-in database on Linux. An absolute `XDG_STATE_HOME` replaces `~/.local/state`. The first folder in `STATE_DIRECTORY` takes precedence over both. If you set `storage.assets`, the database is in `run/server.db` under that folder. `AFAKT_STORAGE_ASSETS` overrides every other setting for the database folder.

`%LOCALAPPDATA%\afakt\server\server.db`
: The built-in database on Windows. The server asks Windows for the folder for local data. Only `AFAKT_STORAGE_ASSETS` moves the database.

The server keeps `server.db.lock`, `sign-ins` and its stack dumps beside the database. If it can't find a folder for the database, it refuses to start. Set `HOME` on Linux or macOS, or set `AFAKT_STORAGE_ASSETS` on any system. Use an absolute path. With `--postgres-url`, the server can run without a folder.

`~/Library/Application Support/dev.afakt/run/nats/`
: The streams of the built-in NATS. It syncs each message to disk before it confirms it. A server with a folder for data keeps the streams there, also on Linux and Windows, and with `--postgres-url`. The stream `AFAKT_EXTERNAL_EVENTS` is for events from outside afakt, such as webhooks from GitHub, and holds them for up to three days, in at most 64 MiB. The `AFAKT_CONTENT` bucket holds up to 512 MiB for workloads. Through `POST /api/v1/workload-inputs` on the API socket, the server's owner can store an input of up to 8 MiB there. `GET /api/v1/workloads/{id}/starts/{start}/output/{stream}` on that socket returns stored output. The server deletes content that nothing has referred to for 24 hours. A full bucket refuses new writes. A server without a folder uses a temporary one, which a stop removes. A server that's killed leaves it behind, as `afakt-nats-` and a number in the folder for temporary files. Stop the server before you delete `nats/`. Deleting it erases both the events and the bucket.

`builtin-temporal.db` and `builtin-temporal.port`, in the server's folder for data, where `server.db` is
: The history of the built-in Temporal, with prompts and answers in readable form, and the port that it listens on. A server without such a folder keeps the history in memory and has neither file.

`~/Library/Application Support/dev.afakt/run/server.sock`
: The default socket on a Mac. There's none if `HOME` isn't an absolute path, if the path would be longer than 103 bytes, or if `unauthenticated_binds` doesn't have `unix`.

`~/Library/Application Support/dev.afakt/run/link.sock`
: The socket for model requests and repository downloads on a Mac. With `AFAKT_STORAGE_ASSETS`, the socket is in `run/` under that folder.

`~/.local/state/afakt/link.sock`
: The same socket on Linux. The first folder in `STATE_DIRECTORY` takes the place of the state folder `~/.local/state/afakt`. Otherwise, `XDG_STATE_HOME` replaces `~/.local/state`. An absolute `AFAKT_STORAGE_ASSETS` takes precedence over both and puts the socket in `run/` under that folder. A file setting for `storage.assets` leaves the socket in place.

On both systems, the server opens `link.sock` only with `unix` in `unauthenticated_binds` and an absolute path. Without a path it logs a warning and skips the readiness check for the socket. The limit is 103 bytes on macOS and 107 on Linux. A longer path or one that matches `server.socket` gives a warning and fails the check. Without a database lock behind a pooler, the socket still opens. Model requests get status 503 with `this server takes no model requests`. Worker reports get status 503 with `workers-unavailable`. Repository downloads still work.

`~/Library/Application Support/dev.afakt/run/sign-ins/`
: The server keeps a Claude token in a private folder here while `claude` checks it, and then deletes that folder. After a crash, the next start deletes it. If `sign-ins` is a link or a file, or the server can't make it private, the server logs a warning and doesn't create secrets. It then also leaves what a crash left there, and a warning gives the path of the folder, so that you can delete it. With `--postgres-url` and without `AFAKT_SECRET_KEY_FILE`, the server doesn't create secrets either, but it still deletes what a crash left.

`~/Library/Application Support/dev.afakt/run/server-dump-TIME.txt`
: The stack dump of the server that started at `TIME`, from the last `SIGQUIT`. The file is empty until then. At its start, a server deletes the empty ones and all but the newest four others. With `--postgres-url`, the dumps are here too. If the server can't create the file, it logs a warning and runs without it.

Only `AFAKT_STORAGE_ASSETS` moves the database, `nats/`, `link.sock`, `sign-ins`, and the stack dumps on a Mac, to `run/` in the folder that it names. A `storage.assets` in a configuration file doesn't. Because each folder has its own database, the server doesn't show the records from the previous folder after you change the variable. `server.sock` doesn't move. To run a second server beside the first, give it another folder, another port, and a `socket` of its own. If one of the two uses `--postgres-url`, give the other folder to that one, because its records aren't in the folder.

On Linux and macOS, the server refuses a folder for `server.db` that's a symbolic link or belongs to another user. It sets the folder's permissions to `0700` and warns if it changes them. This also applies with `--postgres-url`, because the server locks that folder too.

On a Mac, the server leaves old workload folders and disks in place when it starts, and doesn't report them.

To erase the database, stop the server and delete `server.db` and `server.db-journal`. Don't treat `server.db` like a leftover socket file, because afakt has no other copy of its records.

Without `AFAKT_SECRET_KEY_FILE`, the values of secrets stay in your login keychain after you delete the database. In Keychain Access, the names of those items start with `afakt/` and the ID of the database, such as `afakt/deployment_01kd2y8m3zf5s9q7v4x6n0t1ab/`. A new database has another ID, so its server doesn't mention or delete the old items. Before you delete an item, [find out which server it belongs to](../../../../knowledge/engineering/faults/secrets-database-mismatch.md#what-to-do). If an item has the ID of the server's own database but no record there, the server keeps it, and logs a warning for it at each start.

[afakt.toml(5)](afakt.toml.5.md) describes the configuration files that the server reads.

## See also

[afakt-server(1)](afakt-server.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md), [afakt.toml(5)](afakt.toml.5.md), [When something fails](../../../guides/when-something-fails.md)
