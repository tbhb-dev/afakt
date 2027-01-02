---
type: Threat Model
title: "Architecture"
sidebar:
  order: 2
description: The components of a local workload on the MAESTRO layers, the links between them and the paths that matter most.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2027-01-01"
x-afakt-values:
  - text: 1 GB
    file: internal/adapter/outbound/vmprovider/launch.go
    code: "modelLogLimit = 1_000_000_000"
---

# Phase 2: Architecture

This phase follows MAESTRO's architecture analysis (playbook 06, phase 2).

## Components

| Component | Runs as | What it does |
| --- | --- | --- |
| `afakt` | The user's account | Fetches the images and checks them. Starts a supervisor for each workload and sends it commands. With `--repo`, runs the user's Git to copy a commit. Writes the guest's output to the user's terminal |
| `afakt-workload`, the supervisor | The user's account, without a sandbox | Owns one virtual machine from its start to its stop. Serves the control socket and the guest's one connection. Connects the guest's programs to public addresses and to private ones that the user allowed |
| `afakt-server` | The user's account, without a sandbox | With an LLM profile, puts the credential into the workload's model requests and sends them to the model provider. Downloads afakt's private image when a program of the user asks for it. Both work only on a Mac, because the server can't save a credential on Linux. Accepts requests to start agents on named workers. Checks GitHub's webhooks and publishes an event for each one about a pull request |
| Temporal | The server's account when built in | Holds prompts, profile names, and results in workflow history and delivers tasks to named workers |
| `afakt-worker` | The user's account, without a sandbox | With a name, gets requests for agent runs from Temporal and starts a workload for each |
| Virtual machine process on a Mac | The user's account, in a macOS sandbox | Apple's program. Runs the guest and emulates its devices |
| Virtual machine process on Linux | The user's account, in a sandbox that afakt sets up | Cloud Hypervisor. Runs the guest and emulates its devices |
| Guest | Its own Linux kernel | Runs containerd and one Alpine container. The user's commands run in that container |
| State folder | Files of the user's account | Contains a private folder for each workload. By default, macOS keeps the image cache and logs in separate folders |
| GitHub's container registry | GitHub | Serves the guest's kernel, system disk, and container image |
| GitHub's API | GitHub | Says whose a packages token is, and what it can do |
| `sigstore` | The project behind it | Publishes the keys for checking who signed an image |
| Model provider | Anthropic, OpenAI, or Google | Answers model requests |
| NATS | Built into the server, or a server of its own | Keeps the events from webhooks |
| GitHub's webhooks | GitHub | Tell the server about changes in a repository |
| Servers on the internet | Anyone | Answer the programs in the guest |
| Telemetry collector | Whoever the user chose | Only if the user sets an address for it: receives records of the calls to the registry. Also gets the log records of the new server and worker, and spans from the new server |

The virtual machine has four disks, a socket device, and a source of random numbers. It has no network interface, shared folder, or display. On a Mac, the guest has no console. On Linux, it has a serial console that only takes its output. Guest connections to the internet start in the supervisor.

## Layer mapping

| Layer | Components |
| --- | --- |
| L1 Foundation models | The model provider, with an LLM profile |
| L2 Data operations | The workspace disk and the scratch disk |
| L3 Agent frameworks | None from afakt. The user can start an agent in the guest |
| L4 Deployment infrastructure | `afakt`, the supervisor, `afakt-server`, the virtual machine process, the guest, and the images |
| L5 Evaluation and observability | A supervisor log for each workload. It goes away with the workload, except for the logs of the last 5 failed starts. An LLM profile also adds a connection log and a line in the server log for each model request. `delete` keeps the connection log. When the logs of deleted workloads exceed 1 GB in total, the next launch with an LLM profile removes the oldest ones. `afakt` can also send records of its calls to the registry to a collector |
| L6 Security and compliance | The control key, the key of each boot, the image digests, the signature on the private image, the webhook secret from a file, and the model credential and the packages token in the user's keychain |
| L7 Agent ecosystem | The user |

## Links

