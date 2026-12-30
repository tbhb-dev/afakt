---
type: RFC Page
title: The OAuth server
description: The endpoints, clients, grants, and tokens of afakt's OAuth server, the commands that use it, what's missing without OpenID Connect, and the choice of libraries.
x-afakt-id: 01mb3yy4vwejb9y2z01akt5fdw
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, server, cli]
sidebar: {label: OAuth server, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Endpoints, grants, and tokens of the OAuth server

OAuth lets a program act for a person without ever having the person's passkey. The person approves the program in the web UI, and the program gets tokens that end.

On the server's own machine, `afakt` goes on using the Unix socket, without a sign-in.

## Addresses

The endpoints of this page are at the web UI's address, where the browser is. The REST API has [a listener and an address of its own](addresses.md), and takes only access tokens.

## Endpoints

| Path at the web UI's address | For | Standard |
| --- | --- | --- |
| `GET /.well-known/oauth-authorization-server` | The metadata | [RFC 8414](https://www.rfc-editor.org/rfc/rfc8414.html) |
| `POST /oauth/device_authorization` | The start of a device code | [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html) |
| `GET /device` | The page where a person types the code | RFC 8628 |
| `GET /oauth/authorize` | The page for a browser on the same computer | [RFC 6749](https://www.rfc-editor.org/rfc/rfc6749.html) |
| `POST /oauth/token` | Tokens, and their renewal | RFC 6749 |
| `POST /oauth/revoke` | The end of a sign-in | [RFC 7009](https://www.rfc-editor.org/rfc/rfc7009.html) |

- **The three `POST` endpoints are for programs.** They refuse each request with `Origin` or `Sec-Fetch-Site`, because a browser adds these and `afakt` doesn't. A page can then never trade a stolen code.
- **The metadata lists what the server can do today.** The step that adds a grant also adds it there.
- **Until the second step, the metadata is afakt's own form of RFC 8414.** It has no `response_types_supported`. The standard [requires that field](https://www.rfc-editor.org/rfc/rfc8414.html#section-2), and also says that one with zero elements [must stay out](https://www.rfc-editor.org/rfc/rfc8414.html#section-3.2). There's no value for it with only the device code, and an invented one would promise a grant that doesn't exist. Another program that follows the standard may refuse the document. Only the `afakt` command reads it then, and doesn't need the field. With the second step, the document follows the standard.
- **There's no endpoint to register a client,** and none to look up a token. The server checks its own.
- **The command refuses metadata of another server.** `issuer` has to be [the same address](https://www.rfc-editor.org/rfc/rfc8414.html#section-3.3) that the person typed. The command compares the two before it uses any endpoint from the document.
- **The command follows no redirect.** Go's client [sends `Authorization` on](https://pkg.go.dev/net/http#Client) to a name below the first one, and a token could end up there. Each address has to be `https`.

| Step | Fields of the metadata |
| --- | --- |
| Device code | `issuer`, `token_endpoint`, `device_authorization_endpoint`, `revocation_endpoint`, `scopes_supported`, and `protected_resources`. `grant_types_supported` has the device code and `refresh_token`, because without that field a reader assumes other grants. `token_endpoint_auth_methods_supported` and `revocation_endpoint_auth_methods_supported` have `none` |
| A browser on the same computer | Also `authorization_endpoint`, `response_types_supported` with `code`, `code_challenge_methods_supported` with `S256`, and `authorization_code` among the grants |

## Clients

**The list of clients is part of the program.** It has one entry, `afakt-cli`. The standards call that a [public client](https://www.rfc-editor.org/rfc/rfc8252.html#section-8.4), as they do for every native app, because a secret inside a program that everybody can download wouldn't be one. Its name isn't a proof either.

A later app gets an entry of its own, with its own redirect address. That address is an `https` link that belongs to the app, or a scheme in reverse-DNS form.

## Grants

| Order | Grant | For |
| --- | --- | --- |
| 1 | Device code, with refresh tokens | `afakt` over SSH, or without a browser |
| 2 | Authorization code with Proof Key for Code Exchange (PKCE), back to a loopback address | `afakt` with a browser on the same computer |
| Later | Authorization code with PKCE, back to an app's own address | Mobile and native clients |

Password, client credentials, and the implicit grant stay out. According to [current practice](https://www.rfc-editor.org/rfc/rfc9700.html), a server must not have the first and shouldn't have the last. The second is for programs that sign in for themselves, and afakt doesn't have any.

### Approval from another device

![afakt on another computer requests a sign-in, and shows a user code. The person types it into the web UI, where they're signed in. There, they see which computer asks, and say yes with a passkey. After that, the page shows a number for the terminal of the command. With this number and its device code, the command gets its tokens.](./device.d2)

```console
$ afakt auth login https://afakt.example.com
Open https://afakt.example.com/device and type this code:

  WDJB-MJHT

Then type the number that the page shows: 8306
Signed in as operator.
```

**A stranger can start this too, and talk somebody into typing the code.** [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html#section-5.4) names that attack, and [RFC 10027](https://www.rfc-editor.org/rfc/rfc10027.html) collects what helps:

- **A yes isn't enough, because a number has to come back.** After the yes, the page shows four digits, and says to type them where `afakt auth login` is running. The server gives out tokens only for the device code together with the number. Whoever sent the operator a code in a message or in an agent's output doesn't have the number. The code ends after the third wrong number. RFC 10027 calls this [verifying who started the request](https://www.rfc-editor.org/rfc/rfc10027.html#section-6.1.16).
- **Typing the code is on purpose.** A link that already contains the code would be easier, but then a stranger's link and one click would be enough.
- **On the page, the person sees which computer asks.** That's the name that it gave, marked as its own words, and its [network address](security.md#network-addresses) where the server knows it. The page says that the command can then do nearly everything that they can, and `No` is the first button. The person should go on only if they started `afakt auth login` themselves a moment ago, and say no if a workload or an agent shows the code. [Nobody signs in from a workload](security.md#who-never-gets-in-this-way).
- **A computer's name has only letters from `a` to `z`, digits, dots, and hyphens,** and at most 63 of them. The command replaces the others in its own name, and the server refuses a request with any other. Letters that look alike, or that turn the text around, then can't get into the page or a terminal.
- **Approving needs the [passkey](sessions.md#approvals),** and not only the session.
- **After 5 minutes, the code ends.**
- **An approved code gives tokens once.** On either database, the server uses up the code and creates the tokens in one transaction. If two requests come at the same moment, one gets tokens.
- **One request for tokens is enough, after the number.** That replaces the usual question every five seconds whether somebody has said yes.
- **A late question can't undo an approval.** Somebody else with the device code can still ask at any time, and the server writes down when. That write changes only the time. With the library's plain form of it, a question that started before the yes [wrote the old state back](trials.md#tokens-in-a-database).
- **Before the yes, a device code is only in memory.** Anybody can start one, and strangers shouldn't be able to write to the database. The server keeps the newest 10,000, and a new one pushes out the oldest.
- **Only a signed-in person can try codes.** After five wrong ones, the session waits. A code has eight letters out of 20, as the standard suggests.

**This number is an addition of afakt.** OAuth allows [parameters of one's own](https://www.rfc-editor.org/rfc/rfc6749.html#section-8.2) in a request for tokens, here `afakt_number`. Another program that only knows RFC 8628 can't sign in, and `afakt` is the only client.

### A browser on the same computer

This is the second step, and then the default. The command opens a port on `127.0.0.1` or `::1`, and starts the browser. The person sees which program asks and says yes with the passkey. The browser then brings the code back to the command.

- **A stolen code is useless without the command's secret.** The command sends that secret only to the token endpoint, and it never goes through the browser. That's the job of [PKCE](https://www.rfc-editor.org/rfc/rfc7636.html), here always with the method `S256`. The server refuses a request for an authorization code without PKCE, and an authorization code without its secret.
- **Only the person or a program can open the page for this, and never another page.** The browser takes the code to a port on its own computer, and that port isn't always the command's. With `afakt workload port forward`, a program in a workload answers there. Its page could send the browser to `/oauth/authorize` with its own port and its own secret, and would get the code after a yes. For that reason, the server refuses each request to that page unless `Sec-Fetch-Site` is `none`. In a [trial](trials.md#neighbors-of-the-name), Chromium and Firefox sent `same-site` or `cross-site` for each link, script, and redirect of another page.
- **The approval starts at this one address only.** The web UI's app never takes such a request from another path, from the part after `#`, or from a parameter such as `next`. Otherwise, a link to the start page would get around the check.
- **A link outside the browser still gets through,** such as one in a chat or a terminal, also if it leads to a hostile page first. The person then sees the same text as for a device code. Whoever gets that code also has to connect to the token endpoint within a minute. A workload [can't by default](security.md#who-never-gets-in-this-way).
- **The server compares the whole redirect address, except for its port,** as the [standard for native apps](https://www.rfc-editor.org/rfc/rfc8252.html#section-7.3) requires.
- **Each server has a callback path of its own,** `/callback/` with a hash of its issuer. The command keeps the full redirect address of each sign-in, with its port, and takes an answer only at [that same address](https://www.rfc-editor.org/rfc/rfc8252.html#section-8.10) and with the right `state`. A hostile server then can't get the code of another one.
- **The page goes to that address with a script.** The web UI's policy (`form-action 'self'`) would stop a form that ends up there.
- **The command has its port before the browser starts,** and the system picks a free one. Another program can't take it after that. On Windows, that needs [an option of its own](https://www.rfc-editor.org/rfc/rfc8252.html#appendix-B.3) for the port.
- **The code stays in the browser's history,** because it's in the address of the callback. By then, the command has used it. Without the command's secret, it's useless anyway.
- **`--device` picks the device code.** The command also picks it by itself in an SSH session, or when it can't find a browser.
- **A key turns the device code off,** for an operator who never needs it: `users.allow_device_code = false`. The trick with a stranger's code then doesn't exist.

## Tokens

| Token | Starts with | Lasts |
| --- | --- | --- |
| Access token | `afakt_at_` | 1 hour |
| Refresh token | `afakt_rt_` | 30 days without use, and 90 days after the sign-in at the latest. The [last access token](limits.md) ends then, too |
| Device code | `afakt_dc_` | 5 minutes |
| Authorization code | `afakt_ac_` | 1 minute |

- **Each token is random, without any content.** A signed one, such as a JSON Web Token (JWT), helps when others check it without the server. Nobody else checks them here, and the server couldn't take back a signed one before its end.
- **The prefix helps to find a leaked token,** such as with a scanner for secrets.
- **The database has only a part of each token,** its signature, which nobody can turn into the token. The key for those signatures is one of the [server's own keys](../../engineering/architecture/secrets/stores.md), beside the secrets.
- **Each renewal brings a new refresh token** and uses up the old one. If a used one comes back, two programs have it, and either could be the thief. The server then [ends the whole sign-in](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.14.2). For that, the store keeps used tokens until the sign-in ends, and returns the original grant together with the error. Without the grant, the library doesn't know what to end.
- **Commands that run at the same moment must not look like a thief.** In a [trial](trials.md#tokens-in-a-database) without the lock, each such pair ended the sign-in. Before a renewal, the command takes a lock on a file, and then reads the stored tokens again. If another command has renewed them in the meantime, it uses those and doesn't renew. Otherwise, it holds the lock until it has saved the new tokens. When the network loses the answer to a renewal, the person signs in again. The lock's file is in the folder for this computer's state, and never beside a token file that the person put on a network drive. If computers share a token file, their sign-in ends as soon as they renew at the same moment. Each computer has to sign in for itself.

### Scopes

**There's one scope, `api`:** everything that the person may do through the public API. These always need the web UI or the server's machine, whatever the token says:

- Approvals
- Passkeys, sessions, and other sign-ins of commands
- The [limits](limits.md) of sign-ins. A thief could otherwise give a stolen token ten years
- The administration API

Narrower scopes come with the first program that needs less. The records have a list of scopes from the start.

### Checking a request

1. The REST API's listener reads the token from `Authorization: Bearer`. One in an address or a cookie doesn't count, and neither does a request with two of these headers.
2. **The server tells tokens apart by their start.** With `afakt_at_`, it looks for an access token and nothing else. Workloads get [tokens of another form](threat-model.md#credentials-that-somebody-could-mix-up), and those never count as a person's. Everything else gets `401`.
3. The server looks up the token with its sign-in and its user. It does so each time, because whatever somebody ends has to stop working with the next request.
4. **The library also has to say that it's an access token.** Its function `IntrospectToken` takes a [refresh token too](trials.md#tokens-in-a-database), even if the caller asks for an access token. It only returns the kind that it found. Without that check, a refresh token would open the API for 30 days, and nobody would notice that somebody had stolen it.
5. The code behind it gets the kind `person` and the user's ID, as for a session. Each route says which kinds it takes.

A missing or ended token gets `401`. A valid one without the right gets `403`.

## Commands

| Command | Does |
| --- | --- |
| `afakt auth login ADDRESS` | Signs in, and makes this server the one that later commands use. It refuses to run [in a workload](security.md#who-never-gets-in-this-way) |
| `afakt auth status` | Shows the server, the user, where the token is, and when it ends |
| `afakt auth logout` | Ends the sign-in at the server, and deletes it here. If the server doesn't answer, it still deletes the local part and says so |

The web UI lists these sign-ins with the name of the computer and the last use, and can end each one.

### What stays on the person's computer

**The tokens go into the system's own store,** which is the Keychain, the Secret Service, or the Credential Manager. The configuration file has the server's address.

**Of these three, only the Keychain has an adapter on `main`.** The ones for the Secret Service on Linux and the Credential Manager on Windows are missing, although the page on the [secret store](../../engineering/architecture/secrets/stores.md#adapters) describes them. On those systems, each call to the system's store fails. The code for the Keychain moves to `internal/platform/osdrivers`, because the command needs it too. Until the other two exist, Linux and Windows count as machines without a store.

**On a machine without such a store, the person has to decide.** There, `afakt auth login` stops and shows the option `--token-file PATH`, for a file that only the user can read. It never picks that by itself, because every program of the same user can read such a file without a prompt.

**Later commands find that file through the configuration.** `afakt auth login` writes its full path there, as `token_file` beside the server's address. `afakt auth status` shows it, and `afakt auth logout` deletes the file and that line.

## The parts of OpenID Connect that are missing

OAuth answers what a program may do. OpenID Connect adds an answer to who the person is, for other services that want to use afakt's sign-in. No such service exists.

| Left out | Needed later for OpenID Connect |
| --- | --- |
| The ID token, a signed statement about the person | A signing key, and its rotation |
| The public list of keys, and the metadata at `/.well-known/openid-configuration` | Two more endpoints |
| The user information endpoint, with claims such as a name | A decision on what afakt says about a person |
| The scope `openid` and the value `nonce` | A page where the person agrees to share that |
| Clients with a secret | A place to register them |

**Adding it later doesn't break anything.** The user's ID is already random and lasting, so it can become the subject of an ID token. The library below has the parts for OpenID Connect, and afakt doesn't turn them on. The lasting cost would be a signing key that other services rely on.

## Libraries

**For passkeys: [`github.com/go-webauthn/webauthn`](https://github.com/go-webauthn/webauthn/tree/a4c6fc6a4399bcd1ba982c116189f1598d9d5eec) v0.18.2.** It registered and signed in with every browser of the [trial](trials.md#virtual-passkeys). `authelia` and `gitea` use it, too.

**For the OAuth server: [`authelia.com/provider/oauth2`](https://github.com/authelia/oauth2-provider/tree/a3cb5dbbcb53ed53c0bae62aa057edc9d2019542) v0.4.10.** It passed each check of a [trial without OpenID Connect](trials.md#libraries-for-the-oauth-server).

| | `authelia.com/provider/oauth2` v0.4.10 | `github.com/luikyv/go-oidc` v0.29.0 | `github.com/ory/fosite` v0.49.0 |
| --- | --- | --- | --- |
| Without OpenID Connect | Yes. afakt picks the parts | Only in part. It doesn't start without a signing key, and always serves the OpenID metadata | Not tried |
| Device code | Yes | Yes, for 5 minutes without an option to change that | No |
| A used refresh token comes back | Ends the whole sign-in | Refuses that one, and the newest one goes on working | Not tried |
| Maintained by | The project `authelia`, which uses it | A person, going by its address | The company behind it |
| Last release | 2026-12-29 | 2026-12-29 | 2024-12-12 |
| Go code without tests | About 155,000 lines | About 22,000 lines | About 16,000 lines |
| Added to a small program | 2.6 MB | 6.4 MB | Not measured |
| New modules for afakt | 4 | 1 | Not counted |

- **`go-oidc` lost on the refresh token.** [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.14.2) says that a server revokes the active one when an old one comes back. The [rule on dependencies](../../../../../rules/engineering/dependencies.yaml#dependencies-009) also wants a second maintainer, an organization, or two well-known users, and nobody has shown one of these for it. In an earlier trial as an OpenID Connect provider, it had passed all eight checks.
- **`github.com/zitadel/oidc/v3` is out.** Version 3.51.16 failed six of those eight. It accepted a redirect to a foreign host, and gave a token for a device code that had ended. Nobody has tried the present version.
- **`fosite` has no device code,** and its last release is two years old. The chosen library is a fork of it that an organization maintains, and the [rule on forks](../../../../../rules/engineering/dependencies.yaml#dependencies-011) allows that.
- **New code in afakt** would be smaller. But the mistakes in this area are in the rare cases, such as two requests at once, and a library that other projects use has met more of them.

**What speaks against the choice:** its interface can change until version 1.0, and afakt doesn't use most of its code. Only one adapter imports it, and the tests run against afakt's own endpoints. It doesn't write the metadata while there's only the device code, so afakt writes that document itself. Its repository has no security policy of its own, so the pull request that adds it has to link [a private way to report a flaw](../../../../../rules/engineering/dependencies.yaml#dependencies-015), such as the one of [`authelia`](https://github.com/authelia/authelia/blob/f60f9ca499e90db2ee6cafd5055c4a5b2083efc6/SECURITY.md).

### Checks in the library and in afakt

This comes from the code of the library's version 0.4.10. The [trial](trials.md#libraries-for-the-oauth-server) also ran the checks for PKCE, the redirect address, and the metadata.

| Rule | The library | afakt's own endpoints |
| --- | --- | --- |
| [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html): the device code ends, and works once | Yes. It also slows down a command that asks too often | Set the 5 minutes |
| RFC 8628, 5.1: wrong codes from one person | Only calls a limiter, and has none by default | Bring the limiter: five wrong codes |
| RFC 8628, 5.4: the person knows what they approve | Leaves out the link with the code by default | The page with the computer, the passkey, and the number |
| [RFC 7636](https://www.rfc-editor.org/rfc/rfc7636.html): no code without PKCE, and only `S256` | Yes for a public client, but only if afakt registers the part for PKCE. Without it, the trial got a code | Register that part, and leave the options for `plain` and for no PKCE off |
| [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html), 2.1: the exact redirect address | Yes, except for the port of a loopback address | Keep the address in the client's entry |
| RFC 9700, 4.14.2: a used refresh token ends the sign-in | Yes. With two requests at once, only if the store has transactions | A store with transactions, which returns the original grant with a used token |
| RFC 9700, 4.11.2: no redirect before the person has signed in | No | Check the session first, also before an error goes back |
| RFC 9700, 2.6, 4.2.4, and 4.16: other sites can't read an answer or show the page in a frame, and don't get its address | No | The [headers of the web UI](../../engineering/architecture/web-ui/bff.md#checks-of-each-request), on `/device` and `/oauth/authorize` too |
| A limit on started device codes | No | The newest 10,000, in memory |
| An access token at the API | Also says yes to a refresh token, and returns which kind it found | Look at the token's start and at that kind |
| The end after 90 days | Only with `RefreshTokenMaximumLifespan`, which is off by default. Without it, a sign-in in use never ends | Set it, and keep the end in the row |

In the `afakt` command, `golang.org/x/oauth2` speaks both grants. It's among afakt's modules already.

### Obligations for afakt's own parts

The library covers most of the standards. These obligations are afakt's, or need something from it:

| Obligation | Section | Who |
| --- | --- | --- |
| Show the address and the user code, also if a browser opens by itself | [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html#section-3.3), 3.3.1 | `afakt` |
| Wait between two requests, and longer after each `slow_down` or lost connection | RFC 8628, 3.5 | `afakt`. It asks once after the number, and only repeats that request after an error |
| Limit the wrong user codes | RFC 8628, 5.1 | The server |
| Say on the page that a device gets access, and which | RFC 8628, 5.4 | The server's page |
| A new random verifier for each sign-in, with `S256` | [RFC 7636](https://www.rfc-editor.org/rfc/rfc7636.html#section-4.1), 4.1 and 4.2 | `golang.org/x/oauth2`, called by `afakt` |
| Keep the challenge with the code, and compare the verifier | RFC 7636, 4.4 and 4.6 | The library, with afakt's store |
| Use the person's own browser, and never a window inside the program | [RFC 8252](https://www.rfc-editor.org/rfc/rfc8252.html#section-8.12), 8.12 | `afakt` |
| Listen on the loopback address only, and only during the sign-in | RFC 8252, 8.3 | `afakt` |
| No approval of a public client without asking the person | RFC 8252, 8.6 | The server's page |
| A callback for each server, compared as a whole | RFC 8252, 8.10 | Both |
| `issuer` is the address that the person typed | [RFC 8414](https://www.rfc-editor.org/rfc/rfc8414.html#section-3.3), 3.3 | `afakt` |
| Leave out empty fields of the metadata | RFC 8414, 3.2 | The server, which writes the document until the second step |
| Refuse a verifier for a code that had no challenge | [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html#section-4.8.2), 4.8.2 | The library |
| Never redirect with the status 307 | RFC 9700, 4.12 | The server's page, which moves on with a script |
| Take nothing from a header that a client could have sent through the proxy | RFC 9700, 4.13 | The server, which [believes no such header](addresses.md) |
| New refresh tokens at each renewal, and an end after a used one | RFC 9700, 4.14.2 | The library, with afakt's store |
| No other site can show the pages in a frame | RFC 9700, 4.16 | The server's headers |
