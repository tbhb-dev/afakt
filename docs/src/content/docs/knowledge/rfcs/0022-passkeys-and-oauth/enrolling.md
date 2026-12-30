---
type: RFC Page
title: Enrolling a passkey
description: The operator's account, the path from the command on the server's machine to the stored passkey, the names of a server, lost devices, and backups.
x-afakt-id: 01mb3yy40qea0bjrdcc52z35hk
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T17:20:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [security, web-ui]
sidebar: {label: Enrolling, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Enrolling a passkey

## The account

A user is a row in the table `users`. It has an ID such as `user_01mb3z0a…`, a name, the time of its creation, and a random value of 64 bytes. WebAuthn calls that value the [user handle](https://www.w3.org/TR/webauthn-3/#user-handle). Each passkey contains it, so it's random and doesn't say who the person is.

**The first version has one user, the operator, who has every right.** The server refuses a second one. That way, nobody has to design roles before there's anybody to give them to. Passkeys, sessions, and sign-ins of the command each point to a user from the start.

**The server saves the account together with its first passkey.** If the person cancels, or the connection breaks before the yes in the terminal, it has neither.

## The path

![The command requests a code over the administration socket, and prints an address with it. The person opens the address, and the page trades the code for a challenge that only this browser can answer. 1Password or a phone makes the passkey. The server then shows a number on the page and in the terminal. Once the person says yes in the terminal, the server saves the account, the passkey, and the audit record.](./enroll.d2)

1. **`afakt` sends one long request** over the [administration socket](../0018-module-layout/wiring.md#the-administration-server). In return, it gets a code with 128 random bits, whose hash the server keeps in memory. When the command ends, the request ends, and so does the code.
2. **In the address, the code comes after `#`.** Browsers don't send that part to servers, so no log of the server or of a proxy has it. The page removes it from the address and sends it in the body of a request.
3. **Only the first browser that sends the code can use it.** The server ties it to that browser with a cookie. Any other browser reads that somebody has opened the address, and that the person should cancel in the terminal.
4. **The person makes a passkey.** 1Password and a phone both work, and so does whatever else the browser offers. After a mistake, the same browser can try again.
5. **After its checks,** the server shows a number on the page and in the terminal.
6. **A yes in the terminal confirms it.** Only now does the server save the passkey, and give the page a session.

After 10 minutes, the code ends. Only one can be open at a time, and a second run of the command ends the first one's.

### The number

It has four digits. Beside it, the terminal shows the browser with its system, and its [network address](security.md#network-addresses) where the server knows it. **If somebody else opened the address first, their page has the number and yours doesn't.** You then answer no, and the server drops that passkey.

**The yes counts only for the passkey that the number belongs to.** If the browser makes another one meanwhile, the server drops the first. The terminal then shows a new number and asks again. If the connection breaks after the yes, the server may have saved the passkey or not. Look at `afakt admin passkey list` before you run `create` again.

That matters because the code leaves traces. In a trial, a page removed the code from its address before anything else ran, and Chromium 160 and Firefox 162 [still had it in their history files](trials.md#the-code-in-the-browsers-history). A terminal that keeps its output has it too. For that reason, an old code has to be useless: it works once within 10 minutes, and only together with the terminal.

Without a terminal for that question, the command stops. An option to skip it would bring the problem back, so there isn't one.

## Who can run the command

**Only the account that the server runs as,** because nobody else can open the socket. The server also checks which user is at the other end.

| Server | Command |
| --- | --- |
| Under your own account | `afakt admin passkey create` |
| As a service with its own account | `sudo -u afakt afakt admin passkey create` |
| [In a cluster](../0004-server-on-kubernetes/index.md) | The same command through `kubectl exec -it` |

No request over the network can start an enrollment. A session of the web UI can't either, so a stolen one never turns into a passkey.

## The stored passkey

The server requests each passkey with these settings:

| Setting | Value | Reason |
| --- | --- | --- |
| User verification | Required, at enrolling and at each sign-in | A found device alone isn't enough. It also wants a fingerprint, a face, or the device's code |
| Discoverable | Required | The sign-in page doesn't ask for a name, and doesn't say which passkeys exist |
| Attestation | None | It would say which maker built the device. afakt doesn't have a rule that depends on it |
| Passkeys that the operator already has | The browser gets their IDs | The same device then doesn't enroll twice |

The table `passkeys` has the credential ID, the public key, the host name, and the counter of signatures. For the person, it also has a label, the time of the last use, and a mark for a passkey with a backup. Without `--name`, the browser and system become the label.

**The server checks the flags of the present answer.** `go-webauthn` also keeps such flags with the stored passkey, but there, one verification counts forever. The [trial](trials.md#gaps-of-the-virtual-device) had a passkey that lost its verification later, and the server refused it.

**A counter that goes backward ends the sign-in,** with an audit record. [The standard](https://www.w3.org/TR/webauthn-3/#sctn-sign-counter) takes that as a sign of a copied passkey, and leaves the answer to the server. After a false alarm, the operator deletes that passkey and creates another.

## Names of the server

A passkey belongs to one host name, the [relying party ID](https://www.w3.org/TR/webauthn-3/#relying-party-identifier). Browsers don't offer it to a page at another name.

**For a server at a real HTTPS name, it's the host in `web_origin`,** such as `afakt.example.com`. It's never the parent `example.com`, because then every other service below that name could request a sign-in with it.

- **The name has to be the lasting one.** Without an `https://` address in `web_origin`, the command stops and says so.
- **Another name means new passkeys.** The old ones stay in the table with their host name, and `list` shows that they don't work here. If the old name comes back, they work again.
- **The standard has a way to [share passkeys between names](https://www.w3.org/TR/webauthn-3/#sctn-related-origins).** afakt leaves it out, because `create` is one command.

**The server compares the full address, with its port.** That's necessary because the relying party ID [doesn't have a port](https://www.w3.org/TR/webauthn-3/#rp-id), and a page on another port of the same name can request a sign-in too. Such an answer has that page's address in it, and the server refuses it.

### Your own computer

`http://afakt.localhost` isn't in the first version. The standard allows a page [without HTTPS only at `localhost`](https://www.w3.org/TR/webauthn-3/#rp-id), and doesn't mention names below it. Here are the answers to the [open questions](../../engineering/architecture/web-ui/auth.md#approvals) so far:

| Question | Answer |
| --- | --- |
| Does a passkey work at `http://afakt.localhost`? | Yes in Chromium 160. Firefox 162 accepts the name, but its test device couldn't finish. Nobody has tried Safari |
| Does a passkey for `afakt.localhost` work at a second name such as `k3f9.afakt.localhost`? | Yes in Chromium 160, and Firefox 162 accepts it. When afakt picks another second name, the passkeys still work |
| Can it belong to `localhost`? | No. Both browsers refuse that from `afakt.localhost` |

A later step brings the sign-in there, with `afakt.localhost` as the relying party ID. It keeps the [second name](../../engineering/architecture/web-ui/auth.md#a-fixed-name-and-an-old-page), and the server accepts answers only from that full address. An old service worker at the first name could still request a passkey, but its answer would have the wrong address.

Until then, a server without an HTTPS name has no sign-in. Its web UI shows only the health and the version, as [required](../../../../../requirements/server/web-server-state.yaml).

## Lost devices and deleting

```console
$ afakt admin passkey list
ID                                  NAME              CREATED     LAST USED   BACKED UP
passkey_01mb3z0c5vexr8j2n6q4t7w9ya  1Password         2026-12-30  2026-12-30  yes
passkey_01mb3z4k2mfgh7s9d1p5x8b3ce  Chrome on Linux   2026-12-30  never       no
$ afakt admin passkey delete passkey_01mb3z4k2mfgh7s9d1p5x8b3ce
```

- **`delete` also ends what the passkey opened:** its sessions in the web UI, and each sign-in of the command that somebody approved with it. That happens in one transaction, with the audit record. A stolen phone loses its access with one command.
- **An approved device code that nobody has traded for tokens yet ends too,** and so does an authorization code. Signing in, approving, and giving out tokens each check in their own transaction that the passkey still exists. A `delete` at the same moment waits for that transaction and then ends its result, or it comes first and the check fails.
- **After losing the only device,** whoever can run commands as the server's account creates a new passkey. Recovery codes would be a second way in, so afakt doesn't have them.
- **The last passkey can go too,** after a question in the terminal. `--yes` answers it. The account stays, and `create` gives it a new passkey.
- **1Password or the phone still shows a deleted passkey.** It no longer works, and the person removes it there.

## After a restore

Restoring a backup brings the tables back as they were. Deleted passkeys then work again, and so do sessions that somebody ended. Newer passkeys are missing. The server can't notice this by itself.

**For that reason, a restore ends with two commands,** and the manual says so:

1. `afakt admin session delete --all` ends every session and every sign-in of a command.
2. `afakt admin passkey list` shows the passkeys. The operator deletes those that they had deleted before.

On a new machine with the same name, the passkeys go on working. Nobody can sign in with a stolen backup, because it has only public keys.
