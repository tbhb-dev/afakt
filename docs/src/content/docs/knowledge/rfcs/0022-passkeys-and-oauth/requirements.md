---
type: RFC Page
title: Proposed requirements
description: The requirements that the design and its threat model need, as proposals with their conditions and tests. They become files with the code of their step.
x-afakt-id: 01mb49709re61s7t660f3sqxwm
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T20:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, server]
sidebar: {label: Requirements, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Proposed requirements

Each row becomes a file in `docs/src/requirements/`, with the code of its step. The words in bold are the fields of `x-afakt-ears`. The third column goes into `shall`, and `system` is the server in each of them. The last column goes into `x-afakt-verification`, with the method `test`.

## For the server

| File in `server/` | Condition | What the server does | Shown by |
| --- | --- | --- | --- |
| `enroll-code-once.yaml` | **If** a second browser sends the code of an enrollment | refuse it, and tell the person to cancel | One address, opened in two browsers. The second one doesn't get a challenge |
| `enroll-number-typed.yaml` | **When** a browser has made a passkey | save it only after the person has typed the number from that browser's page into the terminal | A stranger's browser enrolls first. The terminal doesn't show a number, and `y`, an empty line, and three wrong numbers save nothing |
| `enroll-only-on-the-machine.yaml` | **If** a request over the network is for the start of an enrollment | refuse it | A try at each route of each listener. Some have a session or a token |
| `passkey-exact-address.yaml` | **If** a passkey's answer has another address than the web UI's full one | refuse it | Answers from another port, a name below, and a neighbor |
| `passkey-counter-back.yaml` | **If** a passkey's counter isn't higher than before, and not zero both times | refuse the sign-in, and record it | An older copy of a passkey signs |
| `challenge-one-purpose.yaml` | **If** an answer to a challenge comes for another action, session, or kind than the server's record has | refuse it, without an approval in the records | The cases of the [trial](trials.md#one-answer-for-two-requests) |
| `challenge-no-memory.yaml` | **While** strangers request sign-ins without end | go on letting the operator sign in | A program requests a million challenges. The server's memory stays the same, and a person signs in meanwhile |
| `session-both-halves.yaml` | **If** a request has only one half of a session, or two session cookies | refuse it | Each half alone, on each route that needs a session |
| `sign-in-ends-next-request.yaml` | **When** somebody ends a session or a command's sign-in, or its time is over | refuse the next request with it, and close its open connections | A connection for events ends within a second after `delete` |
| `passkey-delete-ends-all.yaml` | **When** the operator deletes a passkey | end each session and each sign-in that somebody opened or approved with it, in the same transaction | A device code that's approved but not traded yet fails too |
| `sign-in-one-name.yaml` | **Where** the web UI has got another address | refuse the sessions and sign-ins of the old one | The server starts with another `web_origin`. An old refresh token fails |
| `device-code-number.yaml` | **If** a request for tokens has a device code without the number from the page | refuse it, and end the code after the third wrong number | A person approves a stranger's code. The stranger doesn't get a token |
| `device-code-once.yaml` | **If** two requests come with one approved device code | give tokens to one of them at most | Requests at once with one code, on both databases |
| `oauth-no-other-page.yaml` | **If** another page leads the browser to the sign-in for a command | refuse the request, without a button to approve | A link, a script, a form, and a redirect from a forwarded port, in three browsers |
| `refresh-token-reused.yaml` | **If** a used refresh token comes back | end the whole sign-in, and record why | Later, and with two requests at once, on both databases |
| `token-one-kind.yaml` | **If** an API gets another kind of credential than its own | refuse it without looking it up as its own kind | Each cell of the [table](threat-model.md#credentials-that-somebody-could-mix-up) |
| `token-cannot-extend.yaml` | **If** a request with a command's token wants to change a limit, a passkey, a session, or an approval | refuse it | Each such route gets a valid access token |
| `proxy-headers-ignored.yaml` | **If** a request has headers about its sender or its original address | answer as it would without them | The same requests as in the [trial](trials.md#made-up-headers), behind a proxy. A second round goes past it |
| `sign-in-names-plain.yaml` | **If** a computer's name has anything but letters from `a` to `z`, digits, dots, and hyphens | refuse the request | A name with a control character, one with a letter that looks like another, and one that's too long |
| `artifacts-other-name.yaml` | **If** the address for artifacts has the web UI's name, or one below it | refuse to start, and say why | Each of the two, and a name of its own |
| `no-secrets-in-records.yaml` | **While** a person or a command signs in | keep codes, tokens, cookies, and keys out of each log, trace, and record | A search for marked values after each kind of sign-in |

## For the command

Here, `system` is the command-line tool.

| File in `command-line-tool/` | Condition | What the command does | Shown by |
| --- | --- | --- | --- |
| `sign-in-right-server.yaml` | **If** the metadata has another `issuer` than the address that the person typed | stop before it uses any address from there | A server that names another one, with one more letter, or with a slash at the end |
| `sign-in-exact-callback.yaml` | **If** an answer comes on another path, on another port, or with another `state` than the sign-in has | refuse it | Sign-ins at two servers at once. One gets the other's code |
| `sign-in-no-redirect.yaml` | **If** a request gets a redirect as its answer | stop, and never send a token there | A redirect to a name below the server's |
| `renew-one-at-a-time.yaml` | **While** another command on this computer renews the sign-in | wait, and then use the new tokens | Two processes, 20 times. The sign-in goes on |
| `token-only-in-the-store.yaml` | **Where** the system has a store for secrets | keep tokens there, and never show one or take one as an argument | A search through the terminal's output, the arguments, and the files after a sign-in |
| `no-sign-in-in-a-workload.yaml` | **If** `afakt auth login` runs in a workload | refuse to start | The command in a real guest |

The requirement [`web-other-sites`](../../../../../requirements/server/web-other-sites.yaml) and the others about the web UI don't change.