| Link | Protocol and authentication |
| --- | --- |
| `afakt` to the supervisor | A Unix socket at `afakt/ID/control` under the user's private temporary directory on a Mac, and under the user's runtime directory on Linux. Without a runtime directory, Linux uses afakt's state folder. The key stays with the boot record. Each connection starts with the workload's key |
| Guest to the supervisor | One virtual socket connection for each boot, with Transport Layer Security (TLS) 1.3 and HTTP/2. The guest dials it. Each side accepts only the other one's certificate for this boot. The supervisor then closes the port. For an `agy` profile, the supervisor also ends HTTPS to `oauth2.googleapis.com:443` within that connection and answers `POST /token` with the placeholder |
| Guest to `afakt` | Streams inside that connection. The supervisor checks each frame before `afakt` gets it |
| GitHub, or a proxy or tunnel before it, to `afakt-server` | `POST /webhooks/github` on a listener of its own, over HTTP without TLS. A header has the HMAC-SHA256 signature of the body |
| `afakt-server` to NATS | The server publishes each event from a webhook to the stream `AFAKT_EXTERNAL_EVENTS`. The built-in NATS has no port. With `--nats-url`, the server connects to that address, and uses the file in `AFAKT_NATS_CREDENTIALS_FILE` if there is one |
| Caller to `afakt-server` | HTTP over `server.sock`. Only the server's Unix user can submit an agent launch |
| `afakt-server` to Temporal | The server starts `AgentLauncher` on `agents/<worker>`. The built-in service listens on loopback without a sign-in |
| Supervisor and `afakt-worker` to `afakt-server` | The Unix socket `link.sock` in a private folder, with HTTP/2. Both sides check that the other one runs as the same user. Supervisors send model requests. Today's workers download repositories and send reports there. |
| Supervisor and workload proxy to `afakt-server-next` | The workload API, at an address of its own, with HTTP/2 and TLS 1.3. The supervisor uses its token to get credentials and record the starting state of the workspace. The proxy uses its model token to send model requests |
| `afakt-worker-next` to `afakt-server-next` | The worker API, at an address of its own, with TLS 1.3 and HTTP/2. The worker accepts only the server's SPIFFE ID, and shows its certificate on each request, which the server checks each time with the worker's record. A join shows a worker token, and a renewal after the certificate's end a statement that the worker's lasting key signed. The server takes the worker's ID from these proofs alone |
| `afakt worker join` to `afakt-worker-next` | HTTP over `worker.sock` in the worker's folder, which only the worker's account can open |
| `afakt-worker` to Temporal | gRPC without encryption or a sign-in, to any address that the user configures. The manual recommends the same computer or an SSH forward, but `afakt-worker` accepts any other address too |
| `afakt-server` to the model provider | HTTPS with the user's credential. The host is `api.anthropic.com` for Claude Code and `chatgpt.com` for Codex. For `agy`, it's `daily-cloudcode-pa.googleapis.com` or `www.googleapis.com` |
| Supervisor to the internet | TCP to public addresses and to private ones that the user allowed. The programs in the guest choose the protocol and check the other side |
| `afakt` to the registry | HTTPS, without a sign-in. `afakt` doesn't read registry credentials |
| `afakt-server` to the registry | HTTPS to `ghcr.io`, with the packages token |
| `afakt-server` to GitHub's API | HTTPS to `api.github.com`, with the packages token |
| `afakt-server` to `sigstore` | HTTPS, without a sign-in |
| `afakt`, and the new server and worker, to the telemetry collector | gRPC to the user's address, encrypted with `https`. It doesn't exist without that address |

## Critical paths

1. **Launch.** Registry → `afakt`, which checks digests → the workload's folder → supervisor → guest. The guest's kernel comes in this way.
2. **Guest output.** Guest → supervisor, which reads and checks the frames → `afakt`, which reads them again → the user's terminal.
3. **Guest requests.** Guest → supervisor, which looks up the name and checks each address → a public address, or a private one that the user allowed. Answers take the same way back.
4. **Model requests.** With an LLM profile, which needs a Mac: guest → supervisor → `afakt-server`, which adds the credential → model provider. Answers come back along the same path.
5. **Private image.** Registry → the server, which checks the signature → its image cache. With `--local`, the command reads that cache, on a Mac. A named `afakt-worker-next` gets the files from `afakt-server-next` over the worker API, with its certificate, into its own cache, and checks each one against the digest of its instance's image.
6. **Repository.** With `--repo`: the user's Git → `afakt` → supervisor → guest. A script in the guest unpacks the files.
7. **Stop.** `afakt` → supervisor → the virtual machine process.
8. **Agent launch.** Same-user caller → server API, which checks the request's LLM profile → Temporal → named worker. The prompt and profile name cross both links. The profile credential stays in the server and goes to the model provider on the model request path.
9. **Webhook.** GitHub → a proxy or tunnel → `afakt-server`, which checks the signature and keeps only identifiers and times → NATS.

For a managed workload on Linux, `afakt-worker-next` finds `systemd-run` through its `PATH` and uses it to start `afakt-workload-next` in its own scope. The launcher inherits the supervisor's files, including the workload's owner lock and the read end of the workload API token pipe. The selected executable is part of the trusted launch path.

## Resume from saved memory

The design lets a conversation that waits [suspend its instance](../../architecture/workloads/instances.md#idle-conversations). `main` doesn't have this yet. It adds one asset at rest and one path:

- **An encrypted file on the worker** has the memory of the guest and the key of the workload's certificate authority. Until the resume, afakt doesn't keep that key anywhere else.
- **The file works once.** The new supervisor reads the keys. The worker restores the memory and then deletes the file.
- **The server makes the key of the file** and keeps it. The worker forgets its copy once the file is complete, and gets it again only for a resume. [Saved memory](../../architecture/workloads/kept-files.md#saved-memory) has the rest.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
