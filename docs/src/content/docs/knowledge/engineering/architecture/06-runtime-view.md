---
description: How an agent launch, a model request, a tool call, a session, suspend and resume, a restart, a fault and an upgrade run.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T17:00:41Z"
status: draft
updated: "2026-12-29"
tags: [afakt, architecture]
title: Runtime view
type: Architecture Overview
sidebar: {order: 6}
---

# 6. Runtime view

## Agent launch

A caller creates an agent, and afakt creates each of its launches. [Agent execution](agents/execution.md) has the steps of a launch. In the planned design, three workflows share the work:

1. The [agent dispatcher](../../terms/agent-dispatcher.md) in the server checks the launch and writes the spec of its workload. At the end, it makes the result.
2. The [workload dispatcher](../../terms/workload-dispatcher.md) in the server gets the workload a worker, as [Workload scheduling](workloads/scheduling.md) describes.
3. The [workload runner](../../terms/workload-runner.md) on that worker claims the workload. The worker's program then boots it, and cleans up after its end.

## Workload input and output

Each piece of content has two parts: an object in the NATS object store, and a record of it in the database. To store one, the server writes the record with the state `writing`, then puts the object and reads it back. After that it sets the state to `available`, and only then does it answer.

Owners upload an input through `POST /api/v1/workload-inputs`, together with its size and SHA-256 digest, and receive a reference. Reading an input comes later, with a route that creates a workload on the server.

Every start has two output streams, `stdout` and `stderr`, and each is in one of these states:

| State | Meaning |
| --- | --- |
| `open` | More output can arrive. |
| `complete` | No more arrives, and the stream has the size that it should have. |
| `empty` | As `complete`, with a size of zero. |
| `missing` | Some of the stream can't come back anymore. |

`GET /api/v1/workloads/{id}/starts/{start}` returns the state of both, and `outputMissing` for the whole start.

To send output, a worker posts one part at a time to `/v1/starts/{id}/output` on `link.sock`. It names itself, its run, and the reservation number, and it gives the stream, offset, and digest of the part. Only the worker that has claimed the start gets through, and each part has to follow directly on the last one. Sending the same part again gets the same answer.

A part has at most 128 KiB. Streams take 320 parts and 8 MiB, and both of them together at most 12 MiB. Going beyond one of these marks the stream as `missing`, and the answer tells the worker to stop. Today's workers don't send output yet, and agent launches return their results another way.

For reading, the owner calls `GET /api/v1/workloads/{id}/starts/{start}/output/{stream}` with an offset and a size, also after the worker is gone. Each answer has at most 1 MiB of raw bytes and two headers. `Afakt-Output-End` says where it stops, and `Afakt-Output-State` names the state of the stream. Before the first byte leaves, the server checks the size and digest of every part. For a damaged or lost part, it returns `content-damaged` instead of a shorter answer. These bytes come from a guest. Their type is `application/octet-stream` with `nosniff`. Logs never contain them.

## A claimed start

### Entries in a report

In each report on `link.sock`, a named worker can list the starts that it has. For each one, it gives the ID, the reservation number, and a phase: `preparing`, `starting`, `running`, or `ending`. After the main process has started, the entry also has that time. A list has at most 128 entries. If it's longer, the server refuses the whole report. Two more fields say whether the list is complete, and which control number the worker stored last.

The server keeps the first time that it gets for a main process, and neither a later report nor an older one can move it. It accepts a report with a start that it doesn't know, or that belongs to another worker. The database keeps the progress of a preparation, and has no column for the phase yet.

### Preparation

Before the claim, the worker asks `/v1/starts/{id}/preparation` what to prepare, with its ID, its run, and the reservation number. The answer lists:

- The image reference, as the workload's caller wrote it.
- The digest that the start records for that image.
- The size of the guest.
- The disks.

