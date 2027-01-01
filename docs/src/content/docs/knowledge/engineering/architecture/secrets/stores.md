---
type: Architecture
title: Secret store
description: The interface that keeps secret values, its adapter for each system, and what happens when store and database disagree.
x-afakt-id: 01magajv3demwv5h1v96a1q3h7
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T01:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T01:10:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Store, order: 4}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/sign-in-too-large.yaml
    - ../../../../../../constraints/macos-keychain-login.yaml
    - ../../../../../../constraints/macos-new-keychain.yaml
    - ../../../../../../constraints/windows-credential-size.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret store

The secret store keeps the values of [secrets](types.md) and of the server's own keys. The rest of the server uses one interface, and doesn't know whether a keychain, a file, or something else is behind it. This page is for people and agents who build the interface or an adapter.

## Interface

It's `ValueStore` in `internal/app/secrets`, the adapter for the keychain is in `internal/adapter/outbound/secretstore`, and the one for the database in its folder `encrypted`. Its methods and errors:

| Method | Does |
| --- | --- |
| `Put(key, value)` | Writes a new item. Fails with `exists` if the key has one. If the write can still finish later, the caller can wait for its end |
| `Get(key)` | Returns the value |
| `Delete(key)` | Deletes the item. Deleting a missing item succeeds |
| `List(prefix)` | Returns keys, never values |
| `Status()` | Says whether the store works right now, and what it can do |

A key has the form `afakt/DEPLOYMENT/SECRET_ID/VERSION`. The deployment ID keeps two servers on one machine apart. It looks like `deployment_01kd2y8m3zf5s9q7v4x6n0t1ab`. Each new database makes its own, in the table `deployments`, and a copy of a database keeps it. An item of a keychain also repeats its key inside the value, and the server refuses an item whose contents belong to another key.

| Error | Meaning | Retry |
| --- | --- | --- |
| `not-found`, `exists` | No such item, or the key already has one | No |
| `locked` | A person has to open the store first | After that |
| `denied` | The system or a person refused access | After a person changes it |
| `unanswered` | The store didn't answer in time. The call may still finish later | After a person answers its window, if there's one |
| `unavailable` | The store can't answer now | Yes |
| `too-large` | The value is larger than the adapter allows | No |

`Status()` also has these capabilities:

- `may_prompt`: whether a call can open a window and wait for a person. If so, calls have a limit of 30 seconds, after which they fail with `unanswered`, and run at start instead of in a request where possible.
- `max_bytes`: the size of the largest value. The server refuses a type that needs more before a sign-in starts, and it doesn't start a [renewal](rotation.md#sign-ins-that-change-in-use) if the store can't take the longest item that one can make.

One test suite runs against every adapter. It covers `not-found`, `exists`, a value of the largest size, and, for a store that has them, `locked` and `too-large`.

## Adapters

