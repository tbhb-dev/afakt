---
type: Threat Model
title: "Asset flows"
sidebar:
  order: 5
description: The credentials, keys, code, content and records afakt handles, where each is created, stored, sent and destroyed, and where they're exposed.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 5: Asset flows

This phase follows MAESTRO's asset flow analysis (playbook 06, phase 5). Zones (Z) and crossings (TB) come from [phase 4](04-trust-boundaries.md).

## Credentials and keys

| ID | Asset | Class | Created | Stored | Sent through | Destroyed | Controls |
| --- | --- | --- | --- | --- | --- | --- | --- |
| AF1 | Provider account secrets: captured subscription sign-ins and provider API keys | Restricted | Sign-ins: native sign-in capture on the operator's machine. API keys: made at the provider, typed into a hidden prompt | The secret store, and gateway memory | TB15 in, TB4 out to providers | `afakt secret delete` | Kept out of guests. The harness gets a token that grants nothing, or a per-agent key placeholder. An echo check runs on each response. Logs don't contain them. A spend cap applies per API key |
| AF2 | Refresh tokens in throwaway homes | Restricted | Each refresh | A temporary home with mode 0700 | A loopback refresh proxy | After one command | The proxy allows refresh hosts and nothing else. A lock per secret |
| AF3 | Provider usage credentials | Restricted. Each can read, and often manage, the whole provider organization | The operator, at the provider | The secret store | The usage reconciler sends them to the providers' usage and cost routes, and nowhere else | `afakt secret delete` | Kept off inference routes and out of guests |
| AF4 | Forge write token | Restricted | The operator | The secret store | TB9 | `afakt secret delete` | The server alone uses it, after a run |
| AF5 | Forge read token | Confidential | The server, each time the host opens the broker | The supervisor's memory | TB7 | When the host closes the broker | One repository, and `git-upload-pack` alone |
| AF6 | Webhook secrets | Confidential | Per repository | The secret store | TB17 | `afakt secret delete` | The server checks each delivery's signature against the secret |
| AF7 | Commit signing key | Restricted | The operator | The secret store | In process | `afakt secret delete` | Kept out of guests |
| AF8 | CA root and intermediate keys | Restricted | Server init | The secret store, and an offline root with a backup | Certificate signing requests and chains on TB12 and TB13 | Rotation | A release goes out after its rotation tests pass |
| AF9 | Worker enrollment key and join grant | Restricted | First join | The worker's OS secret store | TB12 | Revocation removes the host | The grant works once. The server derives the SPIFFE ID |
| AF10 | Supervisor SVID and key | Confidential | `afakt-workload`, with the worker relaying its signing request | `afakt-workload` memory | TB13 | After about an hour. A replacement fences the old one | The key never leaves the process. The workload proxy can send requests over the link but can't copy the key |
| AF11 | Guest-link token, guest-link certificate, proxy CA key | Confidential | The worker, per boot | The proxy CA key: the supervisor's memory. The token and certificate: the workload proxy's memory, and the guest's boot archive | TB1 | When the boot ends | The certificate of the proxy CA sets name constraints that limit what it can sign. Its key stays out of the guest. These keys work for one boot of one workload, so they're worthless elsewhere |
| AF12 | Disk data keys and the key-encrypting key | Restricted | The server, when it creates a workspace | Wrapped on the workspace record. The key-encrypting key sits in the secret store. Plaintext keys sit in worker memory for one activity | The worker link | Cleared on release | Advanced Encryption Standard (AES) 256 in Galois Counter Mode (GCM), in 4 MiB chunks. The worker binds each chunk to its workspace, role, and index, and seals a manifest per generation. Workers refuse core dumps, and hosts run with encrypted swap or none |
| AF13 | Host secrets: database and NATS credentials, link certificates | Restricted | First deploy | The secret store, or files | n/a | n/a | Kept out of the environment |
| AF14 | Release-tag signing key | Restricted | The operator | A store the operator controls, and a CI secret for the release workflow | n/a | Rotation | A stolen key could sign releases that each host trusts |
| AF15 | The release workflow's keyless signing identity | Restricted integrity | CI | n/a | n/a | n/a | Workers verify it for guest images, and the updater verifies it for releases |

## Code, content, and records

