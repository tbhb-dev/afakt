---
description: How an agent launch, a model request, a tool call, a session, an idle conversation, a restart, a fault and an upgrade run.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T17:00:41Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Runtime view
type: Architecture Overview
sidebar: {order: 6}
---

# 6. Runtime view

## Agent launch

[Agent execution](agents/execution.md) traces a launch from the [task or conversation](agents/tasks-and-conversations.md) that creates it.

1. For a new launch, the [agent dispatcher](../../terms/agent-dispatcher.md) checks the request and writes its workload spec.
2. Using the [scheduler](workloads/scheduling.md), the server records a reservation. Once the worker gets it in a report answer, it prepares and claims the workload before boot.
3. After the claim, the worker starts the supervisor. On restart it adopts any supervisor still running. While the [Workload workflow](workloads/workflows/workload/index.md) tracks the lifecycle, the agent dispatcher waits for the outcome on the instance row.

## Workload input and output

Each piece of content has two parts: an object in the NATS object store, and a record of it in the database. To store one, the server writes the record with the state `writing`, then puts the object and reads it back. After that it sets the state to `available`, and only then does it answer.

Owners upload an input through `POST /api/v1/workload-inputs`, together with its size and SHA-256 digest, and receive a reference. Reading one comes with the new server. `afakt-server-next` takes the upload at `POST /api/v1/workloads/inputs`. The `stdinContent` field of a container holds the reference.

After its claim, the worker reads the input from `GET /v1/workload-instances/{id}/input`. The main process gets every byte, then the end of its input. While a workload that hasn't ended refers to it, the input stays.

Every instance has two output streams, `stdout` and `stderr`, and each is in one of these states:

| State | Meaning |
| --- | --- |
| `open` | More output can arrive. |
| `complete` | No more arrives, and the stream has the size that it should have. |
| `empty` | As `complete`, with a size of zero. |
| `missing` | Some of the stream can't come back anymore. |

`GET /api/v1/workloads/{id}/starts/{start}` (the route name on `main`) returns the state of both, and `outputMissing` for the whole instance.

To send output, a worker posts one part at a time to `/v1/starts/{id}/output` (the route name on `main`) on `link.sock`. It names itself, its run, and the reservation number, and it gives the stream, offset, and digest of the part. Only the worker that has claimed the instance gets through, and each part has to follow directly on the last one. Sending the same part again gets the same answer.

A part has at most 128 KiB. Streams take 320 parts and 8 MiB, and both of them together at most 12 MiB. Going beyond one of these marks the stream as `missing`, and the answer tells the worker to stop. Today's workers don't send output yet, and agent launches return their results another way.

For reading, the owner calls `GET /api/v1/workloads/{id}/starts/{start}/output/{stream}` with an offset and a size, also after the worker is gone. Each answer has at most 1 MiB of raw bytes and two headers. `Afakt-Output-End` says where it stops, and `Afakt-Output-State` names the state of the stream. Before the first byte leaves, the server checks the size and digest of every part. For a damaged or lost part, it returns `content-damaged` instead of a shorter answer. These bytes come from a guest. Their type is `application/octet-stream` with `nosniff`. Logs never contain them.

## A claimed instance

### Entries in a report

In each report on `link.sock`, a named worker can list the instances that it has. For each one, it gives the ID, the reservation number, and a phase: `preparing`, `starting`, `running`, or `ending`. After the main process has started, the entry also has that time. A list has at most 128 entries. If it's longer, the server refuses the whole report. Two more fields say whether the list is complete and which `control` number the worker stored last. In the design, the server keeps each report open for up to 10 seconds and answers when that number changes. Its answer includes the full `reservations` and `stops` lists.

The server keeps the first time that it gets for a main process, and neither a later report nor an older one can move it. It accepts a report with an instance that it doesn't know, or that belongs to another worker. The database keeps the progress of a preparation, and has no column for the phase yet.

### Preparation

Before the claim, the worker asks `/v1/starts/{id}/preparation` what to prepare, with its ID, its run, and the reservation number. On `main`, the answer lists:

