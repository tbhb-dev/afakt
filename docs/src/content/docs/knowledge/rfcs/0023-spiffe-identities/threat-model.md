---
type: RFC Page
title: The threat model of the identities
description: The tables behind the security page, by the phases of the MAESTRO playbook. Actors, boundaries, assets, eleven new threats with their ratings, each attack with its answer, controls, and requirements.
x-afakt-id: 01mb47922kexv8nd74cfjft96c
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-30T20:30:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2026-12-31T12:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, workloads]
sidebar: {label: Threat model, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The threat model of the identities

**The design protects the server and other workloads from a hostile guest.** A worker that turns hostile only gets the workloads placed on it. Most depends on the code that checks a proof, and on the code that signs one. After a mistake in either, one party has the rights of another, and no second check would stop it. Whoever steals the authority's key can also pass for the server.

[Security](security.md) says this in words. People who build or review a step find the tables behind it here.

The model follows the [MAESTRO playbook](https://github.com/agentic-threat-modeling/MAESTRO/tree/37a1520a830058669e17bbc38fe949021c59b52d/playbook) v1.0.0 of the Open Worldwide Application Security Project (OWASP). Its depth is Full, because the design handles credentials. It covers phases 1 to 9, for the design and not for `main`. The terms, ratings, and IDs are those of afakt's [threat model](../../engineering/security/threat-model/index.md), and new IDs continue after those of [RFC-0019](../0019-workload-trust-boundary/threat-model.md).

## Context (phase 1)

| Question | Answer |
| --- | --- |
| Purpose | Workers on other computers, and agents that call afakt's API |
| During an outage | Nothing new starts, and models don't answer. Running containers go on |
| If somebody gets around it | They get the credentials and the files of workloads, or run workloads on somebody's computer |
| The most sensitive data | The authority's key, the lasting keys, and the credentials that a supervisor requests with its token |
| What the operator accepts | A compromised proxy has its workload's credentials. A worker's computer has everything of the workloads on it |
| Regulation | None that applies to one operator |

## Parts (phase 2)

The [data flows](tokens-and-routes.md#a-program-in-the-workload) and the [join](joining.md) have diagrams.

| Part | Layer of MAESTRO | Trust |
| --- | --- | --- |
| Authority, checks of proofs, policies | L6 Security and compliance | Trusted |
| Worker API, workload API, REST API, and what forwards them | L4 Deployment infrastructure | Trusted server. A forwarder sees only encrypted bytes of the first two |
| Worker, supervisor | L4 | Trusted for the workloads on that computer |
| Workload proxy | L4 | [Trusted, in a sandbox](../0019-workload-trust-boundary/threat-model.md#a-new-assumption) |
| `af` and the harness | L3 Agent frameworks | Hostile |
| Records and logs | L5 Evaluation and observability | Trusted |
| The operator, and whoever sends them a command | L7 Agent ecosystem | Trusted operator |

L1 (models) and L2 (data) have no part of this design. A model matters only because a text can mislead the agent that uses it.

## Actors (phase 3)

| ID | Actor | Here |
| --- | --- | --- |
| [TA1](../../engineering/security/actors/hostile-guest-code.md) | Hostile code in a guest | Has a placeholder. After a compromise of the proxy, it has the workload's certificate and the proxy's tokens |
| [TA3](../../engineering/security/actors/runaway-program.md) | Runaway program | Calls the API without a pause |
| [TA4](../../engineering/security/actors/network-reader.md) | Somebody on the private network | Can connect to the server's services, and try a string that they found |
| [TA6](../../engineering/security/actors/internet-stranger.md) | Stranger on the internet | Only if somebody [opens the worker API](security.md#on-the-open-internet) to it |
| **TA8** (new) | **A hostile worker.** Somebody took over its computer after the join, or a stranger joined it | Has a certificate, a lasting key, and the tokens of its workloads |
| **TA9** (new) | **Whoever runs a foreign server,** and sends somebody its command | Wants a computer that runs workloads |

The operator, their computers, and their accounts aren't actors ([A1](../../engineering/security/assumptions/trusted-computers.md)).

## Boundaries (phase 4)

| ID | Boundary | Proof | Strength |
| --- | --- | --- | --- |
| [TB2](../../engineering/security/boundaries/guest-to-supervisor.md) | Guest to the proxy | The host shows a certificate. No check relies on what the guest says | Strong. The proxy's reader and its sandbox carry it |
| [TB6](../../engineering/security/boundaries/supervisor-to-server.md) | Supervisor and proxy to the workload API and the REST API | Tokens, and the server's certificate | Strong. Moderate where an ingress gateway ends the encryption of the REST API |
| **TB14** (new) | Worker to the worker API | Certificates on both ends, or a token or a signed statement at the join and at a renewal | Strong |
| **TB15** (new) | From the operator's clipboard into a worker | The string itself. A person reads the server's name | Weak. For that reason, the string works once, for five minutes |

**Z11 is a new zone.** Each worker's computer is one, unless it's the server's own. It has trust for the workloads placed on it only.

**A new assumption, A9: only the private network can connect to the worker API and the workload API.** If it's wrong, [more limits become necessary](security.md#on-the-open-internet).

## Assets (phase 5)

[AF7](../../engineering/security/assets/boot-key.md), the key of a boot, goes. AF15 is for the value of an entry, which RFC-0019 adds without a number.

| ID | Asset | Class | Made and kept | Travels | Ends |
| --- | --- | --- | --- | --- | --- |
| AF16 | Authority's key | Restricted | Server, secret store | Never | After 10 years, or when somebody replaces it |
| AF17 | Token key | Restricted | Server. The private half in the secret store | Never | Signs for a day and checks for an hour more, or ends with a new authority |
| AF18 | Lasting key of a worker | Restricted | Worker. In the keychain, or in a file | Never | When somebody removes the worker |
| AF19 | Pasted string | Confidential | Server, and not stored | Terminal, clipboard, shell history, worker API | At its first use, or after 5 minutes |
| AF20 | Keys of certificates | Confidential | The process that uses it, memory only. The supervisor makes the proxy's | Through a pipe to the proxy | The proxy's with its proxy, and any other after an hour |
| AF21 | Tokens of a workload | Confidential | Server. Then in the memory of supervisor and proxy | TB6, TB14, and a pipe | After 5 or 15 minutes, or with the instance |

## Threats (phase 6)

| ID | Threat | Actors | Layer, taxonomy | Severity | Likelihood | Risk |
| --- | --- | --- | --- | --- | --- | --- |
| R22 | Authority's key stolen | TA4 | L6: T9, T3 | Critical | `Unlikely` | **High** |
| R23 | Pasted command used by a stranger | TA4 | L4, L7: T9 | High | `Unlikely` | Medium |
| R24 | Worker joined to a foreign server | TA9 | L7: T14 | High | `Unlikely` | Medium |
| R25 | Lasting key copied | TA4, TA8 | L4: T9 | High | `Unlikely` | Medium |
| R26 | Joined worker turned hostile | TA8 | L4: T13 | High | `Unlikely` | Medium |
| R27 | Workload's token stolen | TA4, TA8 | L6: T9 | High | `Unlikely` | Medium |
| R28 | One proof accepted in place of another | TA1, TA8 | L6: T9, T3 | High | `Possible`. `Unlikely` once [each pair](#each-pair) has a test | **High**, then Medium |
| R29 | Identity issued to the wrong party | TA8 | L6: T3 | Critical | `Unlikely` | **High** |
| R30 | Identity that works after its right has ended | TA8, TA1 | L4, L6: T3 | High | `Unlikely` | Medium |
| R31 | Flood of the identity services | TA1, TA3, TA4 | L4: T4 | Low | `Possible` | Low |
| R32 | Secret part of an identity in a record | TA4 | L5: T8 | Medium | `Possible` | Medium |

These old threats change, and keep their names:

- **[R21](../0019-workload-trust-boundary/threat-model.md#new-threats), a brokered credential misused,** covers the `afaktAPI` entry too. A misled agent can do with afakt's API whatever the entry and the policies allow. Medium, `Likely`, and **High**, as before.
- **[R1](../0019-workload-trust-boundary/threat-model.md#a-compromised-proxy), a compromised proxy,** also gives a guest the workload's certificate and its proxy's tokens. Its rating stays.

**Across layers,** the playbook's sixth pattern (a confused deputy) is R21 and R28 together: a misled agent asks, and a wrong check lets it. The fifth (one failure of trust that spreads) is R22. The fourth (a changed log hides an attack) is R32's other side, and the [records](security.md#records) answer it.

### Each attack

**Fixed** means that the pages of this RFC have the answer. **First build** means that the first step with that part has to contain it. **Later** is a step at the [end of the plan](changes-and-plan.md#later). **Accepted** is for the operator to agree with, in the words of the [security page](security.md#accepted).

| Threat | Attack | Answer | Decision |
| --- | --- | --- | --- |
| R22 | A backup or a copy of the disk has the authority's key | It's in the secret store. The token key is there too, and can do less. `afakt admin authority create` replaces both | [Fixed](authority.md#keys) |
| R22 | Somebody signs a certificate for a worker with the stolen key | The server knows each certificate that it issued. It refuses this one and raises an alarm | [Fixed](authority.md#certificates-that-the-server-knows) |
| R22 | Somebody passes for the server toward a worker | They also need a place in the network between the two. Only a new authority helps, which replaces the token key too | Accepted, with [steps for the operator](security.md#after-a-stolen-authority-key) |
| R22 | Somebody steals an intermediate, and not the root | The design doesn't have one. It would have worked on until its end | [Fixed](authority.md#one-key-and-no-intermediate) |
| R23 | Somebody finds the string in a chat, a history, or a list of processes, and uses it first | It works once, for 5 minutes. The operator's own paste then fails with `WorkerTokenUsed`, and says to remove the other worker | [Fixed](joining.md#a-token-works-once) |
| R23 | Somebody with a stolen sign-in of the operator creates a token | A record with the sign-in, and the list of workers | Accepted. Later, an approval with a passkey |
| R24 | The operator pastes a command from somebody else | The command shows the server and asks, unless it has `--yes` | [Fixed](joining.md#the-question-before-a-join) |
| R24 | A second join moves a worker to another server | It has a server, so the command does nothing | [Fixed](joining.md#the-command-on-the-workers-computer) |
| R25 | A cloned disk starts a second worker with the same identity | The run numbers show it. The server gives neither of the two new work, and raises an alarm | [Fixed](joining.md#a-copied-key) |
| R25 | A thief uses the key without starting a worker | Each use of a lasting key has a record with the address | First build |
| R25 | Somebody sends a signed statement again | It works only with its own certificate request | [Fixed](joining.md#the-signed-statement) |
| R26 | A hostile worker tries to get the input or the credentials of another worker's workload | The ID comes from the certificate. An instance of another worker gets 404, like one that doesn't exist | [Fixed](tokens-and-routes.md#rights-of-a-hostile-worker) |
| R26 | It says that it has much free room, and gets more work | A label that a person set decides where sensitive work goes | Accepted |
| R26 | It keeps the credentials that its workloads had | The operator revokes them at each site | Accepted |
| R27 | Somebody sends a token from another computer | It ends after 5 or 15 minutes, or with the instance | [Accepted](security.md#a-plain-token-or-one-with-a-key) |
| R27 | They renew it again and again | After 24 hours, only the worker can get a new one | [Fixed](lifecycle.md#renewal) |
| R27 | An ingress gateway in front of the REST API reads a token | The operator trusts it already, because it sees their own tokens too | Accepted |
| R27 | A late request of an old instance meets the next launch | The number of the instance is in the token | [Fixed](tokens-and-routes.md#checks-of-a-token) |
| R28 | A worker passes for the server at a join | The exact ID, before the token goes out | [Fixed](joining.md#the-requests) |
| R28 | A compromised proxy connects to the worker API with the workload's certificate | The kind of ID, `/worker/ID` | [Fixed](tokens-and-routes.md#checks-of-a-certificate) |
| R28 | A token with a second audience, another header, or another algorithm | afakt's checks around the library | [Fixed](tokens-and-routes.md#checks-of-a-token) |
| R28 | A request has two proofs, and the server checks one and believes the other | Each route counts only its own. A renewal with both fails | [Fixed](tokens-and-routes.md#the-proof-for-each-route) |
| R29 | A certificate request has the server's name in it, or wants to be an authority | Only the public key counts. The authority's certificate rules out another authority below it | [Fixed](authority.md#a-certificate) |
| R29 | A hundred joins at once with one token | One transaction | [Fixed](joining.md#a-token-works-once) |
| R30 | An open connection goes on after its certificate has ended, or after somebody has removed its worker | Each request checks both | [Fixed](tokens-and-routes.md#checks-of-a-certificate) |
| R30 | A client resumes an old encrypted session, and the server skips its check | No session tickets, and the check at each request | [Fixed](tokens-and-routes.md#checks-of-a-certificate) |
| R30 | A backup of the database brings a removed worker or an ended instance back | A token ends after 15 minutes at the latest. The operator goes through the list of workers | Fixed for tokens, and [accepted](security.md#after-a-restore) for workers |
| R31 | Thousands of handshakes or wrong tokens | [Limits](tokens-and-routes.md#limits) on size, time, and open connections, and the cheap checks first | First build |
| R31 | A guest floods the API through its proxy | The [limits of a workload](../0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) | Later, with those |
| R31 | A hundred workers wake up at once | Each waits for a random time. A hundred signatures take under a second | [Fixed](lifecycle.md#renewal) |
| R32 | A token, key, or string ends up in a log, a trace, a crash report, or Temporal | A type that prints as `[secret]`, and a test that searches for each | First build |
| R21 | A misled agent creates a worker token, or removes a worker | No workload can call these routes, whatever a policy says | [Fixed](joining.md#who-may-do-it) |
| R21 | A misled agent acts on another workload, or starts more agents | A route refuses a workload unless it lists that kind of caller. Then the policies decide | [Fixed](tokens-and-routes.md#policies). The operator accepts what the policies allow |

### Attacks without an effect

| Attack | Why |
| --- | --- |
| A program in the guest connects to the host before the guest agent | The host trusts neither of them. In the worst case, that start fails |
| The guest answers wrongly, or ignores a wrong certificate | It could only fool itself |
| The guest's clock is wrong | [The guest's check](authority.md#the-guests-check) doesn't use a clock |
| A guest with the old authority resumes | Its check fails, and the workload gets a new instance from its disks |

## Each pair

A check that takes one proof for another is the likeliest mistake here. Each cell says what refuses the proof first. The [trial](changes-and-plan.md#trial-results) ran every pair of tokens and every certificate at the worker API. It didn't try the two statements in each other's place, or a token in the body of a join.

| Somebody shows | `POST /v1/join`, header | `POST /v1/join`, body | `POST /v1/token`, worker API | Rest of the worker API | Workload API | Route for models | REST API |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Join token | **Works,** but only with the statement in the body | `typ` | `typ` | No certificate | Audience | Audience | Audience |
| Statement of a join, with the join token in `sub` | `typ` | **Works,** but only with that token in the header | `sub` | No certificate | `typ` | `typ` | `typ` |
| Statement of a renewal, with the worker in `sub` | `typ` | `sub` | **Works** | No certificate | `typ` | `typ` | `typ` |
| Token for the workload API | Audience | `typ` | `typ` | No certificate | **Works** | Audience | Audience |
| Token for the models | Audience | `typ` | `typ` | No certificate | Audience | **Works** | Audience |
| Token for the API | Audience | `typ` | `typ` | No certificate | Audience | Audience | **Works** |
| A person's access token | Form | Form | Form | No certificate | Form | Form | **Works,** as that person |
| Placeholder of a guest | Form | Form | Form | No certificate | Form | Form | Form |
| Worker's certificate | Doesn't count | Doesn't count | **Works** | **Works** | Doesn't count | Doesn't count | Doesn't count |
| Workload's certificate | Refused, by its ID | The same | The same | The same | Doesn't count | Doesn't count | Doesn't count |
| Server's certificate | Refused, by its ID | The same | The same | The same | Doesn't count | Doesn't count | Doesn't count |

**A join needs both parts,** and fails without either. **Doesn't count** means that the server ignores a certificate or never requests one. The route's [own proof](tokens-and-routes.md#the-proof-for-each-route) still has to come. **Anything from another deployment** fails because of its trust domain, or because of its signature if both have the same name.

| Somebody shows, as the server | To a worker, a supervisor, or the proxy | To a guest |
| --- | --- | --- |
| Server's certificate | **Works.** On the REST API, only if [the server says](tokens-and-routes.md#services-and-addresses) that it shows this one | Refused, by its ID |
| Ordinary certificate for a host name | Refused, by its authority. **Works** only for the proxy on the REST API, if the server says so | Refused, by its authority |
| Worker's certificate | Refused, by its ID | Refused, by its ID |
| Workload's certificate | Refused, by its ID | **Works,** if it's the guest's own workload |

**The token for signatures isn't in these tables.** It comes with [`gitSigning`](../0009-credential-brokering/signing.md#gitsigning), and its audience keeps it off every other route. Its own route then gets the same test.

**The format doesn't separate them.** A signed JSON Web Token (JWT) may only have the type `JWT` or `JOSE` in SPIFFE, and afakt's certificates allow both ends of a connection. What's left is the audience, the subject, and the exact ID. RFC 8725 calls these [rules that exclude each other](https://www.rfc-editor.org/rfc/rfc8725.html#section-3.12).

## Controls (phase 7)

| ID | Control | Kind | Threats |
| --- | --- | --- | --- |
| C23 | The exact name on each connection, and never any name of the trust domain | Preventive | R28 |
| C24 | One audience for each token, with a fixed kind of subject, header, and algorithm | Preventive | R27, R28 |
| C25 | Only the public key from a certificate request | Preventive | R29 |
| C26 | The server's own record at each request | Preventive | R26, R27, R30 |
| C27 | A worker token that works once, for one key | Preventive | R23 |
| C28 | A question before a join | Preventive | R24 |
| C29 | A statement that works only with its certificate request | Preventive | R25 |
| C30 | A list of the certificates that the server issued | Detective and preventive | R22, R29 |
| C31 | A token key that changes each day, with its private half only in the secret store | Preventive | R22 |
| C32 | The kinds of caller on each route | Preventive | R21, R28 |
| C33 | A record of each identity, without its secret part | Detective | R22, R23, R25, R28, R29, R32 |
| C34 | Limits before the first signature | Preventive | R31 |

A new authority, which also replaces the token key, is the corrective control for R22, and `afakt worker remove` is the one for R23, R25, and R26. Each threat with the risk High has a preventive and a detective control.

These controls change with the build: [C5](../../engineering/security/controls/one-connection-per-boot.md), where the guest no longer shows a certificate, and [C8](../../engineering/security/controls/minimal-supervisor-environment.md), which also covers tokens in a pipe.

### Requirements

These are proposals for `docs/src/requirements/`. Each gets its file with the step that fulfills it.

| Name | If or when | System | Response | Test |
| --- | --- | --- | --- | --- |
| `join-token-once` | If a join token comes back with another key | Server | refuse it | 100 joins at once with one token create one worker |
| `join-lost-answer` | If the same key joins again with its token | Server | answer with the same worker | The network loses the answer, or the signing fails. The second try gets the same ID |
| `join-checks-server` | When a worker joins | Worker | check for the server's own ID before it sends the token | No request gets to a listener with another worker's certificate |
| `join-asks-first` | When a person runs `afakt worker join` | Command-line tool | show the server's address and trust domain, and wait for a yes | Without a terminal and without `--yes`, nothing happens |
| `certificate-names-from-record` | When it signs a certificate | Server | take only the public key from the request | A request with the server's name and with an authority's rights gets a worker's ordinary certificate |
| `proof-of-another-kind` | If a route gets a proof that's for another route | Server | give it no right | Each cell of the [table](#each-pair), a join without one of its two parts, and a renewal with two proofs |
| `certificate-at-each-request` | While a worker's connection is open | Server | check the certificate's end and the worker's record at each request | The certificate ends, and somebody removes the worker. Each time, the next request fails |
| `certificate-not-issued` | If a certificate is valid and isn't on the server's list | Server | refuse it, and raise an alarm | A certificate that a copy of the authority's key signed, also with a serial number from the list |
| `worker-own-instances` | If a worker sends the ID of another worker's instance | Server | answer as if it didn't exist | Each route below `/v1/workload-instances/{id}/` |
| `two-workers-one-key` | If two running workers have the same identity | Server | give neither of them new work, and raise an alarm | A copied folder starts on a second computer |
| `identity-after-sleep` | When a computer wakes up after its certificates have ended | Worker | get a new one without a person | The clock moves on by three hours, and by 30 days |
| `workload-cannot-add-workers` | If a workload calls a route for worker tokens or workers | Server | refuse it, whatever a policy allows | A policy that allows everything |
| `identity-not-in-records` | | afakt | keep each token, private key, pasted string, and certificate request out of logs, traces, crash reports, and Temporal | A search for each of them after a join, a launch, and a failure of each |
| `join-recorded` | When a worker joins | Server | write the audit record in the same transaction | The record fails, and there's no worker |

## Code on main (phase 8)

The model found nothing of this design on `main`, and counted each control as not implemented. Its ratings still do, although parts have come since then. With both addresses set, `afakt-server-next` serves the worker API and the workload API. `afakt-worker-next` joins it, and sends its reports and claims to the worker API with its certificate. Before it starts a supervisor, the worker requests `reissue` and passes the token to it over a pipe. With that token, the supervisor records on the workload API what the workspace started with. Credentials and model requests still go over `link.sock`. This is there:

| Part | Today | For this design |
| --- | --- | --- |
| [`platform/spiffe`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/platform/spiffe) | Names, the trust bundle, the checks of tokens, statements, and certificates, and the settings of Transport Layer Security (TLS) for the worker API and the workload API | The guest's check |
| [`modules/identity`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/identity) | The authority with its key in the secret store, the token key, signing of certificates and tokens, and the list of workers' certificates. With both addresses set, `afakt-server-next` starts it | `afakt admin authority create`, which replaces the authority |
| [`lifetimes.go`](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/identity/lifetimes.go) | A token for the workload API lasts 24 hours, and a replaced token key still counts for 25 hours | 15 minutes and 1 hour, once supervisors renew their tokens |
| [Workload API](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/httpapi/workload) of `afakt-server-next` | `POST /v1/token` at an address of its own, which gives new tokens and certificates | The routes for credentials and model requests there. Also `InstanceEnded` or `InstanceSuperseded` for an instance that's over, where it answers `InstanceNotCurrent` |
| Records of [joins](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/app/worker_audit.go) and [proofs](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/cmd/afakt-server-next/refusals.go) | Records of worker tokens, joins, removals, a lasting key's certificate, and a token from `reissue`. On the worker API, also of a refused proof at a join or a renewal, and of a certificate that the server didn't issue | A workload's first certificate, each other refused proof, also on the workload API, and the run beside a lasting key's certificate |
| A worker's [join and renewal](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/app/worker_joiner.go) and its [lasting key](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/adapters/workerkey) | `afakt-worker-next` joins with `afakt-next worker join`. It renews its certificate, and keeps its lasting key in the Keychain, the Credential Manager, or a file | `afakt worker leave`, and the check for [a copied key](joining.md#a-copied-key) |
| [`records/claim.go`](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/adapter/outbound/store/records/claim.go) and [`instance_claim.go`](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/app/instance_claim.go) | A repeated claim gets the same receipt. The answer to a claim has only that, without a token, so no claim writes `vouched_at` | The answer has all three, with `vouched_at` in the token, and the token stays out of the stored receipt |
| A supervisor's [document](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/handover/access.go), [client](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/adapters/workloadapi), and [link to its proxy](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/adapters/supervisor/server.go) | The document with the worker's token, a client for credentials, the reading of an answer with a token, and the way to give a proxy its tokens. A supervisor gets its token from the worker, and sends it with the record of a workspace. Credentials don't use it yet | The supervisor renews its token and gives its proxy tokens. A model request that met a refused token gets `Retry-After: 5`, where [`serverlink`](https://github.com/tbhb-dev/afakt/blob/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/platform/serverlink/client.go) says 1 |
| [`supervisorlink`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/adapter/inbound/supervisorlink), and in `afakt-server-next` [`httpapi/workload`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/httpapi/workload) | With `afakt-server`, reports and claims take the worker's ID from the request. With `afakt-server-next`, requests for credentials still take the ID and the claim that way, on `link.sock`, and the record of a workspace takes a token on the workload API. Only programs of the server's user can connect | The worker's ID leaves these requests, and a certificate or a token says who asks. A request for credentials loses the claim too, and reports and claims keep the checks of run and reservation |
| Model requests | `supervisorlink`, and in the `-next` programs [`llmlink`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/models/internal/adapters/llmlink), take the workload's ID from `Afakt-Workload-Id` | A token and a route on the workload API replace it |
| [`secretstore`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/secrets/internal/adapters/secretstore) | The Keychain, the Credential Manager, and encrypted values in the database. Nothing for the Secret Service | A worker on Linux keeps its key in a file first |
| [`guestconn`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/support/guestconn) and [`bootfiles`](https://github.com/tbhb-dev/afakt/tree/1b1bfe7ed52c34a17981765ed7bcb8dc388b4309/internal/modules/workloads/internal/adapters/bootfiles) | For each boot, a certificate for each end that signs itself, valid from 1970 to 9999 | Both go |
| Tests | The pairs of tokens and statements, certificates over TLS, a certificate that a copy of the authority's key signed, the pairs at both APIs of `afakt-server-next`, and a worker's join and renewal | The pairs at the route for models and the REST API, and a real second computer |

## Remaining risk (phase 9)

The owner of each risk is the operator. High risks get a new look every three months, and Medium ones every six. A change of a check or of the authority also needs one.

| ID | Before the controls | After them | State |
| --- | --- | --- | --- |
| R22 | High | High | Accepted. A new authority repairs it, with a new token key, and [each worker joins again](security.md#after-a-stolen-authority-key) |
| R28 | High | Medium | Mitigated, once each pair has its test |
| R29 | High | High | Mitigated. The rating stays, because one mistake there would be critical |
| R21 | High | High | Accepted, as in RFC-0019. The policies limit it |
| R23, R24, R25, R26, R27 | High | Medium | Mitigated. The operator [accepts](security.md#accepted) the rest |
| R30 | High | Medium | Mitigated. The operator accepts that removed workers come back after a restore |
| R32 | High | Medium | Mitigated |
| R31 | Medium | Low | Later |

**Phase 10 isn't done.** The model gets new ratings with each step that somebody builds, and the pages under [security](../../engineering/security/index.md) get the new records then.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
