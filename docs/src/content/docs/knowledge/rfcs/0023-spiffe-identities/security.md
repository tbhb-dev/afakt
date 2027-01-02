---
type: RFC Page
title: Security of the identities
description: The risks of afakt's identities with their limits, the attacks with a high risk, a plan for a stolen key, and the risks that the operator accepts.
x-afakt-id: 01mb43qh9zfp7r22arrbjdk2s6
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
tags: [workloads, security]
sidebar: {label: Security, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Security

The operator trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md). Everything in a virtual machine is hostile. A worker's computer has the operator's trust only for the workloads placed on it.

The [threat model](threat-model.md) has the tables behind this page.

## Risks and limits

| Risk | What limits it | What stays |
| --- | --- | --- |
| Somebody steals [the authority's key](#a-stolen-authority-key) | It's in the secret store, and the server refuses a certificate that it didn't issue | They can pass for the server toward workers, until the operator replaces the authority |
| A check [takes one proof for another](#one-proof-passes-for-another) | Exact names, one audience, and a test for each pair | A pair that nobody has thought of |
| The server [signs a name for the wrong party](#the-wrong-party-gets-a-name) | Names come from the server's records only | A mistake in that code |
| A misled agent [uses afakt's API](#a-misled-agent-uses-the-api) | It can never add a worker, and the policies limit the rest | Whatever the policies allow |
| A guest compromises the proxy | The proxy can't renew anything or request a credential | It has the proxy's tokens while it runs, for the API, the models, and signatures |
| Somebody else uses the pasted command first | It works once, for 5 minutes | Their worker gets work until the operator removes it |
| The operator pastes a stranger's command | [The command asks first](joining.md#the-question-before-a-join) | A stranger's server that somebody accepts can run virtual machines on that computer |
| Somebody takes over a worker's computer | It has no rights beyond its own workloads | Everything that these workloads have |
| Somebody copies a lasting key | The server notices [two workers with one key](joining.md#a-copied-key), and records each use | A careful thief acts as that worker until somebody removes it |
| Somebody steals a workload's token | It ends after 15 minutes at most, and nobody can renew it for longer than a day without the worker | Until then, it works from another computer |

## Attacks with a high risk

### A stolen authority key

This is R22.

1. Somebody gets into the server's account, or gets a backup together with the key that opens it.
2. With the authority's key, they sign a certificate for `spiffe://prod.example.com/server`.
3. In the network, they put themselves between a worker and the server.
4. The worker connects to them. They give it workloads of their own, and read what the running ones send.

**Signing one for a worker doesn't help them at the server,** which [knows every certificate that it issued](authority.md#certificates-that-the-server-knows). An attempt also raises an alarm, which is the way to notice the theft. In step 4, the worker can't notice anything.

Step 1 already gives them everything on the server, so a second key wouldn't protect more. [One key is enough](authority.md#one-key-and-no-intermediate).

### One proof passes for another

This is R28, and the likeliest mistake.

1. A guest compromises its proxy, and takes the certificate of its workload.
2. It connects to the worker API with it. The signature is right, and so is the trust domain.
3. If the server only checked these two, the guest would now be a worker.

A worker could pass for the server in the same way when another worker joins. In a [trial](changes-and-plan.md#trial-results), both worked with the library's check for any member of the trust domain, and both failed with the exact name. The library also accepts a token with a second audience, a wrong kind of subject, or another field in the header. afakt's checks refused each of these.

**The answer is [a table with every pair](threat-model.md#each-pair),** and a test for each cell in the first build. One package has all checks, and no other code may import the library.

### The wrong party gets a name

This is R29.

1. A hostile worker sends a certificate request with the name of the server in it, or one for an authority.
2. A server that copies names or extensions from the request signs it.
3. The worker is now the server, or signs names itself.

Code that copies made each of these work in a trial.

**The server takes only the public key,** and gets every name from its own records. The authority's certificate also rules out another authority below it. Even after such a mistake, a worker then can't sign names.

### A misled agent uses the API

This is a case of [R21](../0019-workload-trust-boundary/threat-model.md#new-threats), a credential misused.

1. An issue or a web page has instructions for the agent.
2. The agent runs `af`, and its requests have the workload's token.
3. It does whatever the policies allow, such as closing issues or starting more agents.

No check can tell a good request from a bad one here. **A short list of rights helps.** Each route refuses a workload unless it says that it takes one. Routes for workers, worker tokens, secrets, and passkeys never do. Each request's record has the launch and the agent.

An agent that runs outside a workload, in the operator's own account, can use the server's Unix socket and create a worker token. That's [a risk that RFC-0022 has too](../0022-passkeys-and-oauth/security.md#risks-for-the-operator-to-accept).

## After a stolen authority key

1. Find out how the key got out, and close that way first. Otherwise, the next key gets out too.
2. On the server's computer, run `afakt admin authority create`. The server makes a new authority key and deletes the old one. It also deletes every [token key](authority.md#keys) with its public half, so all tokens end at once, and makes a new one. It forgets every certificate and closes every connection. The trust domain keeps its name.
3. On each worker, run `afakt worker leave`, and join again with a new token. **The worker stays the same,** with its name and its disks, because it still has its lasting key.
4. Look through the records for certificates that the server refused, and for workers that you don't know.
5. Replace the credentials of each workload that ran in the meantime, at their sites. If somebody was in the server's account, replace every secret in its store.

**What it costs:** one pasted command for each worker. Workloads go on running. Between steps 2 and 3, they have no models and no API. A guest that loses its connection in that time ends, and its workload gets a new instance from its disks.

**A stolen token key ends with the same command,** and there's no second one for it. Without the command, it works for 25 hours at most from when the server made it: one day of signing, and one hour in which its public half still checks tokens. That takes a server that changes the key on time. If the server is off at that time, or the change fails, the key's tokens can pass for longer, at most until an hour after the server has made the next key. For now, `main` has [longer lifetimes](lifecycle.md#lifetimes): 49 hours at most from when the server made the key, or until 25 hours after the server has made the next key if the change comes late.

## Effects of a removal

| After `afakt worker remove` | Ends |
| --- | --- |
| The worker's certificate, its lasting key, and its open requests | With the next request |
| The tokens of its workloads, after `--force` | With the next request |
| Its virtual machines | When the worker hears of it and does what it should. A hostile one lets them run |
| Tokens of a GitHub App that its workloads had | The server revokes them |
| Other credentials that its workloads had | Never by itself. Replace them at the site |

## After a restore

A backup of the database brings back what somebody has removed since then:

| What | After the restore |
| --- | --- |
| Tokens of workloads and join tokens | Each works until its own end, 15 minutes at most. If the backup is from before the current [token key](authority.md#keys), none works |
| Certificates issued since the backup | The server doesn't know them, and raises its alarm once for each. Their workers prove their lasting keys and get new ones |
| Workers that joined since the backup | Unknown. They join again |
| **Workers that somebody removed since the backup** | **They work again.** Run `afakt worker list`, and remove them once more |
| Instances that ended since the backup | The worker's next report doesn't have them. The server then records their loss |
| Instances that started since the backup | The server doesn't know them, and [has the worker stop them](../../engineering/architecture/workloads/scheduling.md#reports) |

This step comes in the manual beside [RFC-0022's two commands after a restore](../0022-passkeys-and-oauth/enrolling.md#after-a-restore), and until then, a removed worker can get certificates with its lasting key, and new workloads with their credentials.

## A plain token or one with a key

The token for the workload API is a bearer token. Whoever has it can use it. If it were bound to a key of the supervisor, a thief would need that key as well.

| | Plain | With a key |
| --- | --- | --- |
| A thief who can read the supervisor's memory | Has the token | Has the token and the key |
| A token that got into a log | Works for up to 15 minutes, and for a day with renewals | Useless |
| Each request | The token | The token, and a signature over the request with the time |
| To build | Nothing more | A first exchange that binds the token, a signature in the supervisor and its check in the server, and a rule for repeated ones. That's about a week with its tests, a guess |

**The operator chose the plain one.** What's left is a token in a log, and [a test](threat-model.md#requirements) searches the logs for it. If the workload API ever has to be open to the internet, build the key first.

## On the open internet

The services for workers and workloads are for a private network. If somebody opens the worker API to the internet:

- **Nobody gets in by that alone.** Each route needs a certificate or a signature.
- **A stolen string, lasting key, or token works from anywhere.** In a private network, a thief has to be there first.
- **Strangers can keep the server busy** with handshakes. Without limits for each address, workers wait too.
- **A mistake in Go's encryption or in its reader for certificates** is open to everybody.

Allow only the addresses of your workers, or use a private network between them. Before anybody opens it for longer, limits for each address and [the token with a key](#a-plain-token-or-one-with-a-key) have to exist.

## The guest's connection

Only the own host is at the other end of a machine's virtual socket. With the certificate, a guest notices if somebody connected the wrong ends. It isn't protected from its own host, which starts the machine and writes its files.

**The guest has no secret that proves its identity.** The key for `dns.afakt.internal`, which [RFC-0019 keeps](../0019-workload-trust-boundary/changes.md#parts-of-the-older-designs), is no identity.

Which program in the guest has connected is unknown to the host. That's no loss. Root in the guest could read the old key too, and the host doesn't trust anything that a guest says.

## Records

| Action | When | Has |
| --- | --- | --- |
| `worker-tokens.create`, `worker-tokens.delete` | Somebody creates or ends a token | Token's ID, and who did it |
| `workers.join` | A worker joins | Token's ID, worker, name, network address, and a hash of the lasting public key |
| `workers.remove` | Somebody removes a worker | Worker, and who did it |
| `certificates.issue` | A worker proves its lasting key. A workload's instance gets its first certificate | Party, serial number, network address, run |
| A refusal, as [everywhere](../../engineering/architecture/audit/actions.md#refusals) | A proof is wrong, and which rule refused it | Service, rule, network address. Repeated ones count together |

**Who used an identity** is in the record of each action. A workload's request to the API has its instance, launch, and agent there, with the token's `jti`. An ordinary renewal has no record.

**No record has a token, a key, the pasted string, or a certificate request.** In the code, each of these has the type that [prints as `[secret]`](../0010-secret-types/types.md#the-provider-interface). They never go through Temporal, and each of these programs turns core dumps off. A serial number or a `jti` is harmless.

A record of a worker has its name and network address. In a deployment with more people, that says where somebody's computer is. It stays as long as the other audit records.

## Accepted

These go with the approval of this RFC:

1. **Whoever has the server's account has every identity.** The authority's key is there, and no offline copy protects it.
2. **A hostile worker has everything of the workloads placed on it,** also their credentials. By claiming to have room, it can attract more. Give sensitive work a `workerSelector` with a label that you set yourself.
3. **Until it ends, a stolen token works from another computer.**
4. **With a stolen sign-in of the operator, somebody can add a worker** that outlasts the sign-in. It then shows in the list and in a record.
5. **Trust a pasted command only as far as its source.** Whoever gets you to paste one can run any program on that computer, and doesn't need afakt for it.
6. **An old backup brings a removed worker back** until somebody removes it again.
7. **An ingress gateway that ends the encryption of the REST API** can read workloads' tokens, as it can read yours.
8. **A misled agent can do what the policies allow.**

---

*An AI model drafted this analysis with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