- The image reference, as the workload's caller wrote it.
- The digest that the instance records for that image.
- The size of the guest.
- The disks.

The answer doesn't have commands, environments, inputs, folders of repositories, or credentials. The server turns other senders away before it looks at the image. An instance without a digest gets `image-not-resolved`, which today is every instance in the program in use. On `main`, `POST /api/v1/workloads` exists only in the new tree, behind `cmd/afakt-server-next`, and the program in use doesn't have it yet.

In the design, the preparation answer also includes `workloadID`, and the claim receipt includes `command` and any `llmProfile`. After the claim, the worker fetches standard input. The values of [credentials](../../rfcs/0009-credential-brokering/rules.md) never go to the worker. In the first version, the supervisor requests them with its instance and claim, and passes each one on to the [workload proxy](workloads/supervision.md). It doesn't keep a copy. A [later step](../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps) replaces the claim with a token for the workload API.

### Claim

Before a worker boots anything, it claims the instance on `link.sock`, at `/v1/starts/{id}/claim`, with its ID, its run, and the reservation number. In the design, it writes its intent to disk first and asks again every 10 seconds without an answer. In one transaction, the server stores the run, the worker's next control number, the time, the deadline, and the workload's first claim. From then on, the workload's disks count as being on that worker. A receipt goes out after the commit, never before.

A stored claim counts before any other check. If the answer got lost, the worker asks again and gets the same receipt, even from a server that restarted meanwhile. After a restart of the worker, its new run gets the receipt once it has registered with a report. The receipt also says whether somebody has stopped the instance since. An ended instance gets its outcome in place of a receipt. The server refuses old runs, old numbers, and stops.

Workers don't send claims yet.

### Refusal

A worker that can't prepare a reserved instance posts the reason and a short text to `/v1/starts/{id}/refusal`. What happens next depends on the reason:

- **The instance can't run anywhere,** as with `image-not-found` or `image-invalid`. It ends as `failed` with that reason, and gives its room back.
- **It doesn't work now,** as with `disk-full`, `registry-unreachable`, or any reason that the server doesn't know. The server withdraws the reservation, which frees the room, and keeps the reason with the worker's name. On `main`, the store records `retry_after` on the instance row, starting at a minute and doubling with each failure up to ten minutes. In the design, the scheduler can try another worker in its next pass. It leaves out the worker that refused until its retry time. The instance keeps its age.

`GET` on a withdrawn instance shows it as `waiting`, with `refusal` and `retryAfter`. Sending the same refusal again doesn't change anything. After a claim, the server rejects it. In the design, a withdrawn instance is eligible on the next pass. The worker that refused waits until its retry time.

### Input of a claimed instance

`GET /v1/starts/{id}/input` sends a worker the input of an instance that it has claimed, after the same three values as above. Before the first byte leaves, the server reads the whole object from the content store and compares its size and digest with the record. Both travel in front of the content, as `Content-Length` and `Afakt-Content-Digest`.

- An instance without an input gets 204.
- Before the claim, for another worker or an old run, and after a stop or the end, the code is `input-not-accepted`.
- A lost or damaged object is `input-damaged`.

At most four transfers run at once, and each one ends after five minutes. No worker fetches an input yet.

### A reservation without progress

Missed reports can expire a reservation. At startup and every five seconds, the server holding the database lock withdraws unclaimed reservations from workers that have been silent for 30 seconds. This doesn't count as a failed preparation.

A separate timer starts with the reservation and resets on each advance the worker reports. When two minutes pass without progress, the server withdraws the reservation. After a restart, both limits count from the start of the server, as on `main`. In its next report answer, the worker gets a stop for that preparation.

A claim reserves room during silence. After a minute without a report, `GET` shows the instance as `unreachable`.

### Outcome and end

