---
type: Architecture
title: Secret providers
description: The Go interface that creates, checks, and refreshes secrets, how the server runs the vendors' own tools, and what each provider does.
x-afakt-id: 01magajv3afama3k7xnp04ze2k
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:20:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:44:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Providers, order: 3}
x-afakt-paths:
  - internal/adapter/outbound/secretprovider/
  - internal/modules/secrets/internal/adapters/agylogin/
  - internal/modules/secrets/internal/adapters/claudecode/
  - internal/modules/secrets/internal/adapters/codexlogin/
  - internal/modules/secrets/internal/adapters/githubapp/
  - internal/modules/secrets/internal/adapters/githubpackages/
  - internal/modules/secrets/internal/adapters/githubtoken/
  - internal/modules/secrets/internal/adapters/sshkey/
  - internal/modules/secrets/internal/adapters/vendortool/
x-afakt-relations:
  derived-from:
    - ../../../rfcs/0010-secret-types/index.md
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/command-line-tool/hidden-sign-in.yaml
    - ../../../../../../requirements/server/cannot-save-sign-in.yaml
    - ../../../../../../requirements/server/refused-new-sign-in.yaml
    - ../../../../../../requirements/server/renew-sign-in.yaml
    - ../../../../../../requirements/server/unchecked-sign-in.yaml
    - ../../security/controls/packages-token-stays-with-github.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers

A secret provider is the Go code in `afakt server` that completes, checks, and refreshes secrets of one [type](types.md). This page is for people and agents who build a provider, or the part of the server that calls one.

## The interface

There's one Go package for each provider. On `main`, `Provider` in `internal/app/secrets` has `Complete` and `Check`, and for a type that [changes in use](rotation.md#sign-ins-that-change-in-use) a provider can add `Refresher`, as the ones for `agy` and Codex do. [RFC-0010](../../../rfcs/0010-secret-types/types.md#the-provider-interface) makes `Check` optional and adds more optional interfaces:

```go
// Every provider has these two.
type Provider interface {
	Facts() secret.Facts
	Complete(data secret.Data) (secret.Result, error)
}

// The others are optional.
type Checker interface {
	Check(ctx context.Context, home string, data secret.Data) (secret.Account, error)
}

type Generator interface {
	Generate(ctx context.Context, options secret.Options) (secret.Data, error)
}

type Refresher interface {
	Refresh(ctx context.Context, home string, data secret.Data) (secret.Result, error)
}

type Placeholderer interface {
	Placeholder() string
}
```

