---
type: Architecture
title: Secret store
description: The interface that keeps secret values, its adapter for each system, and what happens when store and database disagree.
x-afakt-id: 01magajv3demwv5h1v96a1q3h7
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:17:14Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:17:14Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Store, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret store

The secret store keeps the values of [secrets](types.md) and of the server's own keys. By default it's the keychain of the operating system. The rest of the server uses one interface and doesn't know which store is behind it. This page is for people and agents who build the interface or an adapter.

## Interface

Its port is in `internal/domain/port`, and each adapter is a package under `internal/adapter/outbound/secretstore`.

| Method | Does |
| --- | --- |
| `Put(key, value)` | Writes a new item. Fails with `exists` if the key has one |
| `Get(key)` | Returns the value |
| `Delete(key)` | Deletes the item. Deleting a missing item succeeds |
| `List(prefix)` | Returns keys, never values |
| `Status()` | Says whether the store works right now, and what it can do |

A key has the form `afakt/DEPLOYMENT/SECRET_ID/VERSION`. With the deployment ID, two servers on one machine keep their items separate. An item also repeats its key inside the value, and the server refuses an item whose contents belong to another key.

A method to change an item is missing on purpose. The design doesn't need one, and most stores can't do it safely for two writers. Coordination happens in the database.

An adapter translates what its system says into one of these errors:

| Error | Meaning | Retry |
| --- | --- | --- |
| `not-found` | No such item | No |
| `exists` | The key already has an item | No |
| `locked` | A person has to open the store first | After that |
| `denied` | The system or a person refused access | After a person changes it |
| `unavailable` | The store can't answer now | Yes |
| `too-large` | The value is larger than the adapter allows | No |

### Capabilities

Adapters differ in ways that an interface can't hide. Each one states its differences in `Status()`, and the server acts on them at start:

| Capability | Question | What the server does |
| --- | --- | --- |
| `shared` | Can more than one server instance use it? | If not, a second instance refuses to start |
| `guards_programs` | Does it keep other programs of the same user out? | If not, `afakt config check` and the docs say so |
| `may_prompt` | Can a call open a window and wait for a person? | If so, calls run with a limit of 30 seconds, and at start instead of in a request where possible |
| `max_bytes` | How large can one value be? | Refuses a type that needs more, before a sign-in starts |

One test suite runs against every adapter. It covers each error, a value of 32 KiB, and a crash between two parts of a large value.

## Adapters

