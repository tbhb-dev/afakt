---
type: RFC Page
title: Tests and trials
description: The results of trials with virtual passkeys, browsers, OAuth libraries, and attacks on the design, and the tests that follow from them.
x-afakt-id: 01mb3yy5pwfvfs6xbt4s3ejw7m
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui]
sidebar: {label: Tests and trials, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tests and trials

All trials here ran on 2026-12-30, on Linux. The ones for the [threat model](threat-model.md) start with [one answer for two requests](#one-answer-for-two-requests). They used made-up keys and only loopback addresses, and names such as `web.tail1234.ts.net` led there too.

## Virtual passkeys

**Playwright has a virtual passkey device that works in all three browsers.** A context has it as `browserContext.credentials`, with `install`, `create`, `get`, and `delete`. It came with [version 1.61](https://github.com/microsoft/playwright/blob/3c14ce782706e0a5c474a7034e5eafbd4fe0b7a4/docs/src/release-notes-js.md), and this repository uses 1.66.0.

The trial had a small server in Go with `go-webauthn` v0.18.2, which checked each signature, and one page:

| Check | Chromium 160 | Firefox 162 | WebKit 27.2 |
| --- | --- | --- | --- |
| Enroll and sign in through the page, with HTTPS and at `http://localhost` | Yes | Yes | Yes |
| A second test starts from the saved state, and has the session without a passkey | Yes | Yes | Yes |
| It signs in again with the passkey from that state, saved with `storageState({credentials: true})` | Yes | Yes | Yes |
| The same passkey again, from an older copy | The server refused it, because its counter went back | The same | The same |

An earlier trial found that virtual passkeys work only in Chromium. It used the DevTools protocol, which Playwright still offers only there.

### Gaps of the virtual device

Playwright's device is a script that replaces `navigator.credentials`. **The browser's own checks never run.** They do with the DevTools protocol, which puts its device below the browser:

| Case | Playwright's device, in all three browsers | DevTools protocol, in Chromium |
| --- | --- | --- |
| A relying party ID that isn't the page's, `example.com` | Enrolled and signed in | `SecurityError` |
| A page without HTTPS | Enrolled | `navigator.credentials` doesn't exist |
| A device that can't verify the user | No way to try it. The device always says that it verified the user | The browser refused, and when the page didn't ask for it, the server did |

A server with a wrong relying party ID would pass every test with Playwright's device, and fail for every person.

WebKit has another gap. Playwright's build for Linux doesn't know passkeys at all, and a test with it doesn't cover Safari.

### Without a browser

[`github.com/descope/virtualwebauthn`](https://github.com/descope/virtualwebauthn/tree/d430682e0c06d6fe09d6082f32f1cd0232504584) v1.0.5 enrolled and signed in against the same server from a Go test. With an option, it leaves out the verification of the user or claims a wrong address. The server refused both.

### The code in the browser's history

A page removed the part after `#` from its address in its first script. Afterward, the profile's files still had it: `History` and the saved tabs in Chromium 160, and `places.sqlite` in Firefox 162. For that reason, the design makes [an old code useless](enrolling.md#the-number).

## Libraries for the OAuth server

Both ran with one public client and the scope `api`, without `openid`, and with their own stores in memory. The client was `golang.org/x/oauth2` v0.38.0.

| Check | `authelia.com/provider/oauth2` v0.4.10 | `github.com/luikyv/go-oidc` v0.29.0 |
| --- | --- | --- |
| Device code to tokens, without an ID token | Yes | Yes |
| Renewal brings a new refresh token, and the old one fails | Yes | Yes |
| After that, the newest one still works | No, the sign-in has ended | **Yes** |
| 40 requests at once with one device code | One got tokens | One got tokens |
| A loopback address with another port | Accepted | Accepted |
| Another host, or another path | Refused | Refused |
| A wrong secret for Proof Key for Code Exchange (PKCE) | Refused | Refused |
| A device code after its end | Refused by both the page and the token endpoint | Not tried, because the library doesn't have an option for less than 5 minutes |
| A request for an authorization code without PKCE, or with `plain` | Refused with the library's part for PKCE. Without that part, a request without PKCE got a code | Not tried |
| Metadata of RFC 8414 | Yes with the authorization code. With only the device code, it returns an error, because `response_types_supported` is empty | Yes, and the OpenID metadata too |

The checks of a request without PKCE and of the metadata called the first library directly, without a client.

Stores in memory say little about simultaneous requests. The [next trial of this library](#tokens-in-a-database) used databases.

## One answer for two requests

A server in Go with `go-webauthn` v0.18.2 got answers from `virtualwebauthn` v1.0.5. It ran once with only the library's checks, and once with [afakt's own](sessions.md#approvals):

| Answer | The library alone | With afakt's checks |
| --- | --- | --- |
| For one action, sent with a second one | **Accepted** | Refused |
| The same answer again | **Accepted** | Refused |
| To a sign-in, sent as an approval | **Accepted** | Refused |
| Requested in one session, sent in another | **Accepted** | Refused |
| With a counter that went back | **Accepted,** with a mark in the result | Refused |
| With the counter at zero, twice | Accepted | Accepted |
| From another port, another name, a name below the web UI's, or without HTTPS | Refused | Refused |

After a copy of the passkey had signed with the highest counter, the server refused the operator's own one. Whoever can do that has the private key.

## Tokens in a database

`authelia.com/provider/oauth2` v0.4.10 ran with a store of about 250 lines. It used SQLite once and PostgreSQL once. Both gave the same results, except in the second row. The rows about processes, day 90, and kinds of tokens ran with SQLite alone:

| Case | Result |
| --- | --- |
| Renewal by two requests at once, with one refresh token, 50 times | One got new tokens, and each time the sign-in had ended afterward |
| The same, with a store without transactions | One got new tokens. But the sign-in **went on** in 19 of 50 cases with SQLite, and in 45 of 50 with PostgreSQL |
| A used refresh token comes back later | Refused, and the newest tokens stopped working |
| The same, and the store returns the error without the original grant | Status 500, and the newest tokens **went on working** |
| Renewal by two processes from one file, with a lock on it, 20 times | One renewed, and the other took its new token. The sign-in went on each time |
| The same without the lock | One failed, and the sign-in had ended each time |
| One approved device code, with eight requests at once, 30 times | One got tokens. The others counted as a replay, and ended them again |
| A question that started before the yes writes its time after it, as a whole row | The server had **lost** the yes |
| The same, but it writes only the time | The yes stayed |
| A renewal ten minutes before day 90 | An access token for an hour that **worked after day 90.** With `RefreshTokenMaximumLifespan`, it lasted ten minutes |
| A refresh token in `IntrospectToken`, with `access_token` as the kind to check | **Accepted.** The result says `refresh_token`. With `afakt_at_` in the place of its own start, refused |
| An access token at the token endpoint | Refused |

## Made-up headers

A small server had a copy of the checks in [`web.go`](../../../../../../../internal/adapter/inbound/web/web.go), and a session of two halves. A proxy stood in front, made with Go's `httputil.ReverseProxy`. It ended the encryption, and passed on the client's headers. Each request went through the proxy, and also past it to the server's own port:

| Request | Answer on both ways |
| --- | --- |
| Another `Host`, or the address of the listener | 403 |
| Another `Host`, and the right one in `X-Forwarded-Host` and `Forwarded` | 403 |
| Another address in the request's first line | 403 |
| Two `Host` headers | 400, from Go itself |
| The right `Origin` and `Sec-Fetch-Site`, made up, without a session | 403 |
| The same with `X-Forwarded-For: 127.0.0.1`, `X-Real-IP`, and `Tailscale-User-Login` | 403, although the made-up address and name got to the server |
| Two `Sec-Fetch-Site`, or two session cookies | 403 |
| The cookie without the key, or the key without the cookie | 403 |
| Both halves, as a thief would send them | 200 |

For the server, each request through the proxy came from `127.0.0.1`.

**Go's server refuses a header with an escape character.** But it accepts the control character `CSI`, which some terminals read as the start of a command. It also accepts a character that turns the text around.

**Requests without end:** 100,000 open challenges take 45 MB. Over 64 connections, a program started about 19,000 a second. If the server only kept the newest 100,000, it would drop the operator's own one after 5 seconds. That's the reason for [challenges that the server doesn't store](sessions.md#signing-in).

## Neighbors of the name

In Chromium 160 and Firefox 162, the test signed in to the web UI, and then opened a page at another address. It did this for two names of the web UI. One was `web.tail1234.ts.net`, whose parent is below a public suffix, as with a private network's service. At `afakt.example.com`, the parent is an ordinary domain. Everything came out the same:

| Page at | Counts as | Cookie sent with its `fetch` or form | Cookie sent with a link |
| --- | --- | --- | --- |
| Another name below the same parent | `same-site` | **Yes** | Yes |
| A name below the web UI's | `same-site` | **Yes** | Yes |
| Another port of the web UI's name | `same-site` | **Yes** | Yes |
| The same name in another private network | `cross-site` | No | Yes |
| A forwarded port, `http://127.0.0.1:PORT` | `cross-site` | No | Yes |

- **The checks refused each `fetch` and each form,** also those with the cookie. The pages never got to read an answer.
- **The web UI didn't show up in a frame,** and a page that opened the web UI in a window lost its handle to it.
- **Planted cookies:** the browsers refused `__Host-afakt-session` with a `Domain`. Before the sign-in, a page on another port of the same name could plant one without a `Domain`, and the sign-in replaced it. After the sign-in, pages couldn't change the cookie anymore.
- **On the way to `/oauth/authorize`,** a link or a script of another page gave `same-site` or `cross-site`, and so did its redirect. An address that a person types gave `none`. That stays so if the address leads to another page first, which then redirects, as [the standard](https://www.w3.org/TR/fetch-metadata/#sec-fetch-site-header) suggests.

**Passkeys,** in Chromium with a virtual device below the browser. The device had a passkey for the name that the page requested:

| Page at | Requests the web UI's name | Requests its parent domain |
| --- | --- | --- |
| Another name below the same parent | `SecurityError` | Signed, with the page's own address |
| The same name in another private network | `SecurityError` | `SecurityError` |
| A name below the web UI's, or another port of its name | **Signed,** with the page's own address | Signed, with the page's own address |

The library refuses each of these addresses, as the first table shows.

**WebKit didn't run here.** It ended while it opened its first page, and the reason isn't clear. An [earlier test](../../../../../constraints/cookies-shared-by-ports.yaml) on macOS had the same result for cookies on another port.

## The tests

**Tests use the real command and the real pages.** Nothing in the server is only for tests, such as a password or a secret route.

| Test | Runs | Checks |
| --- | --- | --- |
| The whole path, in `test/e2e` | The built server and command, in all three browsers | `afakt admin passkey create` runs in a terminal that the test controls. In the browser, Playwright's device enrolls. The test reads the number from the page and types it, and then signs out and in |
| The browser's own checks, in `test/e2e` | Chromium, with the DevTools protocol | The relying party ID is right for the page's name. A device without verification doesn't get in |
| The commands, in `test/e2e` | The same server | `afakt auth login` waits, and the test approves its code in the web UI and types the number from there. Without the number, and after three wrong ones, there's no token. After `delete`, the command's next request fails. In a workload, `afakt auth login` refuses |
| Refusals, in `internal/modules/users` | Go, with `virtualwebauthn` | A wrong address, no verification, an old or used challenge, a counter that goes backward, a deleted passkey, and a number that a newer passkey replaced. An answer that doesn't fit the action, the session, or the kind of its challenge |
| Codes and tokens, in `internal/modules/users` | Go, against each of the two databases | Simultaneous requests with one code, a used refresh token, a passkey deleted between the approval and the tokens, each limit of time with a clock that the test sets. A late question after a yes, and a store that fails in the middle |
| Each [kind of credential](threat-model.md#credentials-that-somebody-could-mix-up) at each API, in `test/e2e` | The built server | One request for each cell of that table. Only the cells with a yes get in |
| Other pages, in `test/e2e` | Chromium, Firefox, and WebKit | The [trial with neighbors](#neighbors-of-the-name), against the built server. `/oauth/authorize` refuses each page |
| Secrets in records, in `test/e2e` | The built server and command | After every kind of sign-in with marked values, the test finds none of them in logs, traces, and records |
| Long connections, in `test/e2e` | The built server | After `delete`, a connection for events and one for a terminal end at once |
| The [rules that afakt adds](oauth.md#checks-in-the-library-and-in-afakt), in `internal/modules/users` | Go, with requests to afakt's own endpoints | After five wrong codes, the session waits. With 10,001 device codes, the oldest one no longer works. The server refuses a request without PKCE or with `plain`. The `POST` endpoints refuse a request with `Origin`. Without a session, `/oauth/authorize` never redirects, also not with an error. Both pages have the web UI's headers, and no answer lets another site read it. The metadata has the fields of its step, and no others |
| All other tests of the web UI | One browser | Start from the saved session of the first test |

- **A test that signs in enrolls its own passkey.** If it shared a copy with another test, both would send the same counter, and the server would refuse the later one.
- **The key of a session is in `localStorage`,** which Playwright saves with the state. It doesn't save `sessionStorage`.
- **CI needs Firefox and WebKit.** The [present rules](../../../../../../../rules/playwright/README.md) bring only Chromium, and the other two need more system libraries.

**A person tries the real devices once** before the first release: 1Password, an iPhone, Android, and Safari on a Mac. No test covers those. They also find out which passkey app [signs without a check of the person](security.md#a-passkey-app-that-doesnt-ask). For 1Password's extension, that's once with its desktop app and once without.

## Unknowns

| Unknown | Blocks |
| --- | --- |
| Safari and 1Password at `http://afakt.localhost` | The step for your own computer |
| Whether passkeys enrolled in 1Password on one computer work on the others at once | The manual's words on further devices |
| The value of `Sec-Fetch-Site` when `afakt` opens the browser, on macOS, Linux, and Windows, and in Safari. The standard suggests `none` | A browser on the same computer |
| Whether 1Password's extension still signs without asking | Nothing. It decides what the manual says |
| Whether launchd's port and the second name work with a sign-in | The step for your own computer |
