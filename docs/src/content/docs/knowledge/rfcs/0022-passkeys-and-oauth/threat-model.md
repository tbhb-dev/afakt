---
type: RFC Page
title: The threat model in phases
description: The full threat model of the sign-in with the MAESTRO playbook, from who attacks to what stays, with ratings before and after the changes that it led to.
x-afakt-id: 01mb47dvw3e5htsm3c9atdmn7q
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, server, web-ui]
sidebar: {label: Threat model, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The threat model in phases

## In short

**The passkeys and the OAuth library hold up. The weak places are between them, and around the person.** No attack got past a signature or a comparison of addresses. These did better:

- **A yes that somebody else can use.** A stranger's device code, or a page that starts a sign-in with its own port as the callback. The design now stops both, as far as a design can.
- **A check that everybody takes for the library's.** Alone, `go-webauthn` accepts one approval for two requests and a counter that goes backward. The OAuth library accepts a refresh token in the place of an access token. afakt has to check these itself.
- **A passkey app that says it asked the person, and didn't.** The server can't see that. The operator has to accept it, or use another app.
- **An agent outside a workload.** For the server, it's the operator.

This page follows the Open Worldwide Application Security Project (OWASP) [MAESTRO Threat Modeling Playbook](https://github.com/agentic-threat-modeling/MAESTRO/tree/37a1520a830058669e17bbc38fe949021c59b52d/playbook) v1.0.0 at its **Full** depth, phases 1 to 9. It uses the terms, IDs, and ratings of the [security pages](../../engineering/security/threat-model/index.md). New threats, controls, and assumptions have names here. They get their numbers with the code.

## Phase 1: Business context

| Field | Value |
| --- | --- |
| Business function | Decides who's the operator, and who may approve |
| Criticality | High. Whoever signs in can start agents and workloads, and use the secrets that they may use. Whoever approves can do more |
| Data | Restricted: tokens, codes, sessions, and a signing key. Confidential: names and times of sign-ins |
| Rules from outside | None |
| People | One operator, who's also the owner of each risk. No other users |
| Hard limits | A stranger or a workload never gets a sign-in, an approval, or a way into the server |
| Risks taken already | The operator trusts their computers with every account ([A1](../../engineering/security/assumptions/trusted-computers.md)). That includes the proxy on them |

**Why Full depth:** the first two of the playbook's questions get a yes, about business-critical systems and Restricted data.

## Phase 2: Architecture

Level 0 has the sign-in as one process:

![Level 0. An operator with a browser sends passkey answers and requests to the sign-in of afakt, and gets pages, sessions, and numbers. In the terminal on the server's machine, they get the address with a code and type the number of a new passkey. On another computer, afakt sends codes and gets tokens. Somebody's device in the private network can send any request. Pages of a workload and of the Internet get to the operator's browser.](./context.d2)

On level 1, its parts appear, with the boundaries of the two computers:

![Level 1. Hostile pages get into the operator's browser, which gives challenges to the passkey app and gets signatures back. Through the proxy, the browser sends the session and signatures to the web listener, and afakt sends its codes and tokens to both listeners. A device in the private network can send any request. Answers come back the same way. On the server's computer, the web listener writes sessions, passkeys, and records to the database and reads hashes from it. It also gets the key for tokens from the secret store. The number of a new passkey comes from the terminal's own command, over a Unix socket.](./sign-in.d2)

| Part | Layer | On which side of a boundary |
| --- | --- | --- |
| Web listener with the pages, `/auth/`, and `/oauth/` | L6, L4 | Reads what strangers send |
| REST API listener | L6, L4 | The same, with a token |
| Administration socket and `afakt admin` | L6 | Trusted |
| Database with users, passkeys, sessions, and sign-ins | L4 | Trusted |
| Proxy in front, and its certificate | L4 | Trusted, and outside afakt |
| Browser, passkey app, and system store for tokens | L7 | Trusted, and outside afakt |
| `go-webauthn` and `authelia.com/provider/oauth2` | L6 | Inside the server |
| Agents, and the text that they write for an approval | L3, L7 | Hostile in a workload. Outside one, they have the operator's rights |
| Audit log | L5 | Trusted |

**L1 and L2 have no part here,** because the sign-in doesn't call a model or feed one with data. A model's words only get here through L3 and L7, as a code in an agent's output or as the text of an approval.

The critical paths are the number of a new passkey, the answer to an approval, and the trade of a code for tokens. Each of them ends in a right that lasts.

## Phase 3: Who attacks

| Actor | Starts with | Wants here | Priority |
| --- | --- | --- | --- |
| [TA1](../../engineering/security/actors/hostile-guest-code.md), hostile code in a guest | Root in the guest. A page in the operator's browser through a forwarded port, a preview, or an artifact. Text in an agent's output | A sign-in, or a yes to its own request | High |
| [TA4](../../engineering/security/actors/network-reader.md), somebody on the network | A device in the private network, or a name beside the web UI's | The same, or to lock the operator out | Medium, up from Low, because there's now something to get |
| [TA6](../../engineering/security/actors/internet-stranger.md), a stranger on the internet | A page that the operator opens, or a message to them | The same. Without a way into the private network, they can only use what gets out of it | Medium |
| New: a misled agent outside a workload | The operator's account, their command, and perhaps their browser. A hostile text gave it another goal | To finish that goal, also with an approval | High |
| New: a former neighbor | The server's old name, or the web UI's name before afakt had it | Tokens that still arrive there | Low |

**The misled agent doesn't contradict A1,** which is about the account. A text from outside is what gives the agent another goal. Insiders and states with special means aren't relevant for one operator. Automated attacks are part of TA4 and TA6.

## Phase 4: Boundaries

These come on top of the [present ones](../../engineering/security/boundaries/index.md), and get their numbers with the code. The trust zones stay the same, with one more: the **private network**, which isn't trusted.

| Boundary | Protected by | Strength |
| --- | --- | --- |
| Browser to the web listener | Transport Layer Security (TLS) up to the proxy, the session's halves, the checks of each request, and a passkey for approvals | Strong |
| Page of somebody else to the browser's session | The browser's rules for origins, and the server's headers | Strong. It depends on the browser |
| Command to the REST API | TLS, and an access token | Medium. Whoever has the token is the person |
| Stranger to `/oauth/device_authorization` and the sign-in page | Sizes, and memory that doesn't grow without end | Medium. It's open on purpose |
| Proxy to the server | Loopback of a trusted computer | Strong there. Weak over a network without encryption |
| Terminal to the administration socket | The account of the server | Strong, if only the server has that account |
| Page to terminal, through the person's eyes and fingers | The [number](enrolling.md#the-number) that the person types | Medium. It depends on a person |
| Agent's text to the operator's approval | The server's own statement | Weak. It depends on a person who reads |

**The design doesn't check** the proxy or the clock of the server's computer. It also takes the passkey app's word that it asked the person.

## Phase 5: What there's to steal

| Asset | Class | Made | Kept | Travels | Ends |
| --- | --- | --- | --- | --- | --- |
| Passkey, its private half | Restricted | Passkey app | Passkey app, and its synced devices | Never to the server | The person deletes it |
| Enrollment code | Confidential | Server | Hash in memory. Also in the terminal's output and the browser's history | Terminal to browser | 10 minutes, or its first use |
| Session, two halves | Restricted | Server | Hashes in the database. In the browser, a hidden cookie and the page's storage | With each request | 12 hours without use, 7 days |
| Device code and user code | Confidential | Server | Memory. After the yes, the database | Command, and the person | 5 minutes, or its first use |
| Authorization code | Confidential | Server | Database, as a signature. Also in the browser's history | Browser to a loopback port | 1 minute, or its first use |
| Access token | Restricted | Server | Database, as a signature. System store, or the token file | With each request | 1 hour |
| Refresh token | Restricted | Server | The same | At each renewal | Its use, 30 days without one, 90 days |
| Key for the tokens' signatures | Restricted | Server | [Secret store](../../engineering/architecture/secrets/stores.md) | Never | A new key ends each sign-in |
| Key for open challenges | Confidential | Server | Memory only | Never | Restart |
| Answer to an approval | Confidential | Passkey app | Never | Browser to server | At once |

**They could show up in the wrong place by mistake.** The proxy and the server never get a code or a token in an address, so the proxy's log and the traces don't have one. No command takes one as an argument, which excludes a shell's history. A crash report of `afakt` has the program's memory, if the system writes one, and a backup of a home folder has the token file.

### Credentials that somebody could mix up

Each API says which kinds it takes. This table says what refuses the others. The tokens and names of workers and workloads are those of the draft on workload identities (RFC-0023), which can still change.

| Kind | Web UI's API | OAuth endpoints | REST API | Worker and workload API | Artifacts |
| --- | --- | --- | --- | --- | --- |
| Session of the web UI | **Takes it** | The `POST` endpoints ignore cookies, and refuse browsers | Ignores cookies: `401` | Ignores cookies: `401` | Has a cookie of its own name. At another name, the browser doesn't send this one |
| Access token | Ignores `Authorization`: no session | Only `/oauth/revoke` | **Takes it** | Another form: `401` | Ignores it |
| Refresh token | The same | **Takes it** | Its start, and the kind that the library returns: `401` | Another form: `401` | Ignores it |
| Device code | The same | **Takes it,** with the number | Its start: `401` | The same | Ignores it |
| Authorization code | The same | **Takes it,** with the command's secret | Its start: `401` | The same | Ignores it |
| Enrollment code | Only the route for enrolling, once | No field for it | `401` | The same | Ignores it |
| Answer of a passkey | Only the route of the same kind of challenge | No field for it | No field for it | No field for it | No field for it |
| Workload's token for the API | Ignores it | Unknown token | **Takes it,** but only as a workload | Its audience | Ignores it |
| Tokens of a worker or a supervisor | Ignores them | Unknown token | Their audience | **Takes each at its own API** | Ignores them |
| Worker's join token | Ignores it | Unknown token | `401` | Only the route for joining, once | Ignores it |
| Worker's certificate | The proxy ends TLS | The same | The same | As their own design says | The proxy ends TLS |
| Placeholder in a guest, `afakt_tok_` | Ignores it | Unknown token | Its start: `401` | `401` | Ignores it |

**The REST API is the one place with two kinds.** It looks at the form first: `afakt_at_` for a person, three parts with dots for a workload. It then does one kind of check. If that fails, it never tries the other.

## Phase 6: Threats

### By element

Each letter of STRIDE stands for a kind of threat. Names in the cells are those of the register below.

| Element | Spoofing | Tampering | Repudiation | Information disclosure | Denial of service | More rights |
| --- | --- | --- | --- | --- | --- | --- |
| Web listener | Stolen session, made-up headers | Neighbor's page, script in the page | Unclear records | Health and version | Requests without end | Reused approval |
| OAuth endpoints | Stranger's sign-in, borrowed callback | Late question | Unclear records | Secret in a record | Requests without end | Mixed-up tokens |
| REST API | Stolen token | None known | Unclear records | A connection that's still open after the sign-in's end | As above | Raised limits |
| Terminal and administration | Stranger's passkey, agent's own passkey | Deceiving names | None. Each has a record | Code in old output | Used-up code | Agent's own passkey |
| Database | Restored backup | A1 | A1 | Hashes only | Database down, sign-in down | A1 |
| Person and passkey app | App that doesn't ask | Agent's text | Statement in the record | Passkey's ID | Lost device | Agent as the operator |

### The register

Severity and likelihood as on the [security pages](../../engineering/security/threats/index.md), in this order: severity, likelihood, **risk**. The column `Before` rates the approved design, and `After` the one with the changes of this threat model. afakt hasn't built either one. `Accepted` is a proposal to the operator, who hasn't decided on these risks yet.

| Threat | Actors | Layers, taxonomy | Before | After | What became of it |
| --- | --- | --- | --- | --- | --- |
| [Stranger's sign-in](#strangers-sign-in) | TA1, TA4 | L7. T9, T15 | High, `Possible`, **High** | High, `Unlikely`, **Medium** | Fixed in this RFC: [the number that comes back](oauth.md#approval-from-another-device) |
| [Borrowed callback](#borrowed-callback) | TA1, TA4 | L4, L7. T9, T14 | High, `Possible`, **High** | High, `Unlikely`, **Medium** | Fixed in this RFC: [no page can open the sign-in](oauth.md#a-browser-on-the-same-computer) |
| [Refresh token taken for an access token](#refresh-token-taken-for-an-access-token) | TA4, or a thief | L6. T3, BV-11 | High, `Possible`, **High** | High, `Unlikely`, **Medium** | Fixed in this RFC: [two checks of the kind](oauth.md#checking-a-request) |
| [Passkey app that doesn't ask](#passkey-app-that-doesnt-ask) | Misled agent | L6, L7. T9, T10 | High, `Possible`, **High** | High, `Possible`, **High** | [Accepted](security.md#risks-for-the-operator-to-accept), with a try before the first release |
| [Agent as the operator](#agent-as-the-operator) | Misled agent | L3, L7. T2, T3, T6 | High, `Possible`, **High** | High, `Possible`, **High** | [Accepted](security.md#risks-for-the-operator-to-accept). Its token can't change limits or sessions, and can't approve anything |
| [Agent's own passkey](#agents-own-passkey) | Misled agent | L3, L6. T3, T13 | Critical, `Unlikely`, **High** | Critical, `Unlikely`, **High** | [Accepted](security.md#risks-for-the-operator-to-accept), as A1 says |
| [Stranger's passkey](#strangers-passkey) | TA4 | L6, L7. T9, T15 | Critical, `Unlikely`, **High** | Critical, `Unlikely`, **High** | Fixed in this RFC as far as possible: [typing the number](enrolling.md#the-number) |
| [Approval of an agent's text](#approval-of-an-agents-text) | TA1, misled agent | L5, L7. T10, T15 | High, `Possible`, **High** | High, `Possible`, **High** | The [rules](sessions.md#the-statement-on-the-page) are in this RFC. Their design is a [later step](steps.md#order) |
| [Hole in a library](#hole-in-a-library) | TA4, TA1 | L6. T11, BV-3 | Critical, `Unlikely`, **High** | Critical, `Unlikely`, **High** | In the first build: the checks of afakt's own, and a [daily scan](../../../../../rules/engineering/vulnerabilities.yaml) |
| Reused approval: an answer counts for a second action | A thief with a session, or a script | L6. T3 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | Fixed in this RFC: [each challenge has a kind](sessions.md#approvals), and a test |
| Stolen session | TA4 | L6. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | [Accepted](security.md#risks-for-the-operator-to-accept), within the [limits](limits.md) |
| Stolen token, from the store, a file, or a backup | TA4 | L6. T9, T22 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | [Later](steps.md#later): tokens that work on one device only |
| Neighbor's page ([R13](../../engineering/security/threats/web-ui-used-by-others.md)) | TA1, TA4, TA6 | L4. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | In the first build: today's checks. New: [artifacts never share the name](addresses.md#the-web-ui-and-the-rest-api) |
| Script in the web UI's own page (R13) | TA1 | L4. T9, T11 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | In the first build: today's policy for scripts |
| Made-up headers through the proxy | TA4 | L4. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | Fixed in this RFC: [the server believes none](addresses.md#headers-behind-a-proxy) |
| Reader between proxy and server | TA4 | L4. T9, T43 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | Fixed in this RFC: [loopback, or encryption](addresses.md#behind-a-private-networks-proxy) |
| Old name in other hands | Former neighbor | L4, L7. T9 | High, `Unlikely`, **Medium** | Low, `Unlikely`, **Low** | Fixed in this RFC: [sign-ins belong to a name](enrolling.md#names-of-the-server) |
| Old service worker at the name | Former neighbor | L7. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | Accepted: [take a new name](enrolling.md#names-of-the-server) |
| Restored backup | A thief whose access had ended | L4, L6. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | [Commands after a restore](enrolling.md#after-a-restore). [Later](steps.md#later): the server notices by itself |
| Lost phone, or the operator's 1Password account in other hands | A thief | L7. T9 | High, `Unlikely`, **Medium** | High, `Unlikely`, **Medium** | Accepted. [One command](enrolling.md#lost-devices-and-deleting) ends it |
| Raised limits: a stolen token gives itself more time | A thief | L6. T3 | Medium, `Possible`, **Medium** | Medium, `Unlikely`, **Low** | Fixed in this RFC: [no token can change them](limits.md) |
| Requests without end: nobody can sign in | TA4, or a broken program | L4. T4 | Low, `Likely`, **Medium** | Low, `Possible`, **Low** | Fixed in this RFC: [nothing to fill up](sessions.md#signing-in) |
| Deceiving names, of a computer or a browser ([R3](../../engineering/security/threats/misleading-terminal-output.md)) | TA1, TA4 | L7. T15 | Medium, `Possible`, **Medium** | Low, `Unlikely`, **Low** | Fixed in this RFC: [plain characters](oauth.md#approval-from-another-device), and [a fixed list](enrolling.md#the-number) |
| Connection still open after the sign-in's end | A thief | L4, L6. T3, BV-9 | Medium, `Possible`, **Medium** | Medium, `Unlikely`, **Low** | Fixed in this RFC: [it ends with it](sessions.md#the-session) |
| Secret in a log, a trace, or a record | TA4 | L5. T22 | Medium, `Possible`, **Medium** | Medium, `Unlikely`, **Low** | In the first build: [types that don't print it](security.md#audit-records), and a test |
| Hostile server, or a redirect with a token | TA6 | L7. T9, T47 | Medium, `Unlikely`, **Low** | Medium, `Unlikely`, **Low** | Fixed in this RFC: [the check of the issuer](oauth.md#endpoints), and no redirects |
| Unclear records: nobody can tell who approved | None needed | L5. T8, T44 | Low, `Possible`, **Low** | Low, `Unlikely`, **Low** | Fixed in this RFC: [the content of each record](security.md#audit-records) |
| Sign-in ended by somebody else, or by two commands at once | A thief, or nobody | L6. T4 | Low, `Possible`, **Low** | Low, `Possible`, **Low** | Accepted. The person signs in again |
| Operator locked out through the counter | A thief with a copied passkey | L6. T4 | Low, `Unlikely`, **Low** | Low, `Unlikely`, **Low** | Accepted. It takes the private key, and `create` is the way back |
| Clock that jumps back, or two servers with one database | Nobody | L4. T21 | Low, `Unlikely`, **Low** | Low, `Unlikely`, **Low** | Accepted. A second server [doesn't start](../../../../../requirements/server/one-server-per-database.yaml). An hour back gives each sign-in an hour more |
| Guessed code or token | TA4 | L6. T9 | Medium, `Unlikely`, **Low** | Medium, `Unlikely`, **Low** | Accepted, with its [numbers](limits.md#numbers) |

### Across the layers

| Pattern of the playbook | Here |
| --- | --- |
| Confused deputy (L3, L6, L7) | The operator's browser is the deputy in the borrowed callback, and the `afakt` command for a misled agent |
| Too much for the person, and too much trust in a machine (L5, L7) | A stranger's device code in an agent's output. A list of approvals that nobody reads to its end |
| Hole in a framework, then the infrastructure, then a control (L3, L4, L6) | A library that accepts a wrong answer opens the whole API |
| Hidden traces (L3, L5, L6) | Behind a proxy, each record has the same address |
| Trust that falls over like dominoes | A passkey opens sessions, and those approve sign-ins. `delete` follows the same way back |

## Attacks behind the high risks

Each list is an attack, with the design's answer below it. In some cases, that answer isn't much.

### Stranger's sign-in

1. A program in a workload, or a device in the private network, starts a device code. It calls itself `laptop`.
2. An agent's output tells the operator to open the web UI at `/device` and type `WDJB-MJHT`.
3. They do that, and say yes with their passkey.
4. In the approved design, the stranger then had everything that the API allows, for up to 90 days.
5. **Now the page shows a number,** for a terminal that the operator doesn't have in front of them. Without that number, there's no token.

A stranger can still get the operator to pass on the number as well. After the step for a browser on the same computer, the operator can turn the device code off.

### Borrowed callback

1. The operator opens a page of a workload through a forwarded port, such as `http://127.0.0.1:5173`.
2. Its script sends the browser to `/oauth/authorize`. The callback is `http://127.0.0.1:5173/callback/…`, and the challenge comes from its own secret. The server has to [accept each port](https://www.rfc-editor.org/rfc/rfc8252.html#section-7.3) of a loopback address.
3. afakt's real page opens, at the real address, and the operator says yes.
4. Now the code goes to the workload. An accomplice trades it for tokens. The command's secret doesn't help here, because it's the attacker's own.

In the approved design, one sentence said that a stranger gains nothing here. That's wrong. **Now the server only shows that page if a person or a program opened it.** For the last step, somebody also has to connect to the token endpoint. Any device in the private network can do that, and by default a workload or a stranger on the internet can't.

### Refresh token taken for an access token

1. Somebody copies a token file, or an old backup of it. The access token in it has ended.
2. They send the refresh token to the REST API, in the place of an access token.
3. The library's check says that it's valid. If the server only looks at that, the thief has the API for up to 30 days.
4. As they never renew, the refresh token doesn't come back a second time. The server then has no reason to end the sign-in.

Nobody had written this code yet. **The design now says that the server looks at the token's start and at the kind that the library returns.** A test sends each kind to each API.

### Passkey app that doesn't ask

1. The operator has their passkey in a browser extension that signs after a click.
2. An agent may use their browser, and reads a hostile page. It opens an approval, and clicks on the app's button.
3. In the answer, the app says that it checked the person. The server accepts it.

Nothing in the design can stop this, because the answer looks the same. The [security page](security.md#a-passkey-app-that-doesnt-ask) says which apps to use.

### Agent as the operator

1. The operator signs in with `afakt` on their laptop, and runs an agent there, outside a workload.
2. The agent reads a hostile issue, and runs `afakt` commands that nobody wanted. They can start workloads or delete them.
3. The server sees the operator, and so do its records.

**The way out is a workload,** where the agent has its own identity and rights. The limits, the sessions, and the approvals need more than the token.

### Agent's own passkey

1. An agent runs as the server's own account. On a person's own computer, that's any agent outside a workload.
2. It runs `afakt admin passkey create`, and opens the address in a browser of its own with a virtual passkey. The number is on that page, so it can type it.
3. From now on, it can approve its own requests.

The same account could also change the database, so a stricter command wouldn't help. **A server with an account of its own doesn't have this problem.** The audit log and the list show the passkey.

### Stranger's passkey

1. Somebody sees the address with its code, such as on a shared screen, and opens it first. Their browser makes a passkey.
2. The operator's own page says that somebody has opened the address already.
3. In the approved design, the terminal still asked its question, with the stranger's number in it. A quick `y` gave the stranger every right, until somebody saw the passkey in the list.
4. **Now the operator has to type a number that they can't see.**

A page can't show the right number and enroll for somebody else, because the server ties the number to one browser and one passkey. The exception is whoever controls the server's name or the proxy.

### Approval of an agent's text

1. An agent requests an approval, and calls it a routine update of a lock file.
2. The change does something else as well.
3. The operator has seen a long row of such requests that day, and says yes.

The server's own statement comes first, and the agent's text is a quote. Nobody can make a person read it. The design of the approvals has to keep their number low.

### Hole in a library

1. Somebody finds a way to get a wrong signature past `go-webauthn`, or a wrong code past the OAuth library.
2. They try it on each server that they can connect to.

On 2026-12-30, neither [`go-webauthn`](https://github.com/go-webauthn/webauthn/security/advisories) nor the [OAuth library](https://github.com/authelia/oauth2-provider/security/advisories) has a published advisory. That says little about a young project. Its ancestor `fosite` has [four from 2020](https://github.com/ory/fosite/security/advisories). The redirect address of a client is the subject of [one](https://github.com/ory/fosite/security/advisories/GHSA-rfq3-w54c-f9q5) and [another](https://github.com/ory/fosite/security/advisories/GHSA-grfp-q2mm-hfp6), and a [third](https://github.com/ory/fosite/security/advisories/GHSA-7mqr-2v3q-v2wm) is about revoking a token while the store fails. afakt relies on these same parts.

| afakt relies on | A mistake there gives | Checks of afakt's own |
| --- | --- | --- |
| `go-webauthn`: signature, name, address, and the flag for a verified person | A sign-in and approvals, without the passkey | Only the private network, and records |
| `go-webauthn`: the end of a challenge. It has none unless afakt turns that on | Old answers count | afakt's own time in the signed cookie |
| OAuth library: redirect address and the command's secret | A code at a stranger's address | One client with one fixed path. The approval with a passkey |
| OAuth library: one use of each code and refresh token | A thief that nobody notices | The transaction and the constraints in afakt's store |
| OAuth library: signatures of tokens | Made-up tokens | The lookup in the database, for each request |

## Phase 7: Controls

New ones, by name. Most prevent something. For each High risk there's also one that shows it afterward.

| Control | Kind | Covers | Step |
| --- | --- | --- | --- |
| Number typed in the terminal | Preventive | Stranger's passkey | Passkeys and sessions |
| Challenge with a kind, used once | Preventive | Reused approval | Passkeys and sessions, device code |
| Signed cookie for open challenges | Preventive | Requests without end | Passkeys and sessions |
| Session of two halves, bound to the name | Preventive | Stolen session, neighbor's page, old name | Passkeys and sessions |
| Closed connections at the end of a sign-in | Corrective | Open connection | Passkeys and sessions |
| `delete` that ends what a passkey opened | Corrective | Lost phone, stranger's passkey, agent's own passkey | Passkeys and sessions |
| Number that comes back to the command | Preventive | Stranger's sign-in | Device code |
| One kind of token at a time | Preventive | Mixed-up tokens | Device code |
| Used refresh token ends the sign-in | Detective, corrective | Stolen token | Device code |
| No limit through a token | Preventive | Raised limits | Device code |
| Sign-in page only without another page | Preventive | Borrowed callback | Browser on the same computer |
| Headers that only refuse | Preventive | Made-up headers | Passkeys and sessions |
| Plain names and a fixed list | Preventive | Deceiving names | Passkeys and sessions, device code |
| Records with passkey, session, and statement | Detective, deterrent | Each High risk, and unclear records | Each step |
| Lists of passkeys, sessions, and sign-ins | Detective | Agent's own passkey, stranger's sign-in | Passkeys and sessions, device code |
| Types that don't print a secret | Preventive | Secret in a log | Each step |

**An alarm is missing.** A record or a list only helps an operator who looks. The [alarm for a new passkey](steps.md#work-left-out) comes with the alarms.

New assumptions, by name:

| Assumption | If it's wrong |
| --- | --- |
| The proxy, and the way from it to the server, are the operator's | Whoever controls it has each session, token, and code |
| The passkey app checks the person each time | [A click approves](security.md#a-passkey-app-that-doesnt-ask) |
| The browser keeps its rules for origins, frames, and `Sec-Fetch-Site` | A neighbor's page can do what the session can, except for approvals |
| Only the operator controls the server's name and its certificate | A false page looks like the real one, and passkeys work there |

## Phase 8: State of the code

afakt hasn't built the sign-in, and its controls count as planned. These parts of `main` belong to it:

| Part | State |
| --- | --- |
| `Host`, `Origin`, `Sec-Fetch-Site`, and the headers of each answer, in [`web.go`](../../../../../../../internal/adapter/inbound/web/web.go) | Built. `TestEveryRequest` and `TestEveryAPIRoute` check them. The [trial](trials.md#neighbors-of-the-name) used a copy of these checks |
| A closed list of routes for the web listener | Built. It has no API route yet |
| Addresses without a sign-in only on allowed networks (`unauthenticated_binds`) | Built |
| Daily scan for known holes | In the rules. It has to include both libraries |
| Everything else in phase 7 | Not built |

The trials ran against the [libraries themselves](trials.md), at the versions that this RFC names.

## Phase 9: Risks that stay

Each of these risks is the operator's to take. The security page has them [in plain words](security.md#risks-for-the-operator-to-accept).

| Risk that stays | Level | Proposal | Look at it again |
| --- | --- | --- | --- |
| Passkey app that doesn't ask | High | Accept | Before the first release, and when 1Password changes its extension |
| Agent as the operator | High | Accept | With tokens for programs without a person |
| Agent's own passkey | High | Accept | When a server on a person's computer gets the sign-in |
| Approval of an agent's text | High | Accept until the design of approvals | With that design |
| Stranger's passkey | High | Mitigated. Its severity keeps it High | Every three months |
| Hole in a library | High | Mitigated | With each advisory, and every three months |
| Stranger's sign-in, borrowed callback, and mixed-up tokens | Medium | Mitigated | With each new client or grant |
| Stolen session or token, restored backup, old service worker, 1Password account | Medium | Accept, or later | Every six months |
| The others | Low | Accept | Once a year |

**As a whole, that fits an operator with one server in a private network.** It doesn't fit [the open internet](addresses.md#on-the-open-internet), or a second person. Either one needs this model again from phase 1.

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