Commands, environments, inputs, folders of repositories, and credentials stay on the server. The server turns other senders away before it looks at the image. A start without a digest gets `image-not-resolved`, which today is every start, because the routes that create one don't exist yet.

### Claim

Before a worker boots anything, it claims the start on `link.sock`, at `/v1/starts/{id}/claim`, with its ID, its run, and the reservation number. In one transaction, the server stores the run, the worker's next control number, the time, the deadline, and the workload's first claim. From then on, the workload's disks count as being on that worker. A receipt goes out after the commit, never before.

A stored claim counts before any other check. If the answer got lost, the worker asks again and gets the same receipt, even from a server that restarted meanwhile. After a restart of the worker, its new run gets the receipt once it has registered with a report. The receipt also says whether somebody has stopped the start since. An ended start gets its outcome in place of a receipt. The server refuses old runs, old numbers, and stops.

Workers don't send claims yet.

### Refusal

A worker that can't prepare a reserved start posts the reason and a short text to `/v1/starts/{id}/refusal`. What happens next depends on the reason:

- **The start can't run anywhere,** as with `image-not-found` or `image-invalid`. It ends as `failed` with that reason, and gives its room back.
- **It doesn't work now,** as with `disk-full`, `registry-unreachable`, or any reason that the server doesn't know. The server withdraws the reservation, which frees the room, and keeps the reason with the worker's name. The next try is due after a minute, and the delay doubles with each failure, up to ten minutes. The start keeps its age.

`GET` on a withdrawn start shows it as `waiting`, with `refusal` and `retryAfter`. Sending the same refusal again doesn't change anything. After a claim, the server rejects it. Putting a withdrawn start back on the list is the job of the planned scheduler.

### Input of a claimed start

`GET /v1/starts/{id}/input` sends a worker the input of a start that it has claimed, after the same three values as above. Before the first byte leaves, the server reads the whole object from the content store and compares its size and digest with the record. Both travel in front of the content, as `Content-Length` and `Afakt-Content-Digest`.

- A start without an input gets 204.
- Before the claim, for another worker or an old run, and after a stop or the end, the code is `input-not-accepted`.
- A lost or damaged object is `input-damaged`.

At most four transfers run at once, and each one ends after five minutes. No worker fetches an input yet.

### A reservation without progress

The server with the database lock checks the unclaimed reservations when it starts, and then every five seconds. It withdraws one whose worker hasn't reported for 30 seconds. That doesn't count against the start.

It also withdraws one whose preparation gets no further for two minutes, and counts that like a refusal with a later retry. Progress counts, not time: the report's entry has a number that grows, and a download of ten minutes stays as long as its number goes up. After a restart, both limits count from the start of the server. The worker learns from the next answer that it has to stop the preparation.

Reports can also arrive from a worker that takes no work, for example without a connection to Temporal. If two minutes after the reservation they haven't listed the start, the server withdraws the reservation and sets the worker's `Ready` to `false` with the reason `NotPolling`. It then asks Temporal for the last time that the worker's poller, whose identity is the worker's ID, asked the queue `workloads/WORKER_ID` for work. A later poll clears the mark, while reports and server restarts leave it. If Temporal doesn't answer, marks don't change. No worker polls that queue yet.

A claimed start is different. After a minute without a report, `GET` shows it as `unreachable`, which the server works out at each read. It keeps its room for as long as the worker stays away.

### Outcome and end

Sometimes a worker knows how the main process ended, but can't confirm that the virtual machine is gone. It then posts the outcome to `/v1/starts/{id}/outcome`, with its own ID, run, and reservation number. The message has the exit code or the reason why there's none, the times, and for each output stream the size and whether something is missing. `GET` on the start shows the outcome at once. Because the virtual machine may still exist, the start stays `claimed` and keeps its room. A deadline, a stop, or a loss that the host saw counts in place of the guest's exit code. The first outcome stays, and a repeated message gets the same answer.

