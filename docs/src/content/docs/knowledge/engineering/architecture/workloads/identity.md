---
type: Architecture
title: Workload identity
description: The ID and hostname of a workload, its keys, how its guest and its supervisor authenticate, which identity a request gets, and who may use the workload.
x-afakt-id: 01mag7azrzezwszpskp0rny3sc
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:39:14Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:39:14Z"
tags: [afakt, workloads, architecture]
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
- **It's never used again.** Resuming a workspace creates a workload with a new ID.
- **Both forms work as input.** URL paths leave out `workload_`, as in `/workloads/01kd2y8m3zf5s9q7v4x6n0t1ab`, and accept it too.
- **The server makes it.** With `--local`, `afakt` does, in the same format. Two of them can't collide in practice.

**The hostname** in all containers of a workload is the ID in lowercase, without `workload_`. A log line with a hostname leads to the workload that way. The name doesn't resolve anywhere outside.

A `--name` is a label for people. afakt uses the ID everywhere else.

## Identities

Inside a deployment, each party has a [SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/) ID. The trust domain is one name for the whole deployment, `example.com` in this table. An operator sets it once, and it never changes.

| Party | ID | How it proves it |
| --- | --- | --- |
| Server | `spiffe://example.com/server/ID` | Certificate |
| Worker | `spiffe://example.com/worker/HOST` | Certificate |
| Supervisor | `spiffe://example.com/workload/ID/supervisor` | Certificate, in memory only |
| Launch | `spiffe://example.com/workload/ID/launch/ID` | A token that the supervisor gets for it |
| Workload | `spiffe://example.com/workload/ID` | Not at all. The supervisor speaks for it |

- **The supervisor and its workload are different parties.** The supervisor's rights cover its own work, such as reporting the state. They don't extend to requests from the guest.
- **afakt runs its own certificate authority.** An offline root signs an online intermediate, which signs the rest. The CA is part of the server, so a deployment doesn't need another service for it.
- **Certificates last about an hour.** Each party renews its own near the halfway point, over the connection it already has, with a new key.

### Certificate of a supervisor

![The worker writes the control key and the launch record for the supervisor. The supervisor sends the hop certificate and the token to the proxy, and makes a key for itself. Its certificate request goes to the worker and on to the server. The certificate comes back the same way, and with it, the supervisor opens the supervisor link. Separately, the guest agent connects to the proxy and checks the hop certificate. Then it sends its proof of the token, which the proxy accepts.](./identity.d2)

1. The supervisor makes a key in memory. The key never leaves the process.
2. It sends a certificate request to the worker over the control socket.
3. The worker passes the request to the server.
4. In its own records, the server looks up whether the workload is on this worker, and whether the lease generation is current. It takes the ID from there and ignores the one in the request.
5. With the certificate, the supervisor opens the supervisor link to the server. Later renewals use that link.

A worker can only vouch for workloads that the server placed on it. A stolen worker certificate doesn't open the workloads of another host.

**After a long sleep, certificates have expired.** The worker has a second, permanent key in the keychain of the operating system. With it, the worker gets a new certificate and then vouches for its supervisors again. Revoking this key removes the host.

## Keys

| Key | Made by | Kept in | Lifetime | Good for |
| --- | --- | --- | --- | --- |
| Control key, 32 random bytes | Worker, or `afakt` with `--local` | Launch record | The workload | Using the control socket |
| Hop token, 32 random bytes | Supervisor | Proxy and guest | One boot | The guest's proof to the proxy |
| Hop certificate and its key | Supervisor | Proxy. The guest has only the certificate | One boot | The proxy's proof to the guest |
| Supervisor key | Supervisor | Its memory | About an hour | The supervisor link |
| Launch token | Server | Supervisor's memory | About 5 minutes | Requests of one launch |
| Certificate authority of the workload | Supervisor | Its memory | The workload | Certificates for internal names. See [Network credentials](network-credentials.md) |
| Disk key | Server | Server, encrypted. A worker gets it for one park or resume | The workspace | Parked disks. See [Virtual machine disks](vm-disks.md) |

- **None of them is in an argument, the environment, or a log.**
- **The hypervisor process can't read any of them** except the hop material, which is in the boot files of its own guest.
- **Credentials for models, forges, and other services are never on this list.** They don't enter the workload. People store them on the server with `afakt secret`. [Network credentials](network-credentials.md) has the details.

## From the guest to the host

Connections always start in the guest, which dials the host. It has no listener for the host.

**The socket identifies the virtual machine.** The hypervisor gives each machine one of its own, and a connection on it can only come from that machine.

**A proof identifies the guest agent of this boot:**

1. The supervisor puts the token and the certificate into the files that the guest boots from. Another workload never sees them.
2. The guest agent connects with Transport Layer Security (TLS) 1.3. It accepts this one certificate and no other.
3. Next comes the proof, `HMAC-SHA256(token, exporter)`. The exporter is a value that both ends derive from this TLS session, with the label `EXPORTER-afakt-hop-v1` (proposed). A recorded proof is useless in another session.
4. The proxy compares the proof with its own result, in constant time, and answers with one byte. After a wrong proof, it closes the connection.
5. HTTP/2 starts now. Someone without the token never gets as far as that parser.