| Store | For | Keeps other programs out | Size limit |
| --- | --- | --- | --- |
| [macOS Keychain](#macos) | A Mac | Yes, with a prompt | None documented |
| [Secret Service](#linux-desktop) | Linux with a desktop | No | None in the specification |
| [Credential Manager](#windows) | Windows | No | 2,560 bytes |
| [Encrypted in the database](#linux-server) | A Linux server, or any server with a key file | Only by permissions on the key file and the database | None |

Without `AFAKT_SECRET_KEY_FILE`, the server picks a store by system, and with it, the database. It never [switches](failures.md#rules) by itself. Nor does it copy values from one store to another, so after a change of store you save your secrets again.

One key in the keychain and all values in encrypted files would have no size limits. It lost because the system would then protect only that key, and not each item.

### macOS

The adapter uses the `SecItem` functions and the user's login keychain. Each item has an [access control list](https://developer.apple.com/documentation/security/access-control-lists) that contains only `afakt-server`. When another program asks for the item, macOS asks the person.

- **The server has to run in the user's login session,** as a LaunchAgent. A daemon outside a session can only use a keychain in a file, which is the System keychain by default. See [Apple's technical note on keychains](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains).
- **Sign development builds too.** Otherwise macOS asks again after each build.
- **Apple's newer keychain lost (proposed).** The one with data protection has no prompts, but it needs an app bundle with a provisioning profile.
- **Planned Mac app.** The [helper trial](../../../rfcs/0032-apple-clients/findings.md) left two checks open. From the login job, verify that the server can find the installed [sign-in tools](providers.md) and reach the login keychain with the operator's consent. If the store returns `locked`, ask the operator to open the keychain and retry.
- **A locked keychain** gives `locked`. Logging in opens the keychain and starts the server, so that happens only when a person or a setting locks it later. Tests lock a keychain of their own, but none covers the time before a login.

### Linux desktop

The adapter speaks the [Secret Service](https://specifications.freedesktop.org/secret-service/latest-single/) protocol of the common Linux desktops. Every program in the session can read a collection that's open, and the service can lock at any time.

### Windows

The adapter writes generic credentials to the Credential Manager of the server's user. It calls `CredWriteW` and its neighbors in `advapi32.dll` itself, through [`golang.org/x/sys/windows`](https://pkg.go.dev/golang.org/x/sys/windows).

- **A credential holds at most [2,560 bytes](https://learn.microsoft.com/en-us/windows/win32/api/wincred/ns-wincred-credentialw).** A Codex sign-in is larger, so on Windows without a key file the server answers `secret-too-large` when it's asked whether it can save one, before anybody gives it the sign-in. An API key fits. The server also renews no sign-in there, because a renewal needs room for 192 KiB.
- **The limit counts the value alone.** An item repeats its key in front of the value, so a value near the limit doesn't fit in the credential's blob. The start of such an item goes into an attribute of the same credential.
- **An item's target name is its key,** and its user name is `afakt`. The list reads only names that start with `afakt`, and keeps those with that user name.
- **Windows has no call that only creates a credential.** The driver looks for the item first, under a lock of its process.
- **It needs a user's logon session.** With a network logon, the call [fails](https://learn.microsoft.com/en-us/windows/win32/api/wincred/nf-wincred-credwritew), and the server says that it has [no store](../../faults/windows-logon-without-credentials.md).
- **Files that the Data Protection API encrypts** have no size limit. They lost because they protect no better, and afakt would have to manage them.

### Linux server

A server without a desktop has no keychain. There, it keeps each value in its own database, in the table `secret_values`, encrypted with AES-256 in Galois/Counter Mode (GCM). `AFAKT_SECRET_KEY_FILE` names the file with the key: 32 random bytes in base64, as `openssl rand -base64 32` prints them.

- **A value opens only in its own row.** The cipher also covers the item's key, so nobody can swap two rows unnoticed.
- **Each row says which key encrypted it,** with the start of a hash of that key. A value that another key encrypted gives `denied`. afakt can't replace a key yet.
- **The server only reads the file.** It doesn't start if the file is missing or doesn't have such a key. It doesn't check yet who else can read the file, so make it readable only for the server's user.
- **Before a sign-in, the server tries a write in the database,** and rolls it back. If the database refuses it, the server says so, and the person doesn't sign in for nothing.
- **Only the server's database user needs the table.** As for the other tables, don't give another user rights on it. Encryption doesn't stop a user with write access from deleting a value.

The key gets to the server in one of two ways:

- **With systemd:** a [credential](https://systemd.io/CREDENTIALS/) that `systemd-creds` encrypted, with the machine's security chip where there is one. systemd decrypts it into memory for the service. Make it with `openssl rand -base64 32 | systemd-creds encrypt --name=secret-key - secret-key.cred`. The unit then has `LoadCredentialEncrypted=secret-key:PATH`, with the path of that file, and `Environment=AFAKT_SECRET_KEY_FILE=%d/secret-key`. For a user service, add [`--user`](https://www.freedesktop.org/software/systemd/man/latest/systemd-creds.html) to the command, which needs systemd 256 or later.
- **In a container:** a file that the platform mounts, with `AFAKT_SECRET_KEY_FILE` set to its path. A Kubernetes Secret has the mode 0644 by default, so set `defaultMode: 0440`.

systemd credentials can't be the store itself, because a service can't change them while it runs.

The key and the database need some care:

- **A backup of the database has the encrypted values.** Whoever has the key and the data has every secret, so the key doesn't belong in the same backup. Without the key, nobody can open the values.
- **Each server has a key of its own.** If somebody copies production's database to a test server, its values don't open there. Otherwise, both would renew the same sign-in.
- **After a restore, a sign-in can be older** than the last one that the provider accepted. Then a person signs in again.
- **Older backups still have a deleted secret,** so revoke it at the provider too.

## Store and database

The database is the record of which secrets exist, and which version counts. At start, the server compares it with the store. An answer of `locked`, `unanswered`, or `unavailable` never means that an item is missing. When the two disagree:

| Found | Meaning | The server |
| --- | --- | --- |
| Record at version 8, item 7 still exists | A [crash](rotation.md#after-a-crash) before the cleanup | Keeps item 7 until the next renewal, which deletes it |
| Record at version 7, no item | Someone deleted it, or a backup came back on another machine | Notices it when something needs the value. A model request gets `secret-missing`, and a pull of a private image gets `image-token-missing`. At start, it sets the state to `missing` (proposed) |
| An item from before a secret had [`data`](types.md#data) | An update of afakt | Counts it as missing when something needs it, and sets the state to `missing`. The item stays, and a person signs in again |
| An item for a deleted secret | An interrupted deletion | Deletes the item (proposed) |
| An item with an unknown secret ID, and an entry for its creation in the audit log | An interrupted [creation](access.md#creating-a-secret) | Deletes the item |
| An item with an unknown secret ID and no such entry | An older backup of the database came back | Keeps it, and warns. It never deletes a value that it can't explain |
| An item of another deployment | Another server uses the same store, or someone started with a new database | Ignores it |

**A backup of the database has no values from a keychain.** After a restore on a new machine, every such secret is `missing`, and a person rotates each one. If two servers had a copy of one Codex sign-in, the first refresh would end it for the other.

**A new database has a new deployment ID.** Before you make one, delete the secrets. Otherwise their values stay in a keychain, in items whose names start with `afakt/` and the old ID.