Once the virtual machine is gone, the worker posts the end to `/v1/starts/{id}/end`. Beside what an outcome message has, it says whether a marker for the container existed. In one transaction, the server closes both output streams and ends the start, which gives the room back. An outcome that's already stored stays. Otherwise, the end brings it. The server also compares each stream's stored bytes with the expected size. If some didn't arrive, the stream is `missing`, whatever the worker says.

A late or repeated end doesn't change anything, so a newer start of the same workload keeps its room.

### Stop

To stop a start, its owner calls `POST /api/v1/workloads/{id}/starts/{start}/stop`, with a `terminationGrace` of up to 60 seconds in place of the default 10. That mark never goes away, so a second stop doesn't change anything, not even the grace. Without a claim, the start ends at once as `stopped`, with empty output, and gives its room back. After the claim, it keeps its room until the worker confirms the end, and the stop gets the next control number of that worker. Claims and stops share one sequence. An outcome that's already there doesn't change.

### Stops in the answer

After ten seconds at the latest, each report gets its answer, with every pending stop of that worker. For each stop, it gives the start and the reservation number, and also why and with which `terminationGrace`. It also has the latest control number. The worker stores that number and repeats it in its next report. Until the server has the end, each answer has the stop again, so a lost answer doesn't lose a stop.

Entries for a start that the server doesn't know get a stop as well, and so do entries for an ended start or another reservation. Each of these stops has the mark `unknown`. For one of them, the worker removes only the virtual machine of that start and reservation.

A new stop ends the wait of the open report at once. It doesn't if the report already repeats the stop's number, or has no number, so server and worker never go round in a quick loop. A replaced report gets an empty answer.

### A lost start

A report ends a claimed start as `lost` if it leaves the start out, but only under three conditions. Its list says that it's complete, it's the newest report of the worker's current run, and its control number is at least the one of the claim. In that case, an outcome that's already known stays, and each output stream that's still open becomes `missing`. To find out what the command did, somebody can still look at the files on the worker, because the server doesn't delete any. Silence isn't enough.

## Model request

![Model request path from the harness through the guest connection and the model endpoint to the LLM gateway](./model-request.d2)

1. Configure the harness's base URL to point at `llm.afakt.internal`. A DNS stub in the guest returns a synthetic address, and `afakt-guest-agent` captures the connection and opens `CONNECT` on the hop.
2. The [model endpoint](../../terms/model-endpoint.md) ends the harness's Transport Layer Security (TLS) session with a certificate from the [workload certificate authority](../../terms/workload-certificate-authority.md). Its signing key stays in the supervisor. Before sending the request, the proxy checks that the `CONNECT` authority, the TLS server name, and `Host` agree, then sends one `POST /v1/llm/requests` on the supervisor connection with the harness's request as its body.
3. The LLM gateway binds the request to the launch of this workload and boot. It finds that launch, and with it the agent, from the link's SPIFFE Verifiable Identity Document (SVID) and its own records. It writes the request record before it routes. If it can't write the record, nothing goes upstream.
4. Next, the gateway reads the body to its end and checks the account's state, the spend caps and the launch's model.
5. It puts the credential in place of the placeholder and forwards the request with every other byte unchanged. It takes any method and path, but only ever connects to the provider's own host. While the response streams back, compressed or not, the gateway passes on each chunk unchanged as it arrives. afakt doesn't search the response for secrets. After a response that breaks off, the gateway resets the stream, so that no part looks complete. When the response ends, the gateway bills the usage and completes the record.

Ending the launch cuts every stream within a second of the commit, and later requests get `403 launch-not-running`.

## Tool call

