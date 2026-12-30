---
type: RFC Page
title: Limits
description: Each limit of time and number for sign-ins, codes, and tokens, with its value and what goes wrong with a higher or a lower one.
x-afakt-id: 01mb47dvvme41s77etjs4zk9qs
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T19:45:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, server]
sidebar: {label: Limits, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Limits

**Each limit of time is a [setting](../0018-module-layout/wiring.md#runtime-settings).** The operator can change it while the server runs. The first build may have them as constants, in `internal/modules/users/config.go`.

| Limit | Value | Too high | Too low |
| --- | --- | --- | --- |
| `users.session.idle`: the web UI's session without use | 12 hours | An open browser on a computer that nobody watches stays signed in | The person signs in again and again, and stops reading what they say yes to |
| `users.session.total`: the web UI's session altogether | 7 days | A stolen session works for that long | The same |
| `users.sign_in.idle`: the command's sign-in without use | 30 days | A forgotten computer keeps its access | A command that runs once a month needs a new sign-in each time |
| `users.sign_in.total`: the command's sign-in altogether | 90 days | A stolen refresh token works for that long, if the command never runs again | More device codes, and each one is a chance to trick somebody |
| `users.access_token`: an access token | 1 hour | A stolen one works longer, until somebody ends the sign-in | Each command renews first. More renewals at the same moment |
| `users.enrollment`: the code to enroll a passkey | 10 minutes | More time for somebody who finds the code | Too short to fetch a phone, and the operator starts again |
| `users.challenge.sign_in`: a request to sign in with a passkey | 5 minutes | More time to use a copied answer, if somebody can read the connection | The person's answer comes too late |
| `users.challenge.approval`: a request to approve one action | 2 minutes | The person may have forgotten what they looked at | The same |
| `users.device_code`: a device code with its user code | 5 minutes | More time to talk somebody into typing it | Too short to open the web UI on another device and sign in |
| `users.authorization_code`: a code for a browser on the same computer | 1 minute | More time for a program that reads the browser's history | A slow computer misses it |

- **The time without use can't be longer than the total.** The server refuses such a value. It also refuses zero, so a limit is never off.
- **A lower value counts at once, and a higher one only for new sign-ins.** Each row has the end that it began with. A check takes that one, or the end by the present settings if it's earlier.
- **Nobody can change these with a command's token,** or with a session alone. It takes the server's machine, or an approval with a passkey. A thief could otherwise make a stolen sign-in last for years.
- **An access token never outlasts its sign-in.** If a command renews ten minutes before the end of day 90, the new token lasts ten minutes. The library does that only [with a setting that's off by default](oauth.md#checks-in-the-library-and-in-afakt).

## Numbers

These are constants:

| Limit | Value | Why |
| --- | --- | --- |
| Open codes to enroll a passkey | 1 | A second run of the command ends the first |
| Wrong numbers for one passkey or one device code | 3 | With four digits, a guess is right in 3 of 10,000 cases |
| Wrong user codes in a session | 5, and then it waits ten minutes | [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html#section-5.1) works with the same number |
| Open device codes | 10,000. A new one pushes out the oldest | They're in memory, and anybody can start one |
| Text of a request to start a device code or a sign-in | 4 KiB | The same reason |

**These limits don't look at the sender's address.** Behind a [proxy](addresses.md#behind-a-private-networks-proxy), all requests come from one address, and one busy device would lock everybody out. The sign-in works without such a limit. It has no password to guess, and the server [doesn't store open challenges](sessions.md#signing-in).