Sometimes a worker knows how the main process ended, but can't confirm that the virtual machine is gone. It then posts the outcome to `/v1/starts/{id}/outcome`, with its own ID, run, and reservation number. The message has the exit code or the reason why there's none, the times, and for each output stream the size and whether something is missing. `GET` on the instance shows the outcome at once. Because the virtual machine may still exist, the instance stays `claimed` and keeps its room. A deadline, a stop, or a loss that the host saw counts in place of the guest's exit code. The first outcome stays, and a repeated message gets the same answer.

Once the virtual machine is gone, the worker posts the end to `/v1/starts/{id}/end`. Beside what an outcome message has, it says whether a marker for the container existed. In one transaction, the server closes both output streams and ends the instance, which gives the room back. An outcome that's already stored stays. Otherwise, the end brings it. The server also compares each stream's stored bytes with the expected size. If some didn't arrive, the stream is `missing`, whatever the worker says.

A late or repeated end doesn't change anything, so a newer instance of the same workload keeps its room.

### Stop

On `main`, to stop an instance, its owner calls `POST /api/v1/workloads/{id}/starts/{start}/stop`, with a `terminationGrace` of up to 60 seconds in place of the default 10. In the design, callers stop a one-off workload, cancel a task, or interrupt a conversation instead of stopping an instance directly. Internal stops sent to workers still identify the instance and reservation. On `main`, the server records the stop as a mark on the instance. That mark never goes away, so a second stop doesn't change anything, not even the grace. Without a claim, the instance ends at once as `stopped`, with empty output, and gives its room back. After the claim, it keeps its room until the worker confirms the end, and the stop gets the next control number of that worker. Claims and stops share one sequence. An outcome that's already there doesn't change.

### Stops in the answer

After ten seconds at the latest, each report gets its answer, with every pending stop of that worker. For each stop, it gives the instance and the reservation number, and also why and with which `terminationGrace`. It also has the latest control number. The worker stores that number and repeats it in its next report. Until the server has the end, each answer has the stop again, so a lost answer doesn't lose a stop.

Entries for an instance that the server doesn't know get a stop as well, and so do entries for an ended instance or another reservation. Each of these stops has the mark `unknown`. For one of them, the worker removes only the virtual machine of that instance and reservation.

A new stop ends the wait of the open report at once. It doesn't if the report already repeats the stop's number, or has no number, so server and worker never go round in a quick loop. A replaced report gets an empty answer.

### A lost instance

A report ends a claimed instance as `lost` if it leaves the instance out, but only under three conditions. Its list says that it's complete, it's the newest report of the worker's current run, and its control number is at least the one of the claim. In that case, an outcome that's already known stays, and each output stream that's still open becomes `missing`. To find out what the command did, somebody can still look at the files on the worker, because the server doesn't delete any. Silence isn't enough.

## Model request

![Model request path from the harness through the guest-proxy connection and the model endpoint to the LLM gateway](./model-request.d2)

1. Configure the harness's base URL to point at `llm.afakt.internal`. A DNS stub in the guest returns a synthetic address, and `afakt-guest-agent` captures the connection and opens `CONNECT` on the guest-proxy connection.
2. The [model endpoint](../../terms/model-endpoint.md) ends the harness's Transport Layer Security (TLS) session with a certificate from the [workload certificate authority](../../terms/workload-certificate-authority.md). The supervisor makes that authority for each boot and gives its key to the proxy, which signs only for the names that the authority lists. Before sending the request, the proxy checks that the `CONNECT` authority, the TLS server name, and `Host` agree, then sends one `POST /v1/llm/requests` on the [proxy-server connection](../../terms/proxy-server-connection.md) with the harness's request as its body.
3. The server checks the request's [`llm` token](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences) and its record of the instance. In its records, the LLM gateway then finds the launch of this instance, and with it the agent, and binds the request to it. A workload without an agent has [no launch](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#from-a-token-to-an-agent), and uses its own `llmProfile`. It writes the request record before it routes. If it can't write the record, nothing goes upstream. The token comes with a [later step](../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps). Until then, the header `Afakt-Workload-Id` has the workload's ID, and the server believes it.
4. Next, the gateway reads the body to its end and checks the account's state, the spend caps and the launch's model.
5. It puts the credential in place of the placeholder and forwards the request with every other byte unchanged. It takes any method and path, but only ever connects to the provider's own host. While the response streams back, compressed or not, the gateway passes on each chunk unchanged as it arrives. afakt doesn't search the response for secrets. After a response that breaks off, the gateway resets the stream, so that no part looks complete. When the response ends, the gateway bills the usage and completes the record.

