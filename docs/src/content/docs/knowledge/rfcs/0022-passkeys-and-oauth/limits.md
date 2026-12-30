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
| `users.access_token`: an access token | 1 hour | With an open connection or a cached check, an old right lasts longer | Each command renews first. More renewals at the same moment |
| `users.enrollment`: the code to enroll a passkey | 10 minutes | More time for somebody who finds the code | Too short to fetch a phone, and the operator starts again |
| `users.challenge.sign_in`: a request to sign in with a passkey | 5 minutes | More open requests in memory | The person's answer comes too late |
| `users.challenge.approval`: a request to approve one action | 2 minutes | The person may have forgotten what they looked at | The same |
| `users.device_code`: a device code with its user code | 5 minutes | More time to talk somebody into typing it | Too short to open the web UI on another device and sign in |
| `users.authorization_code`: a code for a browser on the same computer | 1 minute | More time for a program that reads the browser's history | A slow computer misses it |

- **The time without use can't be longer than the total.** The server refuses such a value. It also refuses zero, so a limit is never off.
- **A lower value counts at once.** Each check takes the start and the last use from the row, and the present settings. A higher value doesn't bring back what has ended.
- **An access token never outlasts its sign-in.** After a renewal an hour before the end of day 90, or later, the new token ends with the sign-in.
- **The number of wrong user codes** stays a constant. After five, the session waits ten minutes.