- **`Complete`** gets [`data`](types.md#data) that fits the schema of its type. It takes the space around what the person has, and refuses what can't be of this type. It doesn't connect to anything or run a tool. Computed fields, such as the public key of an `ssh-key`, come from it too. For Codex, it keeps every byte of the file, and `Check` decides whether afakt can use it. Nobody can skip that check. A provider never talks to a person: they sign in with the vendor's tool in their own terminal, and the command sends it as `data` through the [API](access.md#api).
- **`home`** is the [temporary folder](#vendors-tools) for the vendor's tool. The caller removes it after saving a renewed sign-in.
- **`secret.Data`** has the fields. It prints, logs, and encodes as `[secret]`. An explicit call gives out a field or the encoded data.
- **`secret.Result`** has the `data`, the account, and when the secret and its access token end. The server stores it, because a provider doesn't use the store or the database.
- **`Refresh`** has the vendor's tool replace a value that's about to end, in an empty folder. The server calls it only for an `agy` or Codex sign-in that's due. It returns an error if the tool didn't replace it.
- **An error has a code,** and never a part of `data`.
- **`Facts`** names the type, says who may use its secrets, and whether a new one needs a check.
- **`Generate`** makes the secret fields in the server, first for `ssh-key` (planned).
- **`Placeholder`** makes a text that looks like a secret of the type and isn't one. That text goes into a variable of a workload whose entry has [`generate: true`](../../../rfcs/0009-credential-brokering/rules.md#generated-placeholders). `github-token` and `github-app` get it first.
- **Each vendor's module registers the providers of its types,** as [RFC-0020](../../../rfcs/0020-secret-providers/index.md#types-and-their-modules) has it (planned). `secrets` registers those without a vendor, such as `ssh-key` and `http-basic`.

![The person signs in with the vendor's tool in their own terminal and pastes the value at a hidden prompt. From there, the command sends it to the server, which checks the name. The provider completes the data, and then checks it with the vendor's tool in an empty folder. Last, the server writes the item and the record, and answers without the value.](./sign-in.d2)

### Looking for the tool first

**A provider that needs a vendor's tool also has `Prepare`,** which says before the sign-in whether a check can work afterward. Otherwise a person could sign in for nothing. Only Claude's provider has it.

```go
type Preparer interface {
	Prepare(ctx context.Context, home string) (tool string, err error)
}
```

- **It finds the tool as `Check` does,** with the same folders, versions, and errors, such as `tool-missing`. Then it returns the absolute path of the program, so that the person runs the one that the server verified.
- **Before the call, the server checks the name, the type, and the store.** It doesn't store anything. If the provider doesn't have `Prepare`, or the request doesn't need the tool, the path is empty and the server doesn't create a folder.

### Panics, limits, and cancelling

**Each provider call runs in its own goroutines.** A panic returns `internal-error` and logs only its location. If a check reaches its time limit, the server stops the tool and ignores a late answer.

Both `Check` and `Prepare` have two minutes. `Complete` has no limit, because it waits for nothing. A person can also [end the request](failures.md#creating-and-refreshing).

For renewal, `agy` gets 45 seconds, and Codex five minutes. Codex 0.171.0 renews while it loads its configuration, and gives that 20 seconds. In a trial with a stand-in, it sent one request and ended after 20 seconds when the answer didn't come or came after 25. The server keeps a replacement that the tool wrote before it stopped. During shutdown, renewal and saving get up to two minutes, and then the program ends. Answers stay out of the database.

## Vendors' tools

`claude`, `codex`, and `agy` run as child processes of the server, which needs them for refreshes and checks too. Beside the person, a finished sign-in would have to cross the network.

1. Before the run, the server creates a folder that only its user can open, as the tool's temporary home. It's in `sign-ins`, beside the server's database, and never in the system's temporary folder. Disk encryption has to protect the bytes of a deleted file. On Linux, the proposal is a folder in memory, under `$XDG_RUNTIME_DIR` or the service's runtime folder.
2. The tool gets a short list of environment variables and inherits nothing else, such as an SSH agent. A value goes into a file and not into a variable, with [one exception](#checks).
3. Settings make the tool use files and not the keychain. For [Codex](https://learn.chatgpt.com/docs/auth), that's `cli_auth_credentials_store = "file"`. For `agy`, it's the variable `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true`. Google [documents](https://antigravity.google/docs/cli/install) only the keyring. Version 1.6.4 on Linux read and wrote the file with it.
4. **A check or a refresh may connect only to the vendor's hosts,** because the tool has the real credential. afakt doesn't enforce that yet. A local proxy for both comes later.
5. After a check, the server deletes the folder at once. After a renewal, the folder stays while the server tries to save the new value. The server deletes it once the store has that value, or when it gives up, such as at a stop or after the loss of its lock.

**`sign-ins` has to be a folder of its own,** and not a link, because the server deletes what's in it. The server follows the links above it once, at its start. If `sign-ins` is a link or a file, or the server can't make it private, the server doesn't create secrets or delete anything there, and logs a warning with the reason. If a crash left a sign-in there, another warning names `sign-ins`. A server with PostgreSQL deletes an old sign-in under the same conditions, also without a [key file](stores.md#linux-server). That's safe, because each server [locks its folder](rotation.md#one-writer-at-a-time) first.

**The output of a tool that the server runs is never in a log or on a screen.** A provider reads it from a pseudo-terminal or a pipe, because a tool can print a credential there. At output that it doesn't recognize, a [check](#checks) fails with `check-failed`. The error never quotes the output.

**Ending a tool ends everything that it started,** through its process group, or a job object on Windows. A file in the folder has the tool's process ID and start time. After a crash of the server, the next start ends a tool that's still running. Then it deletes the folder. A replacement that the server already saved stays in the store.

**Accepted version ranges.** Providers accept a range of versions rather than an exact list, because `claude` updates itself in the background. Unknown output fails closed, and `claude` confirms the token during the check.

## Each provider

| Provider | What it runs | What the person does | What it returns |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | Nothing | [Runs `claude setup-token` and pastes the token](#claude) | The token |
| `codex-login` | Nothing for a new sign-in, and [`codex mcp list --json`](#renewing-codexs-sign-in) for a refresh | Supplies a saved `auth.json` through the Unix socket | The original file, byte for byte |
| `agy-login` | Nothing for a new sign-in, and [`agy usage --json`](#renewing-agys-sign-in) for a refresh | [Runs `agy login` and pastes its file](../../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-agy), or a script sends the file through the Unix socket | The file `antigravity-oauth-token-unified`, unchanged |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | Nothing | Pastes a key at a hidden prompt | The key |
| `github-packages-token` | Nothing | Supplies a classic personal access token through the Unix socket | The token |
| `github-token` | Nothing | Supplies a personal access token of GitHub | The token |
| `ssh-key` | Nothing | [Makes a key without a passphrase and sends it](../../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-ssh-key-through-the-server) through the Unix socket | The key, unchanged |
| `github-app` | Nothing | [Sends the App's ID and the key from GitHub](../../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-the-key-of-a-github-app-through-the-server) through the Unix socket | The ID and the key, unchanged |

- **Codex:** a real sign-in worked on a computer without a browser. The person first has to allow [device codes](https://learn.chatgpt.com/docs/auth) in ChatGPT's security settings.
- **`agy`:** a real sign-in worked in a terminal on a Mac. A Linux server then used the stored files for a model request.

### Claude

**A person runs [`claude setup-token`](https://code.claude.com/docs/en/authentication) in their own terminal** and pastes the token at a hidden prompt, including over SSH. With `--stdin` (proposed), the command reads the token from standard input, without a prompt. No server opens a browser, and nothing in afakt reads the output of `claude setup-token`. The [check](#checks) of the pasted token still runs in the server.

- **Tested with a real account:** on a server without a browser, the command failed twice with a pasted code. The reason may be the test's helper, which had changed the address that the browser returns to. On a computer with a browser it worked, and the person pasted the printed token at a hidden prompt.
- **The prompt of `afakt llm profile create` removes spaces and line breaks, and the server doesn't.** A terminal wraps a long token, so a paste at the prompt often has them, and Claude then checks the result. The API can skip that check. Without the line break, a token with the word `Store` on the next line looks like a whole token, and the server would save it. For `agy`, the prompt removes only line breaks, because a space can belong to a JSON text.

### Renewing agy's sign-in

**The provider has the installed `agy` renew its own sign-in.** The server starts the tool when a workload needs a token close to expiry.

- **Which `agy`:** from 1.6.4 up to, but not including, 2.0.0, in the folders where the server looks for `claude`.
- **What runs:** `Refresh` writes the saved file unchanged to `.gemini/antigravity-cli/antigravity-oauth-token` in the temporary home, the name that `agy` 1.6.4 reads, and runs `agy usage --json`. `agy` writes a renewed sign-in to `antigravity-oauth-token-unified`. That command renews and saves a token that has less than 5 minutes left. It doesn't send a model request. The environment adds `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` and `AGY_CLI_DISABLE_AUTO_UPDATE=true`. The second one keeps the run from replacing the person's program.
- **The file decides.** Neither the exit status nor the output counts. A refresh succeeds if `antigravity-oauth-token-unified` contains a whole sign-in of at most 32 KiB with another access token and a later end. That way, a new sign-in isn't lost if `agy` then fails or hangs. afakt ends a hung `agy` 2 seconds before the limit, to leave time for reading the files.
- **Never use `agy login --status` for this.** In a test with 1.6.4, it renewed without saving. Google may accept a refresh token only once, so the next use of the saved one can fail.

### Renewing Codex's sign-in

**The provider has the installed `codex` renew its own sign-in,** when a workload needs a token close to expiry.

- **Which `codex`:** from 0.171.0 up to, but not including, 1.0.0, in the folders where the server looks for `claude`.
- **What runs:** `Refresh` writes the saved file unchanged to `.codex/auth.json` in the temporary home, with a `config.toml` that keeps the sign-in in a file and turns off the check for updates, and runs `codex mcp list --json`. Codex renews a token that has less than five minutes left.
- **The file decides.** A refresh succeeds if `auth.json`, or a file whose name starts with `.auth-`, contains a whole sign-in of at most 32 KiB with the same account ID and a later end.
- **A new sign-in that afakt can't take is its own error,** `sign-in-unusable`. Codex has written another refresh token, so it has probably spent the saved one. The server logs [`new-sign-in-probably-needed`](../../faults/sign-in-not-renewed.md#detection).
- **A new Codex sign-in needs the same account ID in its file,** `tokens.account_id`, and has to end later, but the server doesn't compare the account in the new token ([tbhb-dev/afakt#2382](https://github.com/tbhb-dev/afakt/issues/2382)). In a trial with a stand-in, Codex 0.171.0 kept the ID when the new access token named another account.

## Checks

**Before the server stores a new Claude token, it checks the value.** For a key, that's proposed. After a [refused request](rotation.md#refused-requests), it checks the stored value again.

| Type | Check | Cost |
| --- | --- | --- |
| `claude-code-oauth-token` | `claude` sends one short model request. The token is in the user settings of the temporary home | A little of the plan |
| `codex-login` | Reads the file locally, and takes it also when the access token has ended. It requires `tokens.id_token` and rejects `tokens.oauth_provenance` unless it's absent, `null`, or has an `issuer` and a `client_id` that are OpenAI's or empty | None |
| `agy-login` | None yet. The server reads the tokens and their end time from the file, which has to say `"unified": true`, and saves it only with `skipCheck`. | None |
| `anthropic-api-key` | `claude` sends one short model request. The key is in the same settings | About 0.1 cents |
| `openai-api-key` | `codex` sends one. It gets the key through `codex login --with-api-key`, on standard input | About 0.1 cents |
| `gemini-api-key` | `agy` sends one, with the key in the variable `GEMINI_API_KEY`, and `modelProvider` set to `gemini` in its settings | About 0.4 cents |
| `github-packages-token` | The provider calls [GitHub](https://docs.github.com/en/rest/users/users#get-the-authenticated-user) to check the account and scope. It asks for `tbhb-agent` with only `read:packages` and a date no more than 366 days away | None |
| `github-token` | Reads the form locally: one line with one of GitHub's prefixes for personal access tokens. It asks GitHub nothing | None |
| `ssh-key` | Reads the key locally: one Ed25519, ECDSA, or RSA key of at least 2,048 bits, in OpenSSH's format, without a passphrase | None |
| `github-app` | None yet. The key has to be one RSA private key of at least 2,048 bits with no passphrase. The server saves it only with `skipCheck`. | None |

- **The costs come from short runs with real keys,** for Gemini with Google's `gemini` command. `agy` has run only with a made-up key against a made-up model.
- **`agy` [reads a key](https://antigravity.google/docs/cli/install) only from its environment (proposed),** so other programs of the server's user can see it for those seconds.
- **The vendor's program runs as its maker built it.** afakt doesn't set its retries, time limits, or telemetry. After 2 minutes, the server ends a program that still runs, with the code `timeout` for the check.
- **Otherwise, a check fails in two ways.** Either the vendor refuses the value, `value-refused`, or the check can't finish, `check-failed`.
- A Claude token can skip its check. The server always checks a Codex sign-in and an SSH key locally, and it contacts GitHub directly to check a packages token. The owner can change that token's scopes later.

For `claude-code-oauth-token`, afakt reads one JSON object per line from `--output-format stream-json` and applies this table:

| Answer | Result |
| --- | --- |
| `is_error` is `false`, exit status `0`, positive `num_turns`, no API error status | Accepted |
| `rate_limit` with API error status `429` | Accepted (account quota reached, so Claude recognized the account) |
| `authentication_failed`, `oauth_org_not_allowed`, or `account_on_hold` with status `401` or `403` | `value-refused` |
| Those same categories without an API error status | `check-failed` (`claude` didn't use the token) |
| Anything else, missing or duplicate results, or unreadable output | `check-failed` |