1. Harness calls go to `mcp.afakt.internal`, which reaches the Model Context Protocol (MCP) gateway through the workload proxy's tool endpoint in the same way as a model request.
2. At the launch's first MCP request, the gateway lists each allowed upstream with its credential and builds the launch's tool table, and stores its digest. From then on the table can narrow but never widen.
3. For each `tools/call` the gateway maps the exposed name through the tool table and decides again with the agent's creation-time entitlements and the current policy. It writes the intent record before dispatch. With no record, there's no call.
4. A call that needs approval waits for the writer lease holder or the profile's unattended rule. Meanwhile the gateway sends progress so the harness doesn't give up, and answers before the harness's own deadline.
5. Next, it injects the upstream's credential, dispatches and checks the result for echoed credentials. It never retries a call whose upstream may have acted. After a restart, open calls end `interrupted`.

## Session, attach, and takeover

[Sessions](agents/execution.md#sessions-and-agent-start) in the agent execution design has the steps.

## Workspace preparation

1. Before the server creates the workload, it resolves the repository and ref to a start commit and [picks a workspace image](workspaces/contents.md#picking-an-image). A [workspace without a repository](workspaces/contents.md#a-workspace-without-a-repository) skips this step, and starts empty.
2. The worker pulls the image into its cache, if there is one, and only then [claims the workload](workloads/scheduling.md#from-the-reservation-to-the-start). It makes the two blank writable disks and takes a warm single-use guest, which has had its scratch disk since boot. `afakt-workload` hot-attaches the two disks with write access, and the image without it, then calls `workspace.hydrate`.
3. With a repository, the guest checks out the start commit from the image and answers. Only then does the repository's setup script run. Without one, the guest mounts the disks and answers. Whether a hydration may start from an older image and fetch the rest from the forge is an [open question](workspaces/contents.md#open-question).

On `main`, nothing claims a workload yet. A start checks the free disk space first, and then fetches the images and checks each part by its digest, before the supervisor runs.

[Hydration](workspaces/contents.md#hydration) has the details.

## Suspend and resume

1. After the [auto-suspend delay](workspaces/suspend-and-resume.md#auto-suspend-delay) without a use of the workload (proposed 5 minutes), one guarded update of the server stops new launches and starts. Then the workspace is `suspending`, and the workload `terminating`.
2. Since the end of the workload, the host has `/output` and its patch, or the [archive of its files](workspaces/contents.md#the-archive-of-the-files) without a repository. At that end, the guest synced and unmounted its disks, and raised the disk generation.
3. Next, the worker packs the workspace and home disks into encrypted chunks with the workspace's data key, and stores them as Open Container Initiative (OCI) artifacts in its cache and the server's registry. Once they're stored, the workspace is `suspended`, and the workload `terminated`.
4. A resume moves the workspace to `resuming` and creates a new workload. Its worker gets, checks, and decrypts the disks. It then takes a warm guest for them. After a check of the generation in the guest, the harness continues its session.

[Suspend and resume](workspaces/suspend-and-resume.md) has the details.

## Restarts

On `main`, a restarted worker doesn't adopt a supervisor yet, and a launch ends with its worker. A named worker on a Mac that starts while an old supervisor still runs does this:

1. It tries the lock of every `.worker-NAME` file in its folder, also those of earlier names, without waiting.
2. Its health check and its reports begin. As long as a supervisor keeps one of them locked, each report says that the worker isn't ready, with `LegacyWorkloadBusy`.
3. It looks again every two seconds. Once all locks are free, it connects to Temporal and takes launches.

A named worker also keeps the workloads that come from the server, in folders of their own beside those of local ones. After a restart, and before each report:

1. It stores the control number of the last answer.
2. It reads each of these folders: the lock first, then the records. Whatever it can't read, or finds contradicting another record, is no evidence, and the report then says that its list isn't complete and the worker isn't ready, with `WorkloadFoldersUnread`.
3. It sends an entry for each start, until the server has had its last word and the virtual machine is gone. A virtual machine that isn't proven gone takes the worker's slot.

The supervisor of such a workload records what happens to its command, each record before the step that it allows:

1. The start and its reservation are in the folder before anything boots there. No worker launches such a workload yet.
2. Right after `container.create`, which doesn't start anything, the supervisor writes a marker with the start, the reservation, the attempt, and the identity of this boot. Without the marker on the disk, nothing starts, and nobody can attach. It says that a command may have run, and never that one has.
3. At the first successful answer to `container.start`, or at `container.exited` if that comes first, it takes the start time from the host's clock. It writes that once, and tries again after a failure.
4. The exit status and the end time follow the start time onto the disk, once the main process has exited. The guest's own times don't count anywhere.

Slow work on the folders, such as deleting the boot files of a dead supervisor, starts after the first report. The worker then tells the server how each start ran, from the folders alone:

1. An exit status goes to the server at once, as an outcome. The server keeps the room of the start, because its virtual machine may still run.
2. To prove that the virtual machine has ended, the worker checks that no process holds the folder's lock or still runs as its supervisor, and that the boot files don't exist anymore. Only then does the end go, with a note whether there's a marker. With a marker and no exit status, its reason is `lost`: the command may have run, so the worker doesn't start it again. Without a marker, it's `not-started`, because the command didn't run.
3. The worker repeats a message with a pause that grows up to a minute, also after its own restart. Once the server answers, it writes the answer into the folder and leaves the start out of its reports. The files stay.

For these workloads, `--local` commands answer with a refusal. In the folders of local ones, the worker looks only at the locks of its slot.

The design goes further:

- **Worker or server restart.** Workload supervisors keep running. The worker's program finds them through the folders of its workloads. It adopts each one, and sends the output from the last position that the server has. The dispatchers in the server go on too, and [the server's own checks](workloads/scheduling.md#failures) replace one that's missing.
- **What doesn't survive.** If the worker can't adopt a guest, the workload is `lost`, and a launch in it ends `lost` `guest-lost`. On vz the VM runs inside `afakt-workload`, so a supervisor crash there has the same result. A server restart interrupts the turn of an agent that runs over the Agent Client Protocol, because [the session runs in the server](agents/execution.md#a-lost-session-owner). On another provider the guest can keep running after its supervisor stops. Whether a new supervisor can re-key that guest is open.
- **Guest agent restart.** s6 restarts `afakt-guest-agent`. The workload's containers, their tasks and the pinned eBPF hooks survive, and the guest redials the hop. A dropped tunnel replays its task log from the last offset.

## Fault, response, and alarm

1. The code that runs into a fault reports it, or a [detector](fdir/detectors.md) finds it. The system that handles the fault tries to fix it, and the [fault manager](fdir/index.md) responds if it affects others. Both of these are proposals.
2. If that fails or can't apply, `RaiseAlarm` opens or updates the alarm occurrence for its subject in one transaction and starts `RespondToAlarm`.
3. The first responder in the alarm's chain takes a turn. An agent responder starts with the alarm's procedure as its skill and acts within its authority levels.
4. A responder that declines, fails verification, runs out of time or needs more authority passes the alarm to the next responder. The chain ends with the operator. The detector clears an occurrence. A responder can't.

Quarantine is the strongest automatic response. It records a latch outside the guest and pauses the VM. Next, it refuses new connections and cancels upstream calls. After that, it revokes the launch's authority and closes the session. Last, it snapshots the VM and destroys it or holds it.

## Upgrade

1. `afakt self-update`, or the server for its workers, downloads a release. It verifies the signature and digest. Then it swaps the binary by rename.
2. On a reload signal the new process inherits the listening sockets. After that, the old one drains, hands over the list of guests to adopt and exits. On macOS and Linux, clients see a short pause. Windows closes and reopens its listeners, and clients retry. A failed handover leaves the old process serving.
3. After its start, the new server [replaces the open dispatchers](workloads/scheduling.md#updates), and the new ones go on from the database. Workload supervisors keep running across the handover, and the new worker adopts them.
4. Workers follow the server's desired version. The server accepts workers at its own version and the one before.
