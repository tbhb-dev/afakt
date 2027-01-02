---
type: RFC Page
title: Types and providers
description: The schema of a secret type, its public and computed fields, the fields of every type, and the interface for providers in Go.
x-afakt-id: 01mb1vj5vdfjwvtffverc9q0ww
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T21:34:53Z"
x-afakt-relations: {part-of: [index.md]}
tags: [secrets, security]
sidebar: {label: Types and providers, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Types and providers

## The schema of a type

Each type has one file, `api/secret/v1/TYPE.json`. Its first definition describes `data`. If the server can generate the value, a second one describes the generator's options. The code generator that reads `api/` today makes the Go and TypeScript types from both.

The name of a type, such as `ssh-key`, is also the name of its file and its command, so it stays in lowercase with dashes.

`data` is flat. A field is a string, a whole number, or a list of strings. That's enough for every type below, and it lets the command and the web UI make their inputs from the schema.

This is the main part of the one for `ssh-key`:

```json
{
  "SSHKey": {
    "type": "object",
    "additionalProperties": false,
    "required": ["privateKey"],
    "properties": {
      "privateKey": {"type": "string", "maxLength": 16384},
      "publicKey": {"type": "string", "maxLength": 4096, "readOnly": true, "x-afakt-public": true},
      "use": {"type": "string", "enum": ["GitSigning"], "default": "GitSigning", "x-afakt-public": true}
    }
  },
  "SSHKeyOptions": {
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "algorithm": {"type": "string", "enum": ["Ed25519", "ECDSA", "RSA"], "default": "Ed25519"}
    }
  }
}
```

### Public fields

**A field is secret unless its schema says `"x-afakt-public": true`.** If somebody forgets the marker, afakt hides something harmless and doesn't show a secret.

- **Public fields go into the secret's record in the database.** The API, `afakt secret view`, and the web UI show them to whoever may see the record.
- **Public doesn't mean logged.** No log and no audit record gets any field of `data`.
- **The whole `data` goes into the [secret store](../../engineering/architecture/secrets/stores.md), public fields too.** The database has a copy. After a crash, the server can make that copy again from the stored item.
- **The copy changes with the version,** in the same transaction. Otherwise, a rotation could leave the old public key on the screen.

JSON Schema has `writeOnly` for a value that a server accepts and never returns. It lost, because a secret field without it would be public.

### Computed fields

**The server fills in each field with `readOnly`,** a keyword that JSON Schema already has. The public half of an `ssh-key` is one. The server computes it from the private key and refuses a request that contains it. Otherwise, a caller could show a person the public key of someone else, and the person would add that one to GitHub.

A computed field can be public only if nobody can work out the secret from it. A public key meets that. A short hash or the last characters of a token don't.

### Fixed fields

**A public field that a caller supplies can't change after creation.** That's how the list `hosts` of an `http-basic` stays the same, as [RFC-0009](../0009-credential-brokering/rules.md#secret-types) requires. If a rotation could change it, whoever rotates the secret could send the password to a server of their own. For other hosts or another App, a person creates another secret.

### Checks of the schema files

The test for the files in `api/` allows only keywords that it knows. It learns `x-afakt-public` and `readOnly`, only for files in `api/secret/`. It also refuses these:

- a type without at least one secret field
- a field with `readOnly` that isn't public, or that's in the list `required`
- a type without a provider in the server, and a provider without a file

## Fields of each type

| Type | Secret fields | Public fields | Generator |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | `token` | None | In the terminal |
| `codex-login` | `auth`, the whole file `auth.json` | None | In the terminal |
| `agy-login` | `signIn`, the whole file `antigravity-oauth-token-unified` | None | In the terminal |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | `apiKey` | None | None |
| `github-packages-token`, `github-token` | `token` | None | None |
| `github-app` | `privateKey` | `appID` | None |
| `http-basic` | `password` | `hosts`, `username` | None |
| `http-token` | `token` | `hosts` | None |
| `ssh-key` | `privateKey` | `publicKey`, computed, and `use` | In the server |

[RFC-0020](../0020-secret-providers/index.md#types-and-their-modules) later moves each vendor's types into that vendor's module, and gives image pulls an `http-basic` in place of `github-packages-token`.

- **afakt keeps the sign-in files byte for byte.** Each is one string, and afakt doesn't turn its contents into fields. The vendor's tool wrote the file and has to read it again. The server refuses a file that isn't UTF-8.
- **A `github-app` has its key as text.** JSON can hold the lines of the file that GitHub gives out, so nobody has to encode it as base64 first.
- **The account of a sign-in stays a field of the record,** beside `data`. The server reads it from the sign-in, and the rules for showing it don't change.
- **The encoded `data` has at most 32 KiB.** Today that limit is for the value.

The types for tools follow the same rules. The design of the gateway for tools defines their fields.

## The provider interface

Each type has a provider, which is still one Go package in the server. External providers can come later behind the same interface, and this RFC doesn't design them.

Today's interface takes and returns bytes, and the server's code has facts about each type in other places. An example is the list of types that the model gateway may use. Those facts move into the provider:

```go
// Provider has everything that the server knows about one type.
type Provider interface {
	// Facts names the type and says who may use its secrets, whether a new one
	// needs a check, and how long a check and a renewal may take.
	Facts() secret.Facts
	// Complete cleans the data, refuses what can't be of this type, and fills in the
	// computed fields. It also says when the secret ends. It connects to nothing.
	Complete(data secret.Data) (secret.Result, error)
}

// Checker asks the vendor whether the data works.
type Checker interface {
	Check(ctx context.Context, home string, data secret.Data) (secret.Account, error)
}

// Generator makes the secret fields in the server.
type Generator interface {
	Generate(ctx context.Context, options secret.Options) (secret.Data, error)
}

// Refresher replaces data that's about to end.
type Refresher interface {
	Refresh(ctx context.Context, home string, data secret.Data) (secret.Result, error)
}

// Placeholderer makes a text that looks like a secret of the type and isn't one.
type Placeholderer interface {
	Placeholder() string
}
```

- **The provider's facts also say which fields a user of the type gets.** The model gateway gets the token or key of a model type, and the part that pulls images gets a packages token. Each use still needs its grant, and the audit records it as today.
- **A provider has only what its type needs.** Beside `Provider`, each interface is optional. `Preparer`, which looks for a vendor's tool before a sign-in, doesn't change.
- **The server checks `data` against the schema first.** A provider gets only the fields that its type has. Then `Complete` checks what a schema can't, such as whether a key has a passphrase.
- **`secret.Data` prints as `[secret]`,** as the value does today. Only the provider and the one function that copies public fields can open it. That function reads the marker from the schema, and a provider can't change what's public.
- **An error contains a field and a rule,** such as `privateKey` and `TooLong`. It never has text from the program that checks the schema, because that can quote the value.

## Generators

A **generator** makes the value of a new secret. It isn't the part that requests a token from GitHub with the key of an App each time. In [RFC-0020](../0020-secret-providers/index.md#renewals-and-tokens), the module for GitHub makes it, for one recipient, and it doesn't create a secret.

| Where | Types | How |
| --- | --- | --- |
| In the server | `ssh-key` | The provider has `Generate`. The command, the API, and the web UI all use it |
| In the person's terminal | `claude-code-oauth-token`, `codex-login`, `agy-login` | The command runs the vendor's own sign-in and sends the result to the server as `data` |

- **A sign-in needs the person's browser and terminal.** The server may run on another computer, and has neither.
- **The answer to a creation has the public fields only,** so nobody sees a generated private key. Only `reveal` can show it later, as for any secret.
- **The one for `ssh-key` makes an Ed25519 key unless the caller asks for another.** `ECDSA` means the curve P-256, and `RSA` a key of 4,096 bits.
- **The server checks generated `data` like any other,** with the schema and `Complete`.