| Store | For | Shared | Keeps other programs out | Size limit |
| --- | --- | --- | --- | --- |
| [macOS Keychain](#macos) | A Mac | No | Yes, with a prompt | None documented |
| [Secret Service](#linux-desktop) | Linux with a desktop | No | No | None in the specification |
| [Credential Manager](#windows) | Windows | No | No | 2,560 bytes for each credential |
| [Encrypted files](#linux-server) | A Linux server | No | Only by file permissions | None |
| [1Password Connect](#shared-store) | More than one server instance | Yes | By token | To test |

The server picks the first four by system, and `secrets.store` in its configuration names another. It never falls back from one store to another by itself. A person who locks the keychain shouldn't find new secrets in a file.

**A new store starts empty.** afakt doesn't copy values from the old one, and after a change of `secrets.store`, the state of each secret is `missing` until a person rotates it.

### macOS

The adapter uses the `SecItem` functions and the user's login keychain. Each item has an [access control list](https://developer.apple.com/documentation/security/access-control-lists) that contains only `afakt`. When another program asks for the item, macOS asks the person.

- **The server has to run in the user's login session,** as a LaunchAgent. A daemon outside a session can only use the System keychain, as [Apple's technical note on keychains](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains) says.
- **Sign development builds too.** The list recognizes `afakt` by its code signature, and after each unsigned build macOS asks again.
- **Apple recommends the newer data protection keychain.** It has no prompts and limits access by entitlement. It needs a signed program in an app bundle with a provisioning profile, which a plain command-line program doesn't have. Once afakt installs the server in an app bundle, that keychain replaces the login keychain (proposed).
- **A locked keychain** gives `locked`. That happens after a restart until the user logs in, and in an SSH session.

### Linux desktop

The adapter speaks the [Secret Service](https://specifications.freedesktop.org/secret-service/latest-single/) protocol, which the password services of the common Linux desktops offer. The specification leaves access control to the service, and in practice every program in the session can read a collection that's open. The service can lock at any time, and its prompts appear in the desktop session.

### Windows

The adapter writes generic credentials with `CredWriteW` to the Credential Manager of the server's user.

- **A credential holds at most [2,560 bytes](https://learn.microsoft.com/en-us/windows/win32/api/wincred/ns-wincred-credentialw),** and a Codex sign-in is larger. The adapter splits a value into parts and writes a last item with their number and a checksum. Without that last item, the version doesn't exist.
- **It needs a user's logon session.** A network logon has no credential set, and the call [fails](https://learn.microsoft.com/en-us/windows/win32/api/wincred/nf-wincred-credwritew).
- **Every program of the same user can read the items.**

A file that the Data Protection API encrypts would have no size limit. It lost because it gives the same protection and adds files that afakt has to manage.

### Linux server

A server without a desktop has no keychain. There, afakt encrypts each item into a file of its own with an authenticated cipher (proposed). The item's key goes into the calculation, so nobody can swap two files unnoticed. The encryption key comes from one file:

- **With systemd:** a [credential](https://systemd.io/CREDENTIALS/) that `systemd-creds` encrypted, with the machine's security chip where there is one. systemd decrypts it into memory for the service.
- **In a container:** a file that the platform mounts.

The server creates its files so that only its user can read them, and refuses to start when others can.

systemd credentials can't be the store itself. A service can't change them while it runs, and a refresh has to write.

### Shared store

[1Password Connect](https://www.1password.dev/connect/) is a small server that gives access to chosen 1Password vaults over HTTP. It's the store for a deployment with more than one server instance, because each can call it.

- Its [API](https://www.1password.dev/connect/api-reference) doesn't describe a conditional write. That's enough here, because each version is a new item with its own number.
- It keeps [encrypted copies](https://www.1password.dev/connect/concepts) on its own disk, so a short outage of 1Password doesn't stop reads.
- Its access token opens the whole vault. Give afakt a vault of its own. The token comes from a file, because it [can't be in the store](types.md#secrets-outside-the-model).

One keychain interface for every system, with a key in the keychain and all values in encrypted files, would have avoided the size limits. It lost because the system's own protection for each item would then cover only that key.

## Store and database

| | Database | Store |
| --- | --- | --- |
| Holds | The record, the current version, leases, grants, and audit entries | Values |
| Decides | Which secrets exist, and which version counts | Nothing |
| In a backup | Yes | No |

When the two disagree:

| Found | Meaning | The server |
| --- | --- | --- |
| Record at version 7, item 8 also exists | A crash before the record changed | Changes the record to 8 |
| Record at version 8, item 7 still exists | A crash before the cleanup | Deletes item 7 |
| Record at version 7, no item | Someone deleted it, or a backup came back on another machine | Sets the state to `missing`. `rotate` repairs it |
| An item for a deleted secret | An interrupted deletion | Deletes the item |
| An item whose secret has a lease but no record | A crash during `create` | Deletes the item and the lease |
| An item with an unknown secret ID and no lease | An older database came back from a backup | Keeps it, and warns. It never deletes a value that it can't explain |
| An item of another deployment | Another server uses the same store | Ignores it |

The server runs this comparison at start and once a day, under the secret's [lease](rotation.md#one-writer-at-a-time). A `locked` or `unavailable` store never counts as a missing item.

**An older database backup is dangerous for a sign-in that changes in use.** It may say version 7 when the store has 12. The server takes the highest item, so it doesn't use a spent refresh token.

## Open questions

1. **Does afakt install the macOS server as an app bundle?** Recommendation: yes, before other people install it, because that opens the data protection keychain. Until then, the login keychain works.
2. **How large can an item in 1Password Connect be?** The documentation doesn't say. Recommendation: measure it before building the adapter, and split values as on Windows if needed.
3. **Can more than one instance share an encrypted file store?** Recommendation: no. Use 1Password Connect, or add an adapter for the platform's own secret service when a deployment needs it.
