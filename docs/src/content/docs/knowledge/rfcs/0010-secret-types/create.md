---
type: RFC Page
title: Creating a secret
description: How a person creates a secret of any type with one command, what the API takes and returns, what the web UI needs first, and what a rotation can change.
x-afakt-id: 01mb1vj634fntsj3w05tmv3t8q
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T21:34:53Z"
x-afakt-relations: {part-of: [index.md]}
tags: [secrets, security]
sidebar: {label: Creating a secret, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Creating a secret

## The command

```text
afakt secret create TYPE NAME [OPTIONS OF THE TYPE] [--description TEXT]
                    [--expires DATE] [--skip-check] [--dry-run] [--json]
```

Each type is a command of its own, so `afakt secret create ssh-key --help` shows only its options. The program makes them from the schema:

| Field | Option | Example |
| --- | --- | --- |
| Public | One with its value | `--app-id 123456` |
| Public, a list | The same without the last `s`, once for each entry | `--host npm.example.com --host npm.example.org` |
| Secret | One with the path of a file, or `-` for standard input | `--private-key-file widgets.pem` |
| Computed | None | |
| An option of the generator | One with its value | `--algorithm RSA` |

**No option takes a secret value itself.** Other programs on the computer can see the arguments of a command, and the shell saves them in its history. `--token-file -` replaces today's `--stdin`. Only one option of a call can read standard input.

One line break at the end of a file or of standard input doesn't count, except for the two sign-in files. The command sends those unchanged.

### Sources of the values

1. **The options come first.** With every required field there, the command doesn't prompt.
2. **Without a secret field, a type with a generator uses it.** `afakt secret create ssh-key github-bot` generates a key, and `afakt secret create claude-code-oauth-token primary` runs `claude setup-token`. The command says so before it starts.
3. **Otherwise, the person gets a prompt for each missing field** in a terminal. The one for a secret field hides the input.
4. **Without a terminal, it fails** and names the missing options. A generator in the server still works then, because it doesn't need a prompt.

An option of the generator beside a secret field is an error, because the two contradict each other.

`--dry-run` doesn't start a generator. For a type whose generator would run, it only checks the name and that the secret store answers.

### Sign-ins for models

| Type | What the command runs | What it sends |
| --- | --- | --- |
| `claude-code-oauth-token` | `claude setup-token` | The token that the person pastes at the hidden prompt |
| `codex-login` | `codex login`, with a new folder as its home | The file `auth.json` from that folder |
| `agy-login` | `agy login`, with a new folder as its home | The file `antigravity-oauth-token-unified` from that folder |

**`claude setup-token` prints the token on the screen,** and afakt can't change that, because it runs the vendor's program unmodified. A sentence before the start warns about that.

Once the server has saved the secret, or if anything fails, the command deletes the folder. The person's everyday sign-in doesn't change. Today, the manual has a script for Codex that does the same by hand.

For a server on a computer without a browser, a person signs in elsewhere and passes the file or the token:

```sh
ssh -t build.example.com afakt secret create claude-code-oauth-token primary --token-file -
```

## The API

`POST /api/v1/secrets` takes a name, a type, and either `data` or `generate`:

```json
{"name": "widgets-reader", "type": "github-app", "data": {"appID": 123456, "privateKey": "-----BEGIN RSA PRIVATE KEY-----\n…"}}
```

```json
{"name": "github-bot", "type": "ssh-key", "generate": {"algorithm": "Ed25519"}}
```

- **A request has one of the two, and never both.** `generate` for a type without a generator in the server gets `GeneratorUnavailable`.
- **With `generate`, the fixed public fields go into `publicData`,** such as `use` of an `ssh-key`.
- **The answer is the record, with `publicData`.** It has the public fields of the current version. No answer has a secret field, except the one to a [`reveal`](../../engineering/architecture/secrets/access.md#reveal).
- **The server writes fixed defaults into `data` once,** at creation, so a later version of afakt doesn't change an existing secret.
- **The schema of the request leaves `data` open,** and the server checks it against the schema of the type. The limit for the size counts before the server reads the JSON.

**No route lists the types.** The command and the web UI get them from the same files when they're built, and the web UI is a part of the server. If a command is older or newer than its server, the server's check decides. The error then says which field is wrong.

Who may do this doesn't change. The routes answer on the server's Unix socket, only to its own user, until callers can sign in. An agent never gets a right on secrets.

## The web UI

The web UI can create a secret after it has a [sign-in](../../engineering/architecture/web-ui/auth.md). Its routes for secrets then need [a security review of their own](../../engineering/architecture/web-ui/bff.md#routes). It comes in two steps:

1. **Types with a generator in the server,** so `ssh-key` first. The person gives a name, and gets the public key with a button that copies it. The secret never goes through the browser.
2. **A form for the others,** made from the schema. A secret field has a hidden input that also takes a file. The page sends it once and doesn't save it. It never gets a secret field back.

For a model sign-in, the page shows the command to run, because a browser can't start a program in the person's terminal.

A page on a port that afakt forwards from a workload can share the browser's cookie for the web UI. [The cookie alone isn't enough](../../engineering/architecture/web-ui/auth.md) to create a secret for that reason.

## Rotation

`afakt secret rotate NAME` has the same options for the secret fields and the generator, but none for the public ones:

- **The fixed fields stay.** The server takes them from the current version, and refuses them in the request.
- **The computed fields follow the new value.** A new `ssh-key` has a new public key.
- **A generator works here too.** For an `ssh-key`, the command prints the new public key. [RFC-0009](../0009-credential-brokering/signing.md#the-secret-type-ssh-key) says when the new key starts to sign.

### Versions

[The rules for versions](../../engineering/architecture/secrets/rotation.md#versions) stay for every type. Each new value is a new version with the next number. One version is current, and whatever refers to a secret always gets that one. afakt deletes the old value as soon as the new one is current, so nobody can go back to it. The audit ledger records which version each grant used.

**An `ssh-key` needs one more step,** because GitHub doesn't know the new key yet:

1. `afakt secret rotate github-bot` makes version 2 and prints its public key. Version 1 is still the current one. The record's `pendingVersion` has the number and public fields of version 2.
2. The person adds the public key to the GitHub account.
3. `afakt secret activate github-bot` makes version 2 current. Instances that start afterward sign with it.

- **Version 1 stays until the last instance that signs with it ends.** With `--force`, `activate` deletes it at once, such as after a leak, and those instances can't sign anymore.
- **Another `rotate` before the third step replaces the waiting version.**
- **A type says in its provider whether a new version waits.** Only `ssh-key` does. The first version of any secret is current at once.

The command looks up the type by the name first. Whoever builds it decides how its help shows the options of each type.
