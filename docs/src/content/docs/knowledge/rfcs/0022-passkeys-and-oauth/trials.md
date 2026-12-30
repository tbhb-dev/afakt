---
type: RFC Page
title: Tests and trials
description: The results of trials with virtual passkeys, the browser's history, and OAuth libraries, and the tests that follow from them.
x-afakt-id: 01mb3yy5pwfvfs6xbt4s3ejw7m
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui]
sidebar: {label: Tests and trials, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tests and trials

All trials here ran on 2026-12-30, on one Linux host.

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

Stores in memory say little about simultaneous requests, and that check has to run again with afakt's database.

## The tests

**Tests use the real command and the real pages.** Nothing in the server is only for tests, such as a password or a secret route.

| Test | Runs | Checks |
| --- | --- | --- |
| The whole path, in `test/e2e` | The built server and command, in all three browsers | `afakt admin passkey create` runs in a terminal that the test controls. In the browser, Playwright's device enrolls. The test compares the number and answers yes, and then signs out and in |
| The browser's own checks, in `test/e2e` | Chromium, with the DevTools protocol | The relying party ID is right for the page's name. A device without verification doesn't get in |
| The commands, in `test/e2e` | The same server | `afakt auth login` waits, and the test approves its code in the web UI. After `delete`, the command's next request fails. In a workload, `afakt auth login` refuses |
| Refusals, in `internal/modules/users` | Go, with `virtualwebauthn` | A wrong address, no verification, an old or used challenge, a counter that goes backward, a deleted passkey, and a yes for a number that a newer passkey replaced |
| Codes and tokens, in `internal/modules/users` | Go, against each of the two databases | Simultaneous requests with one code, a used refresh token, a passkey deleted between the approval and the tokens, each limit of time with a clock that the test sets |
| The [rules that afakt adds](oauth.md#checks-in-the-library-and-in-afakt), in `internal/modules/users` | Go, with requests to afakt's own endpoints | After five wrong codes, the session waits. Device codes over the limit fail. The server refuses a request without PKCE or with `plain`. Without a session, `/oauth/authorize` never redirects, also not with an error. Both pages have the web UI's headers, and no answer lets another site read it. The metadata has the fields of its step, and no others |
| All other tests of the web UI | One browser | Start from the saved session of the first test |

- **A test that signs in enrolls its own passkey.** If it shared a copy with another test, both would send the same counter, and the server would refuse the later one.
- **The key of a session is in `localStorage`,** which Playwright saves with the state. It doesn't save `sessionStorage`.
- **CI needs Firefox and WebKit.** The [present rules](../../../../../../../rules/playwright/README.md) bring only Chromium, and the other two need more system libraries.

**A person tries the real devices once** before the first release: 1Password, an iPhone, Android, and Safari on a Mac. No test covers those.

## Unknowns

| Unknown | Blocks |
| --- | --- |
| Safari and 1Password at `http://afakt.localhost` | The step for your own computer |
| Whether passkeys enrolled in 1Password on one computer work on the others at once | The manual's words on further devices |
| The library's behavior with SQLite and PostgreSQL, and with simultaneous requests | The device code |
| Whether launchd's port and the second name work with a sign-in | The step for your own computer |
