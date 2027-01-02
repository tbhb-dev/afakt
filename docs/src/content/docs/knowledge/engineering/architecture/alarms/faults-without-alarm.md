---
type: Architecture
title: Faults without an alarm
description: Why most faults of afakt don't raise an alarm, with the reason for each one.
x-afakt-id: 01mayj8tdnf4at220v9hhgan0t
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T14:53:29Z"
tags: [afakt, faults, alarms]
sidebar: {label: Faults without an alarm, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults without an alarm

Each [fault](/knowledge/engineering/faults/) has an alarm in `docs/src/alarms/`, or stands on this page with the reason why it has none. [Alarm definitions](definitions.md#which-faults-get-an-alarm) has the rule behind it. `//docs:records_test` fails if a fault is in neither place, or in both.

## Whoever started the work sees the error

These faults end a command, a launch, or a request, and the answer says what went wrong. The person or agent who asked can act on it. An alarm would say it twice.

- [Temporal doesn't acknowledge an agent launch](../../faults/agent-launch-unacknowledged.md)
- [A new version of the agent's program sends other requests](../../faults/agent-program-newer.md)
- [An agent run's result is incomplete](../../faults/agent-result-incomplete.md)
- [An agent launch ends without a valid result](../../faults/agent-result-invalid.md)
- [Temporal loses an agent launch's result](../../faults/agent-result-lost.md)
- [A worker is older than the server](../../faults/worker-older-than-server.md)
- [A worker can't get the private image from its server](../../faults/worker-image-download-fails.md)
- [Someone starts a worker with an administrator's rights](../../faults/worker-run-as-administrator.md)
- [A running command loses its connection](../../faults/client-disconnects.md)
- [The shell hook can't read a call or write its answer](../../faults/command-hook-stream-broken.md)
- [A command's input stops halfway](../../faults/command-input-cut.md)
- [The hook has no usable command list](../../faults/command-list-unreadable.md)
- [A workload's container service stops](../../faults/container-service-stops.md)
- [Something ends a create partway](../../faults/create-interrupted.md)
- [A workload can't reach a server on the network](../../faults/destination-unreachable.md)
- [Another create is downloading the same image](../../faults/download-held-by-another.md)
- [afakt can't delete a workload's files](../../faults/files-undeletable.md)
- [GitHub can't check a new token](../../faults/github-token-check-unavailable.md)
- [A workload fails to start](../../faults/guest-boot-fails.md)
- [A Windows session refuses the link to the current version](../../faults/windows-junction-refused.md)
- [The connection to a guest breaks](../../faults/guest-connection-breaks.md)
- [A workload's guest stops answering](../../faults/guest-stops-answering.md)
- [Something damages an image's disk in the cache](../../faults/image-disk-damaged.md)
- [The image download is too slow](../../faults/image-download-slow.md)
- [The image registry doesn't answer](../../faults/image-registry-unreachable.md)
- [GitHub refuses the token for the private image](../../faults/image-token-refused.md)
- [The Mac restarts while workloads are running](../../faults/mac-restarts.md)
- [A main process's output stream breaks](../../faults/main-output-stream-breaks.md)
- [A main process ends while people use the workload](../../faults/main-process-ends-first.md)
- [The proxy has no usable token for models](../../faults/model-token-refused.md)
- [A program of the release is missing](../../faults/release-incomplete.md)
- [afakt can't copy a repository](../../faults/repository-copy-fails.md)
- [afakt doesn't get an absolute home folder](../../faults/no-absolute-home.md)
- [The run command loses its connection](../../faults/run-client-disconnects.md)
- [The reader of a command's output stalls](../../faults/run-output-blocked.md)
- [The server doesn't confirm a workload stop](../../faults/run-stop-unconfirmed.md)
- [A change to the schedule is cut short](../../faults/schedule-change-cut-short.md)
- [The check of a new secret panics](../../faults/secret-check-panics.md)
- [Something ends the creation of a secret partway](../../faults/secret-create-interrupted.md)
- [A pasted secret has the wrong form](../../faults/secret-value-malformed.md)
- [The database and the keychain don't match](../../faults/secrets-database-mismatch.md)
- [The Windows logon has no credentials](../../faults/windows-logon-without-credentials.md)
- [A command refuses the server's socket](../../faults/server-not-trusted.md)
- [The server uses another cache](../../faults/server-uses-another-cache.md)
- [The service manager refuses the updater job](../../faults/service-definition-refused.md)
- [A workload's supervisor crashes](../../faults/supervisor-crash.md)
- [A workload's supervisor stops answering](../../faults/supervisor-hangs.md)
- [A workload's system disk fills up](../../faults/system-disk-full.md)
- [A killed program leaves the terminal changed](../../faults/terminal-left-changed.md)
- [afaktup update needs an existing installation](../../faults/update-without-installation.md)
- [A program's version goes away while it runs](../../faults/version-removed-while-running.md)
- [A workload ends while a command is using it](../../faults/workload-ends-during-command.md)
- [A workload's folders are unavailable](../../faults/workload-folder-unwritable.md)
- [A workload runs out of memory](../../faults/workload-memory-full.md)
- [A running workload is older than afakt](../../faults/workload-older-than-afakt.md)
- [afakt can't read a workload's boot record](../../faults/workload-record-damaged.md)
- [A stored workload has an invalid spec](../../faults/workload-spec-invalid.md)
- [A workload's workspace fills up](../../faults/workspace-full.md)
- [A process holds the lock of a workload without a supervisor](../../faults/workload-lock-held.md)
- [Something damages the blank workspace disk](../../faults/workspace-template-damaged.md)

An agent launch sometimes only says that its workload didn't start, and the reason is in the worker's log. Whoever reads the result still knows that something is wrong. If each launch on a worker fails, [the alarm for that worker](definitions.md) comes.

## It ends without help

afakt corrects these faults itself, or they're over after a while. Nobody has to do anything, so an alarm would only be noise.

- [Something damages the saved image](../../faults/cached-image-damaged.md)
- [Something removes a workload's control socket](../../faults/control-socket-removed.md)
- [A guest's clock is wrong](../../faults/guest-clock-wrong.md)
- [The Mac sleeps while workloads are running](../../faults/mac-sleeps.md)
- [The model provider is down or doesn't answer](../../faults/provider-unreachable.md)
- [afaktup can't read the record of its last update](../../faults/update-record-damaged.md)
- [An account reaches its usage limit](../../faults/usage-limit-reached.md)
- [The user isn't signed in](../../faults/user-not-signed-in.md)

## Another alarm covers it

[The server is away during a model request](../../faults/server-away-during-request.md) follows from a server that's down, and that has an alarm of its own.

## Without effect until a later part

The new guest API detects [an incomplete connection report](../../faults/guest-connection-report-incomplete.md) and [an unavailable trust bundle](../../faults/guest-trust-bundle-unavailable.md). The supervisor still uses the current guest API.

The guest's DNS server doesn't pass queries to its relay yet, so [a lookup that the host doesn't answer](../../faults/name-lookup-unanswered.md) affects nobody.

[The API answer doesn't arrive in full](../../faults/api-answer-incomplete.md). Whoever called the TypeScript client sees the error once afakt uses the client.

[NATS can't keep the stream for external events](../../faults/event-stream-unavailable.md): signed webhooks get 503. That stops no work today, as afakt has yet to read the stream. An alarm has to come with the first reader, because otherwise nobody would notice that afakt misses changes on GitHub.

[afakt can't read a value in GitHub's webhook](../../faults/github-webhook-unreadable.md): the first reader brings the need for this alarm too.

[NATS can't keep the store for workload content](../../faults/content-store-unavailable.md). Workloads don't use the bucket yet.

[A worker's name is in use](../../faults/worker-name-in-use.md): the server refuses its reports, and nothing places a workload by those reports yet. Once the server picks the worker, the fault needs an alarm. Workers don't claim instances yet either. When they do, [a claimed instance that its worker no longer has](../../faults/workload-start-lost.md) needs one too, because someone loses their work.

The faults of a reserved instance don't affect anyone yet, because no route creates or reserves an instance:

- [A worker stops reporting while it holds an instance](../../faults/worker-silent.md)
- [A worker can't prepare an instance](../../faults/worker-refuses-start.md)
- [A worker reports but takes no work](../../faults/worker-takes-no-work.md)

When the scheduler begins to place instances, decide again which of these needs an alarm. Until then, whoever reads an instance sees why it waits.

[The guest can't check a repository out](../../faults/guest-checkout-fails.md): no host sends `workspace.checkout` yet. Once one does, whoever started the workload gets the error.

[The guest can't send the patch of a workspace](../../faults/workspace-patch-missing.md): so far, nothing requests one with `workspaceDiff`. Once the supervisor does, the result of the workload says why the patch is missing.

[Adding a repository fails](../../faults/repository-add-fails.md): no route or command calls the add yet. Once one does, whoever asks for the repository gets the error.

No program starts a virtual machine on Windows yet. Once one does, whoever starts a workload gets the error of [a full disk](../../faults/windows-disk-full.md) or of [a compressed or encrypted folder](../../faults/windows-disk-folder-compressed.md).

A [worker that can't read or save its ID](../../faults/worker-identity-unavailable.md) still takes launches. It reports to the server once it saves its ID and run number.

- [A workspace can't get its first files](../../faults/repository-refused.md): the reason on the instance has it, once somebody builds the fill.
- [The output of a workload is missing or invalid](../../faults/output-invalid.md), or [the file system of an output has damage](../../faults/output-file-system-damaged.md): whoever waits for the output gets the reason.
- If [a worker loses an output](../../faults/output-lost.md), the output says so, and no alarm can bring the files back.
- [The guest can't unpack an input](../../faults/input-unpack-fails.md): whoever creates the workload sees that the instance failed to start.
- [The host with the newest disks doesn't come back](../../faults/newest-disks-host-gone.md): whether it needs an alarm is open until somebody builds that part.
- [A workload waits after a quarantine](../../faults/quarantine-destroy-blocks-workload.md): nobody has decided on an alarm for it either.
- [afakt can't restore saved memory](../../faults/saved-memory-restore-fails.md): the conversation goes on from its disks.
- If [a snapshot fails or disappears](../../faults/snapshot-fails.md), the step that needs it fails and says so.
- [A pinned input is no longer there](../../faults/pinned-input-gone.md): whoever creates the workload sees the refusal.

Only a test can make a workload from the server yet, so nobody meets these faults:

- [A worker can't read a workload's folder](../../faults/worker-workload-folder-unread.md). It needs an alarm as soon as people can make such workloads: the worker then takes no work, and whoever waits can't tell why.
- [A full disk refuses a record of a workload from the server](../../faults/worker-disk-full.md). The alarm for a full disk covers its cause.
- [The server doesn't take the end of an instance](../../faults/start-end-not-taken.md). The worker tries again, and a refusal needs an alarm once people can make such workloads.
- [A worker can't start a supervisor outside its service](../../faults/worker-without-user-manager.md). The worker then refuses each workload, so it needs an alarm once people run `afakt-worker-next`.
- [A supervisor gets its token late or only in part](../../faults/supervisor-token-incomplete.md). The supervisor exits during boot and logs why.

The parts that these belong to aren't built. Whoever starts the workload or the build then gets the error:

- [A request doesn't have the placeholder of its entry](../../faults/brokered-placeholder-missing.md)
- [A site refuses a credential that afakt added](../../faults/brokered-credential-refused.md)
- [A secret goes away while a workload uses it](../../faults/brokered-secret-taken-away.md)
- [A request with a credential breaks off](../../faults/brokered-transfer-breaks.md)
- [A commit of a build contains a secret](../../faults/build-commit-has-secret.md)
- [A hook of the repository fails in a build](../../faults/build-hook-fails.md)
- [A build pushes, but can't open its pull](../../faults/build-pull-not-opened.md)
- [The source branch moves during a build](../../faults/build-source-branch-moved.md)
- [Somebody else's pull has the branch name of a build](../../faults/build-strangers-pull.md)
- [A signed commit shows as unverified](../../faults/commit-shows-unverified.md)
- [A workload's credentials don't arrive](../../faults/credential-delivery-breaks.md)
- [afakt can't get a token from a GitHub App](../../faults/github-app-token-unavailable.md)
- [A workload connects to an address that a name no longer has](../../faults/name-address-outdated.md)
- [The computer's name servers don't answer a workload's lookups](../../faults/name-servers-silent.md)
- [The guest's connection doesn't get to the workload proxy](../../faults/proxy-handover-fails.md)
- [GitHub doesn't have the new signing key yet](../../faults/signing-key-not-on-account.md)
- [A program refuses the workload's certificate](../../faults/workload-certificate-refused.md)
- [The workload proxy ends by itself](../../faults/workload-proxy-ends.md)

## An alarm can't help

If [the shell hook can't log a refusal](../../faults/command-refusal-log-unavailable.md), only the hook sees the failed write. The harness gets the decision directly.

- [The agent gets only part of its prompt](../../faults/agent-prompt-cut.md): afakt doesn't see a cut under the limit that it enforces. Only whoever reads the answer can tell.
- [The guest can't save its disks at the end](../../faults/last-save-fails.md): by the time of an alarm, nobody can save the work anymore. Whoever uses the files has to hear about it, and today only the supervisor's log says it.
- [The collector doesn't take telemetry](../../faults/telemetry-lost.md): afakt doesn't notice. Only the collector can tell that something is missing.
- [With a configuration file that never ends](../../faults/config-file-never-ends.md), a command waits before it does anything, and whoever started it notices that. A server that doesn't start because of it has [an alarm](definitions.md).
- [A command can't write to standard error](../../faults/standard-error-unwritable.md): the command ends without a message, and the other parts of afakt don't hear of it. Whoever started it can see its exit status.
- [The server can't delete a vendor tool's folder](../../faults/vendor-tool-home-left.md): only the server's user can open what's left there. The summary can list it.
- [Someone leaves a workload running](../../faults/workload-left-running.md): afakt can't know whether somebody still needs the workload. The summary can list the old ones.
