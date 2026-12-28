---
type: Architecture
title: Workload identity
description: The ID and hostname of a workload, its keys, how its guest and its supervisor authenticate, which identity a request gets, who may use the workload, and the tests that cover it all.
x-afakt-id: 01mag7azrzezwszpskp0rny3sc
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 4}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/supervisor/control-key.yaml
    - ../../security/controls/control-key.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload identity

A person picks a workload by its ID. The host has to know which virtual machine is on the other end of a connection. For the server, the question is which workload, and which agent in it, a request comes from. This page describes how each of them can be sure.

**The guest only authenticates to its own host.** None of its keys work anywhere else. The host knows which virtual machine it's talking to, and the server relies on the host's word. If an attacker takes over a guest, they don't find a key there that's useful in another place.

[Workload model](model.md) defines the terms.

## ID and hostname

A workload's ID looks like `workload_01kd2y8m3zf5s9q7v4x6n0t1ab`. It's a [TypeID](https://github.com/jetify-com/typeid): the type and an underscore, and then a UUIDv7 in 26 characters.

- **It sorts by time,** because a UUIDv7 starts with the time of its creation.
- **It's not a secret.** Knowing an ID doesn't give access.
- **It's never used again.** Resuming a workspace creates a workload with a new ID. A `start` of an `exited` workload keeps the ID (proposed).
- **Both forms work as input.** URL paths leave out `workload_`, as in `/workloads/01kd2y8m3zf5s9q7v4x6n0t1ab`, and accept it too.
- **The server makes it.** With `--local`, `afakt` does, in the same format. Two of them can't collide in practice.

**The hostname** in all containers of a workload is the ID in lowercase, without `workload_`. A log line with a hostname leads to the workload that way. The name doesn't resolve anywhere outside.

A `--name` is a label for people. Inside afakt, only the ID counts. A command also takes the name to find the ID.

## Identities

Inside a deployment, each party has a [SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/) ID. The trust domain is one name for the whole deployment, `example.com` in this table. An operator sets it once, and it never changes. Without a choice, it's the DNS name of the server. A deployment on one computer gets a generated name, and a test environment gets a name of its own.

| Party | ID | How it proves it |
| --- | --- | --- |
| Server | `spiffe://example.com/server/ID` | Certificate |
| Worker | `spiffe://example.com/worker/HOST` | Certificate |
| Supervisor | `spiffe://example.com/workload/ID/supervisor` | Certificate, in memory only |
| Launch | `spiffe://example.com/workload/ID/launch/ID` | The server's own records, and a token that the supervisor gets for it |
| Workload | `spiffe://example.com/workload/ID` | Not at all. The supervisor speaks for it |

- **The supervisor and its workload are different parties.** The supervisor's rights cover its own work, such as reporting the state. They don't extend to requests from the guest.
- **afakt runs its own certificate authority.** An offline root signs an online intermediate, which signs the rest. This authority is part of the server, so a deployment doesn't need another service for it. It only serves afakt's own parties, and other programs can't get an identity from it.
- **Certificates last about an hour.** Each party renews its own near the halfway point, at a slightly random time, over the connection it already has, with a new key.
- **A worker joins with a grant** that works one time and expires soon. It's for one host only. It sends a certificate request with it. The server takes the worker's ID from the grant and its own records, and ignores the one in the request. A person creates the grant on the server and gives it to the worker. A worker on the server's own machine joins in the same way, and nothing depends on both being on one machine. afakt plans this grant, and `afakt-server` and `afakt-worker` as programs of their own. Today, workers don't join a server.

### Certificate of a supervisor

![The worker writes the control key and the workload configuration for the supervisor. For the guest connection, the supervisor sends the proxy the host certificate with its key, and the guest certificate without its key. It also makes a key for itself. Its certificate request goes to the worker and on to the server. The certificate comes back the same way, and with it, the supervisor opens the supervisor connection. Separately, the guest agent connects to the proxy. In one Transport Layer Security (TLS) handshake, the proxy shows the host certificate and the guest agent shows the guest certificate. Each end accepts only the one that it expects.](./identity.d2)

1. The supervisor makes a key in memory. The key never leaves the process.
2. It sends a certificate request to the worker over the control socket.
3. The worker passes the request to the server.
4. In its own records, the server looks up whether the workload is on this worker, and whether the lease generation is current. It takes the ID from there and ignores the one in the request.
5. With the certificate, the supervisor opens the supervisor connection to the server. Later renewals use that connection.

A worker can only vouch for workloads that the server placed on it. A stolen worker certificate doesn't open the workloads of another host.

**When a supervisor gets a new worker,** it keeps its key and certificate. If a second connection claims to be the same workload's supervisor, the server closes the older one before the newer one may do anything.

**After a long sleep, certificates have expired.** The worker has a second, permanent key in the keychain of the operating system, which it registered when it joined. With it, the worker gets a new certificate and then vouches for its supervisors again. Revoking this key removes the host.

## Keys

| Key | Made by | Kept in | Lifetime | Good for |
| --- | --- | --- | --- | --- |
| Control key, 32 random bytes | Worker, or `afakt` with `--local` | Workload configuration | The workload | Using the control socket |
| Host certificate of the guest connection, and its key | Supervisor | Proxy. The guest has only the certificate | One boot | Authenticating the proxy to the guest |
| Guest certificate of the guest connection, and its key | Supervisor | Guest. The proxy has only the certificate | One boot | Authenticating the guest to the proxy |
| Certificate and key for `dns.afakt.internal` | Supervisor | Guest | One boot | Encrypted name lookups inside the guest (proposed) |
| Supervisor key | Supervisor | Its memory | About an hour | The supervisor connection |
| Key of the audit chain (proposed) | Supervisor | Its memory | One start of the supervisor | Signing [audit records](../audit/integrity.md#the-chain). The server gets the public half with the first certificate request |
| Launch token | Server | Supervisor's memory, perhaps the proxy's too | About 5 minutes | Requests of one launch |
| Certificate authority of the workload | Supervisor | Its memory | One boot | Certificates for internal names. See [Network credentials](network-credentials.md) |
| Disk key | Server | Server, encrypted. A worker gets it to suspend or resume one time | The workspace | Disks of suspended workspaces. See [VM disks](vm-disks.md) |

- **None of them is in an argument, the environment, or a log.**
- **The hypervisor process can't read any of them** except the two certificates of the guest connection, the key of the guest certificate, and the certificate and key for `dns.afakt.internal`. Those are in the boot files of its own guest.
- **afakt's certificate authority doesn't sign the certificates of the guest connection.** Each one signs itself. They don't last about an hour like the ones above. They're valid from 1970 to the year 9999, because a guest's clock can be wrong at boot. Each end trusts one exact certificate, and the next boot replaces it.
- **Credentials for models, forges, and other services are never on this list.** They don't enter the workload. People store them on the server with `afakt secret`. [Network credentials](network-credentials.md) has the details.

## From the guest to the host

Connections always start in the guest, which dials the host. It has no listener for the host. [Containment](containment.md#direction-of-connections) has the reasons.

**The socket identifies the virtual machine.** The hypervisor gives each machine one of its own, and a connection on it can only come from that machine. On macOS that's a socket device, on Linux a Unix socket, and on Windows a Hyper-V socket with the machine's ID.

**A client certificate identifies the guest agent of this boot:**

1. The supervisor makes two self-signed certificates, one for each end, and neither is a certificate authority. It puts the host certificate, the guest certificate, and the key of the guest certificate into the files that the guest boots from. Another workload never sees them. They're never on the kernel's command line, which every program in the guest can read.
2. The guest agent connects with Transport Layer Security (TLS) 1.3. It accepts this one host certificate and no other, and shows the guest certificate.
3. The proxy accepts only the guest certificate of this workload. It refuses a guest without a certificate, or with any other one, also one with the same key.
4. HTTP/2 starts after the handshake. Someone without the guest's key never gets as far as that parser.

The handshake has 4 seconds, and the guest's first message, `hello`, has 2 seconds after the proxy has accepted the certificate.

**The guest certificate only shows that a program has the key from the boot files.** Root in the guest has that too. The check separates the guest agent from ordinary programs in a container, and one workload from the next. It doesn't make the guest trustworthy.

**Each boot gets new material,** also when the same workload starts again. A program can copy the key to the workspace, but it's useless in the next virtual machine that mounts the same files.

## From the workload to the server

A model request, or another request to one of afakt's own services, goes to the proxy. The proxy sends it over the supervisor connection, which already identifies the workload. More rules apply to the launch in it:

1. **If a launch runs, the request is from that launch.** Otherwise, it's from the workload.
2. **The server looks that up in its records,** each time the proxy opens a stream. The guest can't influence it. When the launch ends, the server cancels its streams.
3. **Credentials from the guest don't count.** For internal names, the proxy removes `Authorization`, cookies, and API keys from the request. A token that a person pasted into a workload can't act there.
4. **A workload can never do more than its launch.** On its own, it may read its record and report its ports and telemetry. After the end of a launch, what still runs in its last moments gains nothing.
5. **The server checks every request by itself,** also on a connection that's already open. The identity says who asks, and not what they may do.
6. **An unknown request fails.** It doesn't fall back to the rights of the supervisor or the worker.
7. **The supervisor's own requests use a separate interface** on the supervisor connection, with types of its own. The proxy never passes a request from the guest there. It does open the streams, so a proxy under the guest's control could send something too. For that reason, the server gives this interface no rights beyond this one workload (proposed).

- **All programs in the guest count as one party.** While a launch runs, a command from `exec` acts as that launch too. The guest's kernel could tell them apart, but afakt doesn't trust the guest. [Process identity](process-identity.md) describes what the guest reports for display.
- **A virtual machine serves one launch at most,** because it stops with the launch's program. For a warm virtual machine, the workload's claim determines which agent the machine serves (proposed), because nothing of a workload has run in it before.
- **A workload serves one agent from its creation to its end,** or none at all.
  - Later launches of the same agent can start the same workload again. No process from the earlier launch remains. If its files are hostile, the agent only attacks itself.
  - Another agent needs a new workload, and so does the first agent after a time without one.
  - The files can move to the new workload. afakt treats them as input that nobody has checked.
- **afakt fixes an agent's rights when it creates the agent.** Later, they can only shrink. [Network policies](network-policies.md) has the rule for connections. Somebody who approves a request during a launch fulfills a condition that was already there, and doesn't add a right.
- **Agents that an agent starts share its identity.** afakt shows which of them did something if the harness reports it, and never bases a permission on it.
- **The launch token** has the [token format of SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/), and it only works together with the supervisor's certificate. Each stream to the server for the launch has it in the `Authorization` header, outside the guest's own request. The guest never gets it. Who adds it, the supervisor or the proxy, remains an open question in [Network credentials](network-credentials.md#open-questions). The server checks the certificate and the token, that both name the same workload, and that the launch still runs. When the launch ends, the server closes the streams and refuses the token, whatever its expiry time.

## Who may use a workload

| Path | Who decides |
| --- | --- |
| The server's API | Policy on the server, for each request. It looks at the user, the project, and the operation |
| `--local` | The file system. Whoever can open the workload's folder can use the workload |
| Control socket | The control key |
| Supervisor connection | The server refuses a connection that doesn't fit its records. The supervisor checks the server's certificate |
| From another workload | Nobody. Workloads can't connect to each other |
| From inside | A guest can't call the server's API. The names `api.afakt.internal` and `mcp.afakt.internal` fail until the API has authentication. After that, programs in the guest still don't need a token, because the connection identifies them |

**The control key protects against accidents and confined processes,** such as a hypervisor process that an attacker took over. It doesn't protect against another program of the same user, which can read the workload configuration. afakt treats all programs of one user account as one party. See [One person per account](../../security/assumptions/one-person-per-account.md).

After a wrong key, the supervisor closes the connection. A caller has 1 second to send the key, and 64 callers can be in that phase at once.

## Telemetry

Each span, metric, and log line from the supervisor has the workload's ID as `afakt.workload.id`. While a launch runs, it has `afakt.agent.id` and `afakt.agent_launch.id` as well, and the spans belong to the trace of the launch. Traffic without a launch only has the workload's ID.

## When something fails

| Failure | Result |
| --- | --- |
| The guest's certificate is missing or wrong, or the handshake takes too long | The proxy closes the connection. Without a session after 30 seconds, the workload is `lost` |
| The server refuses the certificate request | The workload doesn't start |
| The supervisor connection breaks | The supervisor connects again. Requests to the server fail until then, and the containers run on |
| The certificate expires during an outage | The worker vouches again |
| The supervisor crashes | Its keys disappear with it, and the workload is `lost`. The next workload has new keys |
| A worker loses a workload to another one | The lease generation goes up. The server and the supervisor refuse the old worker |
| Somebody steals the key of the guest certificate | It only works from inside the same virtual machine, during the same boot |

## Tests that have to pass

These run on all three systems before a release that uses certificates:

- A worker joins two times with the same grant. The second join fails.
- A worker sends a certificate request for a workload on another host. The server refuses it.
- A certificate request has an old lease generation, or is for another role. The server refuses both.
- The worker restarts, or the supervisor crashes. After the restart, the worker vouches for the supervisor again. After the crash, the workload is `lost`.
- A launch ends while it has an open stream. The server closes the stream (proposed).
- A worker missed a change of the root certificate. It joins again with its permanent key (proposed).
- Certificates expire during a sleep. The connections fail during the sleep, and work after the worker has a new certificate.
- One peer knows the hybrid key exchange against quantum computers, and another doesn't. Both connect, and a record says which method they used (proposed). Go's defaults alone don't show that.

**From inside a guest,** with and without a launch, attempts to create a launch or to connect to another workload have to fail. Running a command through the API has to fail too, as does any attempt to change a provider's secret or to read a secret of the supervisor. The names of the API and of the gateway for tools have to fail too. A test also sends the placeholder of another workload, and one from a launch that has ended.

## In the first iteration

- **`create` makes the ID** from random text, without the prefix. The hostname doesn't follow from it yet.
- **There's a control key,** as this page describes. `create` makes it, and the supervisor reads it from its standard input.
- **The guest signs in.** For each boot, the supervisor makes two certificates and puts the guest's files into its initrd. [One connection for each boot](../../security/controls/one-connection-per-boot.md) says how they protect the connection and where the key stays.
- **The supervisor of a local workload has no certificate.** On a Mac, the server takes model requests on a Unix socket that only its own user can open. It treats every program of that user as a supervisor. No supervisor connects yet. Certificates come with the worker.
- **SPIFFE IDs, certificates, and launch tokens** come with the server. Commands in a local workload don't need them. Tokens come last. Until then, the server's records alone identify a launch.

## Open questions

- **Where does the guest's key stay after the boot?** When the guest agent crashes and starts again, it needs the key. If the guest agent deletes the file after the first read, the key is only in its memory, and a crash loses it. The first version works this way, so a crash of the guest agent ends the workload there. Recommendation: in `/run/afakt/guestconn/`, a folder in memory that only root can open. No container gets that folder. A keyring in the kernel wouldn't protect it better, because root can read that too. The alternative is a design in which the guest only checks the host certificate and doesn't need a secret. The guest agent then can't authenticate, so any program in the guest could connect in its place, but nobody can steal a key either.
- **Can a running guest get a new key?** Recommendation: yes, through a call from the host, for a guest that afakt still trusts. Nobody has designed the call. After a quarantine, there's no safe way to deliver a key. If an operator lifts the quarantine, the guest keeps the key of its boot. See [Containment](containment.md#lift-a-quarantine).
- **Which process adds the token of a forge to a Git request?** [Network credentials](network-credentials.md) covers this. Recommendation: the server, so that no process on the host has the token.
