---
type: CLI Reference
title: afakt-server-start(1)
sidebar:
  label: afakt server start
  order: 3
description: Start the afakt server and run it until it's stopped.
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

# afakt-server-start(1)

## Name

afakt-server-start - start the afakt server

## Synopsis

```text
afakt server start [--port PORT] [--temporal-address ADDRESS]
                   [--temporal-namespace NAMESPACE] [--postgres-url URL]
                   [--postgres-direct-url URL] [--nats-url URL]
                   [--no-user-config] [--try]
```

## Description

Starts the server and runs it in the foreground until you interrupt it or it gets a termination signal. It listens on port 8080 of `127.0.0.1`, unless you choose another port or [address](afakt.toml.5.md#the-server-table).

The command starts the program `afakt-server`, which has to be in the same folder as `afakt`. Every release has both. If the program isn't there, the command exits with status 1 and `afakt-server is missing from FOLDER: install the release again`. Services and containers start `afakt-server` directly, with the same options and without `server start`.

On Linux and macOS, `afakt-server` takes the place of `afakt` and keeps its process ID. On Windows, `afakt` waits for the server and exits with its status. There, the server keeps running after you end `afakt` in Task Manager.

The server can also listen on a Unix socket, which only your user can open. On a Mac, it does so by default, at the path under [Files](#files). On Linux and Windows, it needs the `socket` key in [the `[server]` table](afakt.toml.5.md#the-server-table).

The routes for secrets, LLM profiles, agent launches, and the server's status answer only on that socket, and only to the user that runs the server. A request on the TCP address or from another user gets status 403 with `not-allowed`. On Windows, every request does.

`GET /api/v1/secrets` lists the secrets by name, and `GET /api/v1/secrets/{id}` shows one. No route returns a value.

`GET /api/v1/server` shows the server's version (`version`), its process number (`pid`), and the number of API requests and model requests that it's working on (`requests`). That number leaves out requests for the status itself, `/healthz`, and `/readyz`.

`POST /api/v1/secrets` stores a credential that you supply as base64 in the `value` field. [`afakt llm profile create`](afakt-llm-profile-create.1.md#sign-in-to-claude) uses it. For `claude-code-oauth-token`, the server checks the token with `claude` and keeps it in your login keychain. It refuses a token with spaces or line breaks inside it, and `tr` in [the example](#examples) removes them. With `?dry_run=true` and no value, it doesn't store a secret. It then says whether it could create the secret, and which `claude` it accepts. Creating a secret works only on a Mac, with the built-in database on disk. Otherwise, such as with `--postgres-url`, the response has status 503 and `secret-store-unavailable`, and its message gives the reason and what to change. When you stop the server while it saves a secret, it waits up to one minute for that.

To store a `codex-login`, send the contents of Codex's `auth.json`. The server checks the file locally and records the access token's exact expiry. An expired token gives status 422 with `value-invalid` during import. A profile using a saved sign-in shows `needs-rotation` when the token expires. [See how to import a Codex sign-in.](afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server)

To store a `github-packages-token`, use the same route with a classic GitHub token. The server checks the token each time you create a record. See [afakt-secret-create(1)](afakt-secret-create.1.md#store-a-github-packages-token-through-the-server).

To store an `agy-login`, send the file of `agy`'s sign-in with `skip_check` set to `true`, because the server can't check it yet. [See how to send it.](afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server)

`afakt workload create` and `run` call this route for each start from [afakt's private image](afakt-workload-create.1.md#afakts-private-image). A [named worker](afakt-worker-start.1.md#connecting-a-remote-mac-worker) reads only its Mac's cache and doesn't call this route. No other workload command uses the server for an image. `POST /api/v1/image-pulls` downloads that image into your user's cache and answers with the signed SHA-256 digest (`digest`). Its body is `{"reference":"TAG_OR_DIGEST"}`, and it doesn't specify a package. The server checks the publishing workflow's signature on every pull before any part of the image arrives, and a pull can take up to 30 minutes. It never returns the token or a link. Every server on macOS and Linux has this route, also one that starts without `afakt server start`. On Windows, it answers 404. Storing the token needs the built-in database on disk and the login keychain of a Mac, so on Linux the route answers `image-token-missing`.

An LLM profile is a name for one secret of a model provider, such as `claude-code:primary`. `POST /api/v1/llm-profiles` creates one from a `provider`, a `name`, and a `secret_id`. `GET /api/v1/llm-profiles` lists them with the newest first, and `?secret_id=` limits the list to one secret. `GET /api/v1/llm-profiles/{ref}` shows one, and `{ref}` is its ID or its name. This request also loads the secret, so your Mac can ask for permission. The `state` in the response is then `ready`, or `state_reason` says why not. After that, model requests use the loaded secret without asking you. A `ready` profile can have the `state_reason` `secret-refused`. In that case, the provider answered 401 to the last request with this secret, and the server still uses it. To stop them all, or after a token leaked, see [Stop all model use at once](../../../guides/workloads/stop-model-use.md).

`PATCH /api/v1/llm-profiles/{ref}` points a profile to another secret, such as after the model provider refused the old one. The body is a JSON Patch with one operation, `[{"op":"replace","path":"/secret_id","value":"SECRET_ID"}]`. Running workloads use the other secret from their next model request, and the profile loses a `state_reason` about the old secret at once. `DELETE /api/v1/llm-profiles/{ref}` deletes a profile, and its name is free again. The secret stays. Both need the `ETag` from a view of the profile in `If-Match`. Without it, the response has status 428. If the profile has changed since that view, the response has status 412 and `revision-mismatch`, and nothing happens.

`POST /api/v1/agent-launch-requests` [starts an agent launch](#start-an-agent-launch) on a named worker, and `GET /api/v1/agent-launches/{id}/result` [reads its result](#read-the-result-of-a-launch).

On a Mac, the server also takes model requests from local workloads, on a second socket that's only for them. It sends each request to the model provider, with the secret of the request's LLM profile in place of the placeholder. The rest of the request and the provider's answer don't change. It closes a connection from another user. Such requests come from workloads that you started with [`--llm-profile`](afakt-workload-create.1.md#options). If the server can't open this socket, it logs a warning and runs without it. When the server stops, open answers break off at once, even while it still saves a secret.

Each folder and each database can have only one server at a time. At startup, the server first locks its folder for data, if it has one, with the file `server.db.lock`. It does that with `--postgres-url` too. On PostgreSQL, it then takes a session advisory lock on the database too. After that, it runs secret recovery, and checks the lock on the database at intervals while running. A second server exits with `server-already-running`, and the error says whether the folder or the database is in use. A server that loses its lock exits with `server-lock-lost`. It can take 20 seconds to notice a lost lock, when the check waits out its time limit. The server then shuts down as it does on an interrupt. If the secret store isn't available during recovery, the server logs a warning and continues. The database has an ID, which is part of the name of each secret value. If the server can't read that ID, it logs an error and continues without secrets.

On shutdown, the server stops retrying saves of renewed agy sign-ins. It gives an active renewal and save up to two minutes to finish and logs if the wait runs out. Losing the database lock interrupts the renewal.

A server that's killed leaves its socket file behind. On Linux and macOS, the next server replaces that file if nothing answers on it, and if both the file and its folder are yours and the folder has mode `0700`. In any other folder, such as `/tmp`, it keeps the file and exits with an error, and you have to delete the file. If a program answers on the socket, the new server exits with `server-already-running`. For the socket for model requests, it logs a warning instead of exiting.

You can run the server on its own. Unless the options below name other services, it uses a built-in Temporal service, message bus, and database. On a Mac, the database is on disk, so its records are still there after a restart. On Linux and Windows it's in memory, so stopping the server erases it, unless you set `AFAKT_STORAGE_ASSETS` or, on Linux, `storage.assets` or `STATE_DIRECTORY`. [Files](#files) says where the database is.

The lock on PostgreSQL needs a connection without a connection pooler, such as PgBouncer. If `--postgres-url` leads through a pooler, set `--postgres-direct-url` to reach the same database and schema directly, and the server takes its lock there. Without it, the server takes no lock and leaves secrets unavailable, also to LLM profiles: it doesn't clean up after an interrupted write, and it doesn't prevent a second server from using the database. It logs one warning that names `AFAKT_POSTGRES_DIRECT_URL`, and does everything else as usual. If another server is updating the database, it then waits up to one minute for that.

With `--postgres-url`, the server brings the database up to date before it listens. Only the server changes the database's schema. It doesn't wait for a database that's still starting. It exits at once if nothing listens at the address, and after about 5 seconds if nothing answers there. If both can start together, have your service manager start the server again after a failure. The server also exits if a newer `afakt` updated the database, and the error says what to do. If an update fails, the server exits with the reason and leaves the database unchanged. The next start tries the update again.

On `SIGHUP`, the server goes on taking requests, and stops at the first moment when `requests` in its status is 0. If a request arrives while the server stops, it gets status 503. This way, a service manager can start another version without cutting off an answer. The server ignores more of these signals while it waits. Closing its terminal also sends `SIGHUP`, unless you started the server with `nohup`. Before the server listens, and once it has closed its sockets, the signal ends it at once.

Log entries go to standard error, one JSON object per line. The `listening` entry shows the address.

If the server doesn't answer, send it the signal `SIGQUIT` with `kill -QUIT PID`. The server writes a [stack dump](#files), which says what each of its parts is doing. It then logs `stack-dump` with the file's name, and goes on running. In a terminal, Ctrl-\\ sends the same signal. The dump has the names of functions and files, and no values from the server's memory. If the database is in memory, the signal ends the server. Windows doesn't have this signal.

`GET /readyz` returns status 200 when the server is ready. It returns 503 while the database file, its lock file, `server.sock`, or (when the server listens for local model requests) `link.sock` is missing, failed to open, or while another file is in its place. A log entry with the file's name follows within 15 seconds. After you move the original file back, the server is ready again. If you deleted it or it failed to open, restart the server. `GET /healthz` returns status 200 while the server can handle a request, and `pid` in its JSON is the server's process ID.

The `afakt workload` commands run workloads on this computer with `--local`. They use the server only for `--llm-profile`, and for a start from [afakt's private image](afakt-workload-create.1.md#afakts-private-image).

### Start an agent launch

`POST /api/v1/agent-launch-requests` takes a JSON object with these five strings, in a body of up to 64 KiB. [The worker's page](afakt-worker-start.1.md#connecting-a-remote-mac-worker) shows a request with `curl`.

`worker`
: The worker's [configured name](afakt-worker-start.1.md#options): 1 to 63 of a-z, 0-9, and hyphens, starting with a letter.

`harness`
: `claude`.

`llm_profile`
: A ready profile, `claude-code:NAME`. `NAME` has 1 to 63 of a-z, 0-9, and hyphens, and starts with a letter.

`image_digest`
: The private image's digest: `sha256:` and 64 of 0-9 and a-f.

`prompt`
: At most 4096 bytes of UTF-8, not blank, and without a NUL character. It may start with a hyphen.

A field that's missing, unknown, repeated, or outside its limit gets status 400 with `invalid-request`. The response doesn't say which field, so check each one against this list. A missing profile gives 404, and an unready one gives 422 with `profile-not-ready`. The profile check may wait for the keychain.

When Temporal accepts the launch on `agents/<worker>`, the server replies with 202, a `launch_id`, and a `Location` header, `/api/v1/agent-launches/LAUNCH_ID/result`, where you [read the result](#read-the-result-of-a-launch). No `afakt` command starts a launch yet. Each request starts new work. Sending one again runs the agent, with its model requests, a second time.

A 503 with `temporal-unavailable` includes the same header, because the launch may already have started. The server's `request failed` log entry has the launch's ID and the error from Temporal. Keep the ID and read the result at `Location` before you submit again. A 404 there means that Temporal has no record of the launch. Temporal retains the prompt and results, so keep credentials out of the prompt.

### Read the result of a launch

`GET /api/v1/agent-launches/LAUNCH_ID/result` answers only on the server's Unix socket, to its own user, and waits up to two seconds for the launch to end. A read doesn't change the launch. Repeat it as often as you like, or interrupt it, and the launch goes on. A script can ask in a loop until it has the answer, as [this example](#run-an-agent-on-a-worker-and-wait-for-it) does.

While the launch waits or runs, the response has status 202, the `launch_id`, and the `outcome` `running`. Once it has ended, the response has status 200 and these fields:

`launch_id`
: The launch that you asked for.

`worker`, `workload_id`
: The worker that ran it, and its workload. Either is empty if nobody knows it.

`outcome`
: `succeeded`, `failed`, `timed-out`, or `lost`. A run has `succeeded` only if the agent's exit status was 0, its output fit the limits, and the worker removed its workload.

`exit_code`
: The agent's exit status, or `null` if nobody knows it.

`stdout`, `stderr`
: What the agent wrote. `stdout` keeps the first 256 KiB, and `stderr` the first 16 KiB. Each is empty if nobody knows it.

`reason`
: Why the launch didn't succeed. It's empty after `succeeded`.

The worker gives these reasons:

`harness-failed`
: The agent ended with another exit status than 0.

`output-too-large`
: The agent wrote more than the limit, and the rest is gone.

`workload-not-started`, `invalid-launch`, `wrong-worker`
: The agent didn't run. The worker's log says why a workload didn't start.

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

The status is 404 with `launch-not-found` when the ID isn't a launch ID, or when Temporal doesn't know the launch, as after [a restart of the server with its built-in Temporal](../../../../knowledge/engineering/faults/agent-result-lost.md), which forgets every earlier one. You may also see 503 with `temporal-unavailable`, which means that Temporal didn't answer the server and that a later read may work.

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

`--try`
: Start on a copy of the database, and stop once ready. This shows whether this version of the server works with your data. Another server can go on using the database meanwhile. The try changes `server.db` only if a killed server left `server.db-journal`. It then finishes that journal, as the next start would. Your stored data stays. The try ignores the other settings for services and addresses. It uses the built-in ones, a free port on `127.0.0.1`, and a socket of its own. It doesn't read the values of secrets. If the server isn't ready within a minute, the try fails. It needs a built-in database on disk, and doesn't work on Windows. See [Try another version](#try-another-version).

## Exit status

`0`
: The server stopped after an interrupt, a termination signal, or `SIGHUP`. With `--try`, the server was ready.

`1`
: The server couldn't start, or it failed. With `--try`, it wasn't ready in time, or it stopped before that.

`2`
: You interrupted `--try` before the server was ready.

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
  'http://localhost/api/v1/secrets?dry_run=true'
```

Copy a token from `claude setup-token`, and create a secret from the clipboard. The token isn't in a command line this way:

```sh
pbpaste | tr -d '[:space:]' |
  jq -Rs '{name: "claude", type: "claude-code-oauth-token", value: @base64}' |
  curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
    --json @- http://localhost/api/v1/secrets
```

### Run an agent on a worker and wait for it

You need a Mac with a ready profile `claude-code:primary`, and [a worker](afakt-worker-start.1.md#connecting-a-remote-mac-worker) `alpha` that polls. Set `image` to the image's digest. Then start a launch, which shows the server's answer and keeps the place of the result in `location`:

```sh
socket="$HOME/Library/Application Support/dev.afakt/run/server.sock"
location=$(jq -n --arg image "$image" '{worker: "alpha", harness: "claude",
    llm_profile: "claude-code:primary", image_digest: $image,
    prompt: "Reply with exactly READY-A"}' |
  curl --silent --show-error --max-time 60 --unix-socket "$socket" --json @- \
    --output /dev/stderr --write-out '%header{location}' \
    http://localhost/api/v1/agent-launch-requests)
```

Read until the launch ends. The loop also stops at an error, and it gives up after 1300 reads, which take longer than the 61 minutes that a launch can last. Be careful with the output. The model and the workload choose what's in `stdout` and `stderr`, so either can hold control characters that your terminal obeys. Keep the answer as JSON, and let `jq` escape them:

```sh
if [ -n "$location" ]; then
  for read in $(seq 1300); do
    result=$(curl --silent --show-error --fail-with-body --max-time 10 \
      --unix-socket "$socket" "http://localhost$location") || break
    printf '%s\n' "$result" | jq -e '.outcome != "running"' >/dev/null && break
    sleep 1
  done
  printf '%s\n' "$result" | jq --ascii-output .
fi
```

To read a result again later, keep the value of `location`. Don't send the launch request again for that, because it starts a second run.

### Try another version

Before you change to another version of afakt, check that its server works with your database. The server that you have can keep running:

```sh
./new/afakt server start --try
```

This takes seconds. Run only one at a time for a database, because two would disturb each other. After a success, `server.db.previous` beside the database is a copy from the start of the try, so you can go back to it if the new version fails later. The copy lacks everything that the server stored after that. Stop the server first. Then replace the database, on a Mac with:

```sh
(
  set -e
  cd ~/Library/Application\ Support/dev.afakt/run
  test -f server.db.previous || { echo 'server.db.previous is missing' >&2; exit 1; }
  old=$(mktemp -d server.db.old.XXXXXX)
  mv server.db "$old/"
  if [ -e server.db-journal ]; then mv server.db-journal "$old/"; fi
  mv server.db.previous server.db
)
```

If you leave `server.db-journal` in place, SQLite applies it to the copy and mixes two states. The commands move the replaced files into the new `server.db.old.XXXXXX` folder. If a step fails, keep the server stopped, check both folders, and fix the cause before you go on. To run the commands again, first move any files in the new folder back into `run`. Start the earlier version only after every step succeeds.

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

`OTEL_TRACES_EXPORTER`
: Set it to `otlp`, and the built-in Temporal service sends its traces to an [OpenTelemetry](https://opentelemetry.io/docs/specs/otel/protocol/exporter/) collector. The server then takes about a second longer to stop, so that Temporal can send traces that it still holds. Temporal can still drop some from the last seconds. Without the variable, or with `none`, it doesn't send traces.

`XDG_CONFIG_DIRS`, `XDG_CONFIG_HOME`
: Where to find the system and user configuration files on Linux. Windows ignores both variables. See [afakt.toml(5)](afakt.toml.5.md#files).

`AFAKT_WEBHOOKS_GITHUB_SECRET_FILE`
: The path to a protected file containing the secret that signs GitHub webhooks sent to `/webhooks/github`. The server reads the file at startup and removes one trailing line break (LF or CRLF). Without a secret, the server rejects every webhook with status 401.

`AFAKT_STORAGE_ASSETS`
: An absolute path to a folder. The server keeps its built-in database there, in `run/server.db`, in place of any other location.

`STATE_DIRECTORY`
: On Linux, the server uses the first directory that systemd supplies here for `server.db` unless you set `AFAKT_STORAGE_ASSETS` or `storage.assets`.

## Files

`~/Library/Application Support/dev.afakt/run/server.db`
: The built-in database on a Mac, with its lock file `server.db.lock` beside it. It needs an absolute `HOME`. If `HOME` and `AFAKT_STORAGE_ASSETS` both lack a value, the database is in memory.

`~/Library/Application Support/dev.afakt/run/server.db.previous`
: The copy of the database from the last `--try` that succeeded. The next one replaces it.

`~/Library/Application Support/dev.afakt/run/try/`
: The files of a running `--try`, which deletes them at its end. If something killed it, the next one does.

`~/Library/Application Support/dev.afakt/run/server.sock`
: The default socket on a Mac. There's none if `HOME` isn't an absolute path, if the path would be longer than 103 bytes, or if `unauthenticated_binds` doesn't have `unix`.

`~/Library/Application Support/dev.afakt/run/link.sock`
: The socket for model requests on a Mac. There's none if `AFAKT_STORAGE_ASSETS`, or `HOME` when that has no value, isn't an absolute path, or if `unauthenticated_binds` doesn't have `unix`. The server also runs without it, and logs a warning, if the path would be longer than 103 bytes, or if `socket` has the same path. With PostgreSQL behind a connection pooler, there's none either, because the server then has no lock.

`~/Library/Application Support/dev.afakt/run/sign-ins/`
: The server keeps a Claude token in a private folder here while `claude` checks it, and then deletes that folder. After a crash, the next start deletes it. If another user could change `sign-ins` or a folder above it, the server logs a warning and doesn't create secrets. It then also leaves what a crash left there, and a warning gives the path of the folder, so that you can delete it. With `--postgres-url`, the server doesn't create secrets either, but it still deletes what a crash left.

`~/Library/Application Support/dev.afakt/run/server-dump-TIME.txt`
: The stack dump of the server that started at `TIME`, from the last `SIGQUIT`. The file is empty until then. At its start, a server deletes the empty ones and all but the newest four others. With `--postgres-url`, the dumps are here too. If the server can't create the file, it logs a warning and runs without it.

Only `AFAKT_STORAGE_ASSETS` moves the database, its copies, `link.sock`, `sign-ins`, and the stack dumps on a Mac, to `run/` in the folder that it names. A `storage.assets` in a configuration file doesn't. Because each folder has its own database, the server doesn't show the records from the previous folder after you change the variable. `server.sock` doesn't move. To run a second server beside the first, give it another folder, another port, and a `socket` of its own. If one of the two uses `--postgres-url`, give the other folder to that one, because its records aren't in the folder.

On Linux and macOS, the server refuses a folder for `server.db` that's a symbolic link or belongs to another user. It sets the folder's permissions to `0700` and warns if it changes them. This also applies with `--postgres-url`, because the server locks that folder too.

On a Mac, the server leaves old workload folders and disks in place when it starts, and doesn't report them.

To erase the database, stop the server and delete `server.db`, `server.db-journal`, `server.db.previous`, and any `server.db.old.*` folders, because they have the same records. Don't treat `server.db` like a leftover socket file, because afakt has no other copy of its records than the one from `--try`.

The values of secrets stay in your login keychain after you delete the database. In Keychain Access, the names of those items start with `afakt/` and the ID of the database, such as `afakt/deployment_01kd2y8m3zf5s9q7v4x6n0t1ab/`. A new database has another ID, so its server doesn't mention or delete the old items. Before you delete an item, [find out which server it belongs to](../../../../knowledge/engineering/faults/secrets-database-mismatch.md#what-to-do). If an item has the ID of the server's own database but no record there, the server keeps it, and logs a warning for it at each start.

[afakt.toml(5)](afakt.toml.5.md) describes the configuration files that the server reads.

## See also

[afakt-server(1)](afakt-server.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md), [afakt.toml(5)](afakt.toml.5.md), [When something fails](../../../guides/when-something-fails.md)