Ending the launch cuts every stream within a second of the commit, and later requests get `403 launch-not-running`.

## Tool call

1. Harness calls go to `mcp.afakt.internal`, which reaches the Model Context Protocol (MCP) gateway through the workload proxy's tool endpoint in the same way as a model request.
2. At the launch's first MCP request, the gateway lists each allowed upstream with its credential and builds the launch's tool table, and stores its digest. From then on the table can narrow but never widen.
3. For each `tools/call` the gateway maps the exposed name through the tool table and decides again with the rights that the launch has and the current policy. It writes the intent record before dispatch. With no record, there's no call.
4. A call that needs approval waits for the writer lease holder or the profile's unattended rule. Meanwhile the gateway sends progress so the harness doesn't give up, and answers before the harness's own deadline.
5. Next, it injects the upstream's credential, dispatches and checks the result for echoed credentials. It never retries a call whose upstream may have acted. After a restart, open calls end `interrupted`.

## Session, attach, and takeover

[Sessions](agents/execution.md#sessions-and-agent-start) in the agent execution design has the steps.

## Workspace preparation

The guest [fills the workspace](workspaces/volume.md#the-first-instance-only) once, before the workload's first container starts.

On `main`, nothing claims a workload yet. To start a workload, afakt checks the free disk space first, and then fetches the images and checks each part by its digest, before the supervisor runs.

## Idle conversations

Between turns, a conversation that nobody writes to [gives up its machine in stages](workloads/instances.md#idle-conversations).

## Restarts

On `main`, a restarted worker doesn't adopt a supervisor yet, and a launch ends with its worker. A named worker on a Mac that starts while an old supervisor still runs does this:

1. It tries the lock of every `.worker-NAME` file in its folder, also those of earlier names, without waiting.
2. Its health check and its reports begin. As long as a supervisor keeps one of them locked, each report says that the worker isn't ready, with `LegacyWorkloadBusy`.
3. It looks again every two seconds. Once all locks are free, it connects to Temporal and takes launches.

On `main`, a named worker also keeps the records of workloads from the server in their own folders. After a restart, and before each report:

1. It stores the control number of the last answer.
2. It reads each of these folders: the lock first, then the records. Whatever it can't read, or finds contradicting another record, is no evidence, and the report then says that its list isn't complete and the worker isn't ready, with `WorkloadFoldersUnread`.
3. It sends an entry for each instance, until the server has had its last word and the virtual machine is gone. A virtual machine that isn't proven gone takes the worker's slot.

The supervisor of such a workload records what happens to its command, each record before the step that it allows:

1. On `main`, the instance and its reservation are in the folder before anything boots there. No worker launches such a workload yet. In the design, the reservation number and intent are on disk before the claim, and the receipt is on disk before the supervisor starts.
2. Right after `container.create`, which doesn't start anything, the supervisor writes a marker with the instance, the reservation, the attempt, and the identity of this boot. Without the marker on the disk, nothing starts, and nobody can attach. It says that a command may have run, and never that one has.
3. At the first successful answer to `container.start`, or at `container.exited` if that comes first, it takes the start time from the host's clock. It writes that once, and tries again after a failure.
4. The exit status and the end time follow the start time onto the disk, once the main process has exited. The guest's own times don't count anywhere.

Slow work on the folders, such as deleting the boot files of a dead supervisor, starts after the first report. The worker then tells the server how each instance ran, from the folders alone:

1. An exit status goes to the server at once, as an outcome. The server keeps the room of the instance, because its virtual machine may still run.
2. To prove that the virtual machine has ended, the worker checks that no process holds the folder's lock or still runs as its supervisor, and that the boot files don't exist anymore. Only then does the end go, with a note whether there's a marker. On `main`, with a marker and no exit status, its reason is `lost`: the command may have run, so the worker doesn't start it again. Without a marker, the command didn't run. The worker then boots the same instance again under the same number, [up to three boots](#boots-of-a-claimed-instance). In the design, with a marker and no start time it reports `NotStarted` only if it can prove the command never ran and otherwise `Lost` ([Restart of a worker](workloads/scheduling.md#restart-of-a-worker)).
3. The worker repeats a message with a pause that grows up to a minute, also after its own restart. Once the server answers, it writes the answer into the folder and leaves the instance out of its reports. The files stay.

The design goes further:

- **Worker or server restart.** Workload supervisors keep running. From the workload folders, the worker finds and adopts its running supervisors. It resumes output at the last position the server has. Its first report answer has both control lists. The server [restores missing Workload workflows](workloads/workflows/workload/faults.md#recovery) from the database.
- **What doesn't survive.** If the worker can't adopt a guest, the instance is `Lost`, which [isn't final for its workload](workloads/instances.md#crashes), and its launch ends `lost` `guest-lost`. On vz the VM runs inside `afakt-workload`, so a supervisor crash there has the same result. A server restart interrupts the turn of an agent that runs over the Agent Client Protocol, because [the session runs in the server](agents/execution.md#a-lost-session-owner).
- **Guest agent restart.** s6 restarts `afakt-guest-agent`. The workload's containers, their tasks and the pinned eBPF hooks survive, and the guest dials the proxy again. A dropped tunnel replays its task log from the last offset.

### Boots of a claimed instance

On `main`, a named worker boots a claimed instance again if a boot fails before the command could run. One instance gets at most three boots, and none once it has a marker.

- **What the next boot reads.** Before each boot, the worker stores in the folder the count of boots and the identity of this one. A worker that starts again keeps that count. A boot that the worker's own stop or crash cut off counts as one of the three.
- **What it waits for.** The next boot comes only once the worker has proof that the old virtual machine has ended. The worker then deletes what the failed boot left, also the scratch and workspace disks, and the new boot makes them again. Its certificates and boot identity are new.
- **Between two boots** the instance has no outcome. Reports show it as `starting`, and it keeps the worker's room. A stop, the deadline, or the time to live ends it at once.
- **After the third failure** it ends once. It takes the reason of the last failure if the worker knows it, such as `image-not-ready`, and `boot-failed` otherwise.

## Fault, response, and alarm

1. The code that runs into a fault reports it, or a [detector](fdir/detectors.md) finds it. The system that handles the fault tries to fix it, and the [fault manager](fdir/index.md) responds if it affects others. Both of these are proposals.
2. If that fails or can't apply, `RaiseAlarm` opens or updates the alarm occurrence for its subject in one transaction and starts `RespondToAlarm`.
3. The first responder in the alarm's chain takes a turn. An agent responder starts with the alarm's procedure as its skill and acts within its authority levels.
4. A responder that declines, fails verification, runs out of time or needs more authority passes the alarm to the next responder. The chain ends with the operator. The detector clears an occurrence. A responder can't.

Quarantine is the strongest automatic response. It records a latch outside the guest and pauses the VM. Next, it kills the proxy, which ends every connection and the session in one step. Meanwhile, the server revokes the launch's authority. Last, it snapshots the VM and destroys it or holds it.

## Upgrade

1. `afakt self-update`, or the server for its workers, downloads a release. It verifies the signature and digest. Then it swaps the binary by rename.
2. On a reload signal the new process inherits the listening sockets. After that, the old one drains, hands over the list of guests to adopt and exits. On macOS and Linux, clients see a short pause. Windows closes and reopens its listeners, and clients retry. A failed handover leaves the old process serving.
3. After its start, the new server [replaces the open Workload workflows](workloads/scheduling.md#updates). They continue from the database. Workload supervisors keep running across the handover, and the worker adopts them.
4. Workers follow the server's desired version. Running workloads continue through the handover, and new instances wait for a worker on the same version as the server.
