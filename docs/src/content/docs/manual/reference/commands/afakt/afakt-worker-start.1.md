---
type: CLI Reference
title: afakt-worker-start(1)
sidebar:
  label: afakt worker start
  order: 5
description: Start the afakt worker and run it until it's stopped.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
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

An unnamed worker only answers health checks. With `--name` on macOS, it connects to Temporal once [no workload has its slot](#crashes-and-restarts-during-a-run), and polls the task queue `agents/NAME` for `AgentLauncher` workflows and `RunHarness` activities. Named startup requires both `--temporal-address` and `--temporal-namespace`. Give each computer its own name, because two workers with the same name share their runs. PostgreSQL and NATS settings have no effect on the worker.

On Linux, a named worker takes no launches yet. It logs the warning `the worker takes no launches` once, never connects to Temporal, and only answers health checks and reports to the server. It does run [workloads from the server](#workloads-from-the-server). A launch that names it stays in its queue. It still needs both Temporal options. Windows has no named worker.

Once it has saved [its ID and run number](#files), a named worker reports to the [server](afakt-server-start.1.md#description) on `link.sock` for as long as it runs. It has one report open at a time. After an answer, the next report follows, but never sooner than ten seconds after the one before it began.

Each report gives the ID, name, run number, sequence number, afakt version, operating system, processor architecture, and hypervisor. The sequence number starts at 1 and goes up with each attempt, also after one that failed. On macOS, the report says `Ready` is true, or false with the reason `LegacyWorkloadBusy` while a workload has the worker's slot. That's while it runs a launch, and while the supervisor of an earlier workload still runs. On Linux, it says `Ready` is false, with the reason `TakesNoLaunchesYet`. A report also lists each start of a [workload from the server](afakt-workload.1.md#workloads-from-the-server) that the worker still has, and takes its slot while its virtual machine isn't proven gone. The worker reads that list from the folders of these workloads before each report. If it can't read one of them or one of its records, the report says that the list isn't complete, and `Ready` is false with the reason `WorkloadFoldersUnread`. The log has the folder's path. It takes no launch then, and looks again at each report. The worker also sends the server the outcome and the end of each such start, and repeats a message until the server answers. Its capacity is the computer's processors and memory, with one workload at a time. Its room for workloads is that capacity less what the computer's owner keeps, which [afakt.toml(5)](afakt.toml.5.md#the-worker-table) sets. By default, that's 8 GiB of memory and no processor. For the memory that each workload takes besides its guest's, it gives 512 MiB, which nobody has measured yet.

## Workloads from the server

The server's answer to a report lists the worker's reservations. No route or command creates such a start yet, so this has no effect today. For each reservation, a named worker does the following on macOS and on Linux amd64:

1. It fetches the images, and checks that the disk has room. If it can't, it tells the server why, and doesn't claim.
2. It writes its intent into a folder of the workload, and claims the start. It sends the same claim again until an answer is on the disk.
3. It downloads the input of the start into a private file, at most 8 MiB, and checks its size and SHA-256. The command gets these bytes once. The worker deletes the file after the virtual machine has gone. A start whose input the server no longer has ends with `input-unavailable`.
4. It boots one virtual machine for the start. The image's command doesn't run if the start has one of its own. Nobody attaches to it. The worker's folder keeps the first 64 MiB of each output stream, in the files `stdout` and `stderr`. The server doesn't get the output.
5. After the command ends or a stop, it sends the server the outcome and the end.

Each start gets one boot at most. If the boot fails, the start ends. A stop sends the command `TERM`, and `KILL` once the grace period is over. A supervisor that doesn't answer within one second ends at once, with its virtual machine.

At the deadline of a start, the worker stops the command in the same way, and the start fails with `deadline-exceeded`. At the end of the workload's time to live, the reason is `ttl-expired`. Both times come from the stored receipt, so a restart doesn't move them. The files stay.

**If you stop or restart the worker, its running workloads end.** The command gets `TERM`, and the server shows the start as `lost`. Its files stay, and it never boots again. A claimed start that hadn't begun to boot boots after the restart.

If the worker can't read the computer's memory, it doesn't send a report, and logs `worker report failed` with `read the total memory` and the reason. It tries again every ten seconds.

The server answers after ten seconds at the latest, and the worker waits up to 20 seconds. A launch doesn't wait for a report.

After an error, the worker waits ten seconds and tries again. It never gives up. You don't have to restart it after the server was away, updated, or restarted. A failed report doesn't end the worker or a launch, and health checks and polling go on.

The worker logs `server acknowledged worker report` for the first accepted report, and again when reports get through after an error. A warning, `worker report failed`, gives the reason. The worker logs it once, and again only when the reason changes. If another worker has the name, the warning is `another worker has this name. Restart with a different --name, or if that worker is gone for good, run: afakt worker remove NAME`. The worker keeps trying, although stopping the other worker doesn't free its name. When you stop a worker, it logs nothing about its reports.

If someone [removes the worker](afakt-server-start.1.md#description) on the server while it runs, it logs `the server removed this worker, so it registers with a new ID`. It saves a new ID with run number 1, and reports it at once. It loses the labels that people gave it. Its launches, health checks, and polling go on. If it can't save the new ID, it logs the reason and tries again every ten seconds, and doesn't send a report until then. If the server removes the new ID too, the worker waits ten seconds between its reports.

On macOS, a named worker runs one launch at a time, because each launch gets a virtual machine of its own. Other launches wait in the queue until the running one has ended, in no promised order. See [how long a launch can wait](#how-long-a-launch-can-wait) and [what a crash or a restart does to a run](#crashes-and-restarts-during-a-run).

`afakt worker start` starts `afakt-worker` from the same release directory as `afakt`. The worker reads the configuration and takes the same options when you run it directly.

Each log entry is a JSON object on standard error.

## Options

`--port PORT`
: Listen on this port, from 0 to 65535. With 0, the system picks a free port, and the log shows it.

`--name NAME`
: Worker name for Temporal agent launches. Must match `^[a-z][a-z0-9-]{0,62}$` and requires `--temporal-address` and `--temporal-namespace`. Give each computer its own name, because two workers with the same name share their runs.

`--temporal-address ADDRESS`
: Address of the Temporal frontend. Required with `--name`.

`--temporal-namespace NAMESPACE`
: Temporal namespace to poll. Required with `--name`.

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

## Connecting a remote Mac worker

A worker on another Mac reaches the server's built-in Temporal and model socket over two OpenSSH reverse forwards. A worker on the server's own Mac doesn't need a forward.

1. Read the server's log for `temporal` (the frontend address) and `namespace`. With the built-in Temporal, the namespace is `afakt`, and a server with a folder for data keeps its address from one start to the next. It gets a new one if another program has the port, or if its file `builtin-temporal.port` is missing or damaged. A server without a folder gets a new one at each start. After a change, the forwards and the workers need the new address. [Check each worker](#before-you-restart-a-worker) before you restart it.
2. The model socket is `$HOME/Library/Application Support/dev.afakt/run/link.sock` on both computers, unless `AFAKT_STORAGE_ASSETS` moves it. Only a server creates that folder. If the worker's Mac doesn't have it yet, create it with mode `0700`. Delete any `link.sock` left by an earlier connection before reconnecting, because OpenSSH doesn't delete it and otherwise refuses the forward.
3. On the server's computer, as the server's user, run the forwards with a login as the worker's user:

```sh
ssh -N -o ExitOnForwardFailure=yes \
  -R "127.0.0.1:17233:$TEMPORAL_FRONTEND" \
  -R "$WORKER_LINK:$SERVER_LINK" \
  "$WORKER"
```

4. Put the [agents image](afakt-workload-create.1.md#afakts-private-image) in the worker's cache. On the server's Mac, run it once, which checks the publishing workflow's signature and downloads the image:

   ```sh
   afakt workload run --local --rm --image ghcr.io/tbhb-dev/afakt-workload-agents@DIGEST -- claude --version
   ```

   For a worker on another Mac, copy the `blobs` folder (`~/Library/Caches/dev.afakt/blobs`) from the server's Mac to the same path under the worker's home directory. Both Macs need the same CPU type, and the user who runs the worker must be able to read the copied files. The worker reads only its Mac's cache and doesn't check the signature. If a part is missing, the launch fails, and the worker's log says that the image isn't in this Mac's cache.

5. Start the worker with its unique name:

```sh
afakt worker start --name alpha --temporal-address 127.0.0.1:17233 --temporal-namespace NAMESPACE
```

6. Start a run on the server's Mac, as the server's user, with a request to the server's socket. `DIGEST` is the one from step 4, and the server needs a ready [LLM profile](afakt-llm-profile-create.1.md), such as `claude-code:primary`:

```sh
curl -i --unix-socket "$HOME/Library/Application Support/dev.afakt/run/server.sock" \
  --json '{"worker":"alpha","harness":"claude","llmProfile":"claude-code:primary","imageDigest":"DIGEST","prompt":"Reply with READY"}' \
  http://localhost/api/v1/agent-launch-requests
```

The response has the launch's ID and, in its `Location` header, where to [read the run's result](afakt-server-start.1.md#read-the-result-of-a-launch) on the same socket. See [the server's launch route](afakt-server-start.1.md#start-an-agent-launch) for the fields, their limits, and the answers. No `afakt` command starts a launch yet.

### How long a launch can wait

A launch waits at most an hour for its worker, counted from its submission. Then it never starts. Because each worker runs one launch at a time, waiting for a busy one counts too, and a launch behind a long run may never start.

The wait takes nothing from the run. Once a worker takes a launch, the run has the whole [time limit](afakt-server-start.1.md#start-an-agent-launch) of its request: 30 minutes without one, and up to 2 hours. After that, removing the workload can keep the worker busy for up to a minute more.

The server ends each launch's workflow an hour, the time limit, and 2 minutes after the submission. If no worker polls, a read of the launch can answer `running` until then.

### Crashes and restarts during a run

A worker crash ends its run. The launch's workflow then ends in a failure or a timeout, and afakt makes one attempt per launch.

Each virtual machine has a supervisor, `afakt-workload`. Once the supervisor notices that the worker has gone, it sends the agent a `SIGTERM`. An agent that's still there after 10 seconds gets a `SIGKILL`. If even that hasn't ended it 30 seconds later, the supervisor turns the machine off. Expect the old machine to disappear within about 10 seconds. A guest that doesn't answer can take about 40.

The supervisor keeps the slot locked until it exits. On restart, use the same folder for workload state. The name can be a new one, because the worker looks at the slot of every name that it had in that folder. Before it connects to Temporal, it waits until all are free, with no time limit, and looks again every two seconds. Health checks and reports go on meanwhile. After a launch, it looks again before each poll, so it takes the next one only once the supervisor has ended. A file of a slot that it can't read or try counts as held.

In the log, `worker slot check` names each workload whose supervisor still runs, and `worker slot free` follows once they've all ended. A workload that doesn't end can still be at work. [Save the files that you need](#before-you-restart-a-worker) first, because deleting it ends everything in it and removes its files. Then run `afakt workload delete --local ID` with that ID. The worker goes on by itself. Queued launches remain in the queue, within [the hour](#how-long-a-launch-can-wait) that each one has.

### Before you restart a worker

Stopping a worker ends the launch that it runs, and deletes the launch's workload with its files. You can't undo that. Look at the worker's own computer first, whatever the server says. A 404 for a launch's result only means that Temporal has no record of the launch, and its agent can still be at work. If the worker has stopped already, its launch has ended too, and you can start it again.

1. On the worker's computer, as the user who runs the worker, list the workloads. If the worker has an `AFAKT_STORAGE_ASSETS`, set the same value.

   ```sh
   afakt workload list --local
   ```

   Look for workloads that are `running`. The list shows the newest 30. If a note says that there are more, pass its total to `--limit`.

2. Find out which of them belongs to a launch. A launch always has the image `ghcr.io/tbhb-dev/afakt-workload-agents`, and a workload that you started yourself can have it too. If you can't tell, treat it as a launch. The workloads that you started yourself go on without the worker.

3. Copy out the files that you need while the workload still runs. afakt deletes them when the launch ends, also after a success, and that can happen at any moment. This saves `/workspace`:

   ```sh
   afakt workload exec --local ID -- tar -cf - . >workspace.tar
   ```

   The agent can change files during the copy. Don't unpack the archive on your computer, because its files [can start programs there](../../../guides/workloads/take-work-out.md). Unpack it in another workload.

4. Wait until the list no longer has the workload. A run lasts up to its [time limit](afakt-server-start.1.md#start-an-agent-launch), at most 2 hours. Removing the workload can take a minute more. Then [read the result](afakt-server-start.1.md#read-the-result-of-a-launch), and save it if the server still has it.

5. Look at the list again right before you stop the worker. As long as it reaches Temporal, it takes the next launch from its queue by itself. Then start it again with the same name and the same folder for workload state.

### Security notes

- The worker's connection to Temporal isn't encrypted. Use an address on the same computer, or the SSH forward shown earlier.
- A named worker doesn't check the signature of the image in its cache. Only the server's Mac checks it, when you download the image there before copying `blobs`.
- The prompt and the answer stay in the workflow history of Temporal in readable form. With the built-in Temporal server, history stays for 24 hours after a run ends, in the server's folder for data. Without a folder, it's in memory, and a restart of the server erases it. With an external Temporal server, it follows that namespace's retention period. Never put a secret into a prompt.
- Whoever can write to a worker's queue (`agents/NAME`) starts an agent on that host with the server's LLM profiles. The built-in Temporal listens only on loopback (`127.0.0.1`) with no sign-in (`tbhb-dev/afakt#1391`), and the OpenSSH forward exposes it on the worker's loopback address. Temporal doesn't check the caller today, so any account on either computer can start runs and read prompts and answers. Use only computers where you trust every account.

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

A named worker keeps these files beside its workloads, in `$HOME/Library/Application Support/dev.afakt/state` on a Mac. On Linux, they're in `$HOME/.local/share/afakt/local`, or in `$XDG_DATA_HOME/afakt/local` if you set that variable. If you choose a folder for assets with `AFAKT_STORAGE_ASSETS` or `storage.assets`, look in `local` under that folder.

The folders of [workloads from the server](afakt-workload.1.md#workloads-from-the-server) are beside that one, in `managed`. Each has the records of its start, which the worker and the workload's supervisor write. From them, the worker knows if a command may have run, and since when. A virtual machine counts as gone once no process holds the folder's lock and the supervisor's process has ended. The worker or the supervisor also has to delete the files of its boot.

`worker.json`
: The worker's ID and run number. The first run is 1. Each restart keeps the ID and adds one to the number, even if you change the name. After a removal, the worker writes a new ID with run 1. The worker logs both once it saves them. The last possible run number is 9,007,199,254,740,991. After that the worker leaves the file alone. If it can't read or save the file, it keeps taking launches and tries again every 10 seconds.

`worker.lock`
: An empty file that the worker locks while it uses the ID. Another worker waits for the lock before it reads the ID. It can still take launches while it waits.

`.worker-NAME`
: The slot of the worker with this name. It holds the ID of the last workload, and that workload's supervisor keeps it locked. The worker creates it at the first launch.

If you run two workers together, give each its own state folder. In a shared one, each also waits for the launches of the other. Don't copy these files to another computer. That gives two workers the same ID.

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-server-start(1)](afakt-server-start.1.md), [afakt.toml(5)](afakt.toml.5.md)