| ID | Asset | Class | Created | Stored | Destroyed | Exposure | Controls |
| --- | --- | --- | --- | --- | --- | --- | --- |
| AF16 | Repository source in workspaces | Confidential | Broker clone, hydration | Workspace images, and parked disks, encrypted | Image garbage collection, and release | Egress the agent's profile allows (TB2) | Recorded digests, and encrypted parked disks |
| AF17 | Patch, `commit-msg.md`, commits | Confidential, integrity-critical | Guest | The worker store, the committer's mirror, and the forge | Release | The committer signs what passes its checks | A host byte cap. The committer applies the patch at the recorded start commit and checks that paths match |
| AF18 | `pr-review.json` and other `/output` drafts | Integrity-critical | Guest | Guest disk, archived at park, and the API | Release | The posting step turns a verdict into a review | The posting step refuses a stale head |
| AF19 | Prompts, `/context`, `/input`, messages | Confidential | Caller | The object store, by SHA-256 digest | Retention schedule | Each model call (Z10), and API readers | Authorized principals read them, and nobody else |
| AF20 | Live transcripts | Confidential | Agent Client Protocol (ACP) updates | A stream per session | Archived on a schedule | API readers | An owner epoch on each append |
| AF21 | Session archives: transcripts, harness session files, tool output | Confidential. They can contain secrets the agent saw | At collection, and on a schedule | A private object store bucket | The operator deletes them | A long-lived copy of what a run read | Collection leaves out credential files and redacts the rest |
| AF22 | Agent profiles, profile snapshots, rendered harness configuration | Internal, integrity-critical | The catalog, or a repository's `.afakt/agent-profiles/` | Profile snapshots by hash, and the guest's `HOME` | The server collects snapshots that nothing references | A repository profile can't grant itself more than its catalog entry | Digest pins. The server fixes the agent's entitlements when it creates the agent |
| AF23 | Workspace and guest images | Internal, integrity-critical | Builder workflow, and CI | The worker's Open Container Initiative (OCI) cache, and the registry | Garbage collection keeps the newest default-branch image, and branch images for 7 days | Bootstrap output persists into later guests | Cosign signatures for guest images. Recorded digests for workspace images |
| AF24 | Audit ledger | Restricted integrity | The server and `afakt-workload` | A table that accepts appends and nothing else, and a spool chained by hash | Retention schedule | n/a | The writer records each entry before the decision takes effect |
| AF25 | Telemetry and gateway request records | Internal | Each component | Collector stores, and records in the database | Logs after 14 days, metrics after 90 | Content, if a profile turns it on | Records leave out bodies, prompts, credentials, and account IDs |
| AF26 | Alarm and fault records, responder notes | Internal | Detectors, responders | Database | Retention schedule | A model writes each responder note | A tool returns notes. Prompts never inline them |
| AF27 | Database and object store as a whole | Restricted. They gather AF6, AF12, and AF19 to AF26 | n/a | Postgres or SQLite, and the object store | n/a | Backups | The design lacks backup and restore |
| AF28 | User records | Personal, minimal | Forge sign-in | Database | No deletion rule yet | n/a | The forge ID and login. No name, email address, or avatar |

## Host processes and inference

| ID | Asset | Class | Created | Stored | Destroyed | Exposure | Controls |
| --- | --- | --- | --- | --- | --- | --- | --- |
| AF29 | Workload control key | Restricted | The worker, or `afakt` with `--local`, per workload | With the worker and the supervisor, outside the VMM's folders | With the workload | Processes of the worker's host account | Each caller proves it has the key on TB14. The workload proxy never gets it |
| AF30 | The Windows VM service, with its program and guest kernel, and its list of virtual machines | Restricted integrity | An administrator installs it | Folders that administrators alone can write | An administrator removes it | It has rights over each virtual machine on the host | The installer checks the release signature. The service never updates itself. Each workload gets its own copy of the kernel |
| AF31 | Inference server identity: its certificate and enrollment key | Restricted | First join | The inference server | Revocation removes the server | A stolen identity could answer the server's calls | The server derives the identity from a grant that works once |
| AF32 | Model files | Internal, integrity-critical | The model's publisher | The inference server | The operator removes them | A tampered file changes what a model answers | Pinned revisions with checked hashes. Each model answers known inputs before it serves |

## Exposure points

1. **Egress.** Anything in a guest can leave where the agent's profile allows egress. That includes repository source and `/context`, along with what the agent read. The design keeps credentials out of the guest. Source code is still there, so profiles that need confidentiality narrow egress.
2. **Session archives** keep tool output for as long as the operator keeps them (AF21). A secret that an agent read from a repository or the web stays in them too.
3. **Content stores** keep prompts and transcripts (AF19, AF20), and the design doesn't yet specify how they're encrypted at rest.
4. **macOS refresh and capture homes** sit on disk. Overwriting them doesn't guarantee erasure (AF2).
5. **Guest-link credentials** enter the guest at boot (AF11). A guest with them can authenticate as its own boot and nothing else, and a later boot gets new credentials.
6. **Old provider tokens** remain valid at the provider after the operator replaces a secret (AF1).
7. **Disk data keys in worker memory.** Go can leave copies of an unwrapped key in memory after the worker clears it (AF12). A core dump or unencrypted swap would write them to disk, where a crypto-erase can't remove them. Workers refuse core dumps and require encrypted swap or none.
8. **Parked-disk change pattern.** Chunk ciphertext is stable. A reader of the registry can see which 4 MiB regions of a parked disk changed between parks, though not their contents (AF16).
9. **The shared Linux account.** An unconfined process of the worker's account can read each VMM's memory, and with it each guest's memory.
10. **Text sent to a model API.** An inference server reads it in the clear. Where a model API uses a remote provider, the text leaves the operator's network.

## Lineage

- **Each action records its actor.** Launches, messages, and approvals record the principal. Each agent records who it acts for, fixed when the server creates the agent.
- **The audit ledger** records each egress and credential-use decision before it takes effect.
- **Inside a guest, nobody can trace a file** to a task. A later launch of the same agent inherits the workspace, `HOME`, and `/output`. A different agent gets them through a new boot alone, as untrusted input.
- **Archives and sources.** Once a transcript or archive contains a secret, nothing links it back to its source for rotation.
- **Backups** aren't in the design yet. Apart from the offline root, nothing can restore the CA or the key-encrypting key. The wrapped disk keys have no recovery either.

## Agentic considerations

- **Non-determinism.** A model can copy anything in its context into its output. Patches and reviews are output, and so are commit messages and egress requests. AF17 and AF18 need checks that don't trust the model's account of itself.
- **Autonomy.** Agents create AF16 to AF21 with no human in the loop. Retention and redaction run on schedules.
- **Identity.** The design keeps credentials out of the guest. The agent's identity exists as the server's binding of a boot to that agent, and nowhere else.
- **Agent-to-agent.** Assets move between agents through workspaces and `/output` that a workflow passes on, without inspection.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