The proof has to arrive within 4 seconds of the connection, and the first message within 2 seconds after that.

**The proof only shows that a program had access to the boot files.** Root in the guest has that too. The check separates the guest agent from ordinary programs in a container, and one workload from the next. It doesn't make the guest trustworthy.

**Each workload gets new material,** because its virtual machine boots only once. A program can copy the token to the workspace, but it's useless in the next workload that mounts the same files.

## From the workload to the server

A model request, or another request to one of afakt's own services, goes to the proxy. The proxy sends it over the supervisor link, which already identifies the workload. More rules apply to the launch in it:

1. **If a launch runs, the request is from that launch.** Otherwise, it's from the workload.
2. **The server looks that up in its records.** The guest can't influence it.
3. **Credentials from the guest don't count.** For internal names, the proxy removes `Authorization`, cookies, and API keys from the request. A token that a person pasted into a workload can't act there.
4. **A workload can never do more than its launch.** On its own, it may read its record and report its ports and telemetry. A process that a launch left behind gains nothing.
5. **An unknown request fails.** It doesn't fall back to the rights of the supervisor or the worker.

- **All programs in the guest count as one party.** While a launch runs, a command from `exec` acts as that launch too. The guest's kernel could tell them apart, but afakt doesn't trust the guest. [Process identity](process-identity.md) describes what the guest reports for display.
- **A workload serves one agent.** Later launches of the same agent can use the same workload. Another agent needs a new one, because the first one may have left something behind.
- **The launch token** has the [token format of SPIFFE](https://spiffe.io/docs/latest/spiffe-about/spiffe-concepts/), and it only works together with the supervisor's certificate. The supervisor adds it to each stream that it opens for the launch. When the launch ends, the server closes the streams and refuses the token, whatever its expiry time.

## Who may use a workload

| Way in | Who decides |
| --- | --- |
| The server's API | Policy on the server, for each request. It looks at the user, the project, and the operation |
| `--local` | The file system. Whoever can open the workload's folder can use the workload |
| Control socket | The control key |
| Supervisor link | The server refuses a link that doesn't fit its records. The supervisor checks the server's certificate |
| From another workload | Nobody. Workloads can't connect to each other |
| From inside | A guest can't call the server's API. The names `api.afakt.internal` and `mcp.afakt.internal` fail until the API has authentication |

**The control key protects against accidents and confined processes,** such as a hypervisor process that an attacker took over. It doesn't protect against another program of the same user, which can read the launch record. afakt treats all programs of one user account as one party. See [One person per account](../../security/assumptions/one-person-per-account.md).

After a wrong key, the supervisor closes the connection. A caller has 1 second to send the key, and 64 callers can be in that phase at once.

## When something fails

| Failure | Result |
| --- | --- |
| The guest's proof is wrong or late | The proxy closes the connection. Without a session after 30 seconds, the workload is `lost` |
| The server refuses the certificate request | The workload doesn't start |
| The supervisor link breaks | The supervisor connects again. Requests to the server fail until then, and the containers run on |
| The certificate expires during an outage | The worker vouches again |
| The supervisor crashes | Its keys disappear with it, and the workload is `lost`. The next workload has new keys |
| A worker loses a workload to another one | The lease generation goes up. The server and the supervisor refuse the old worker |
| Somebody steals the hop token | It only works from inside the same virtual machine, during the same boot |

## In the first iteration

- **`create` makes the ID** from random text, without the prefix. The hostname doesn't follow from it yet.
- **There's a control key,** as this page describes. `create` makes it, and the supervisor reads it from its standard input.
- **The guest doesn't prove anything.** The supervisor accepts one connection for each boot, on the machine's own socket, and then closes the port.
- **SPIFFE IDs, certificates, and launch tokens** come with the server. Commands in a local workload don't need them.

## Open questions

- **How does the supervisor of a local workload authenticate to the server?** It needs the server for the model requests of an agent, and there's no worker to vouch for it. Recommendation: start with a Unix socket that only the same user can open. The server then treats the supervisor as that user's, and certificates come with the worker.
- **Where does the hop token stay after the boot?** When the guest agent crashes and starts again, it needs the token. Recommendation: in a folder in memory that only root can open. The alternative is a design in which the guest only checks a signature from the host and doesn't need a secret. The guest agent then can't prove anything, but nobody can steal the token either.
- **Can a running guest get a new token?** Recommendation: yes, through a call from the host, for a guest that afakt still trusts. After a quarantine, there's no safe way to deliver one. A guest that an operator releases in place keeps the token of its boot. See [Containment](containment.md#release-in-place).
- **Which process adds the token of a forge to a Git request?** [Network credentials](network-credentials.md) covers this. Recommendation: the server, so that no process on the host has the token.
