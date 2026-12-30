---
type: CLI Reference
title: afakt-llm-profile-create(1)
sidebar:
  label: afakt llm profile create
  order: 1.6
description: Create an LLM profile from a saved secret or a new sign-in.
tags: [afakt, cli, secrets]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T00:22:11Z"
x-afakt-paths:
  - internal/cmd/afakt/llm/profile/create/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-llm-profile-create(1)

## Name

afakt-llm-profile-create - create an LLM profile from a saved secret or a new sign-in

## Synopsis

```text
afakt llm profile create LLM-PROVIDER NAME [--secret SECRET]
```

## Description

Creates an [LLM profile](afakt-llm-profile.1.md#description) from a secret that the server already has. The server then loads that secret once, because a locked keychain or a refused permission would otherwise only show up when an agent needs the profile. When the profile works, `Profile claude-code:primary is ready.` goes to standard output.

macOS can ask for your permission to use the secret. Choose **Always Allow**, or it asks again later. After a second without an answer, a reminder appears on standard error, and the command keeps waiting.

The command needs a running [`afakt server`](afakt-server-start.1.md) on the same computer. It finds the server through the `socket` key in [the `[server]` table](afakt.toml.5.md#the-server-table), which has a default on a Mac. Saving a secret works only on a Mac so far.

### Sign in to Claude

If the server has no usable secret for `claude-code` and you leave out `--secret`, the command asks you to sign in to Claude:

1. It asks the server whether it can check and save a token. If it can't, you learn that before you sign in.
2. Run `claude setup-token` in another terminal, or on another computer with a browser. Copy the token that it shows at the end.
3. Paste the token at the hidden prompt. Press Enter afterward, or Ctrl+D if Enter does nothing. The prompt takes up to 32 KiB, and it drops spaces and line breaks.
4. The server checks the token with one short request to Claude, which can take 2 minutes. Then it saves the token in your keychain as `claude-code-NAME`, and the command creates the profile.

From the prompt until the command ends, the terminal shows nothing that you type or paste, and the command drops it. Ctrl+C still ends the command, and Ctrl+Z does nothing. Once the command has ended, don't paste the token into that terminal, because your shell would show it.

**The token stays in your clipboard and in the window where `claude` showed it.** Copy something else, and close that window. If a token shows up anywhere else on a screen, or in your shell's history, revoke it at [claude.ai/settings/claude-code](https://claude.ai/settings/claude-code) and make a new one.

The prompt needs a terminal for standard input and standard error. The command never shows it with `AI_AGENT`, `CLAUDECODE`, `CODEX_THREAD_ID`, or `CI` in its environment, or when `AFAKT_OUTPUT` is `plain` or `json`.

### Sign in to agy

Without `--secret`, each new `agy` profile asks for a new sign-in, even if the server already has one. Only afakt uses it.

1. In another terminal, on a computer with a browser and `agy`, run the line below. It signs in from a temporary home folder, so your own `agy` keeps its sign-in. Then it prints the file that `agy` saved there:

   ```sh
   sh -c 'd=$(mktemp -d) || exit; trap '\''rm -rf "$d"'\'' EXIT INT TERM; HOME="$d" AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true AGY_CLI_DISABLE_AUTO_UPDATE=true agy login && cat "$d/.gemini/antigravity-cli/antigravity-oauth-token-unified"'
   ```

   After the browser step, `agy` can ask for a plan. Type the number of yours.

2. Paste the line that starts with `{"token":`, up to its last `}`, at the hidden prompt. It takes up to 32 KiB and drops line breaks. Press Enter afterward, or Ctrl+D if Enter does nothing.

3. Your keychain gets the file unchanged, as `agy-NAME`, and the command creates the profile. **afakt doesn't check the sign-in yet,** so the secret has the state `unchecked`.

As with [the prompt for Claude](#sign-in-to-claude), you need a terminal. When you're done, copy something else, and close the window that showed the sign-in. Until then, both still have it.

### Renewal

An `agy` access token lasts about an hour, and a Codex one about ten days. When a workload sends a request with less than four minutes left, or after the token has ended, the server runs `agy` or `codex` to renew the sign-in and saves the new one. Install `agy` 1.6.4 or newer, or `codex` 0.171.0 or newer, on the server's computer. If the token has ended and renewal fails, see [The server can't renew a sign-in](../../../../knowledge/engineering/faults/sign-in-not-renewed.md).

## Arguments

`LLM-PROVIDER`
: One of `agy`, `anthropic-api`, `claude-code`, `codex`, `gemini-api`, and `openai-api`. The server can save sign-ins for `agy`, `claude-code`, and `codex`. For `codex`, [import a sign-in](afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server) first and pass its name with `--secret`.

`NAME`
: The name of the new profile. It has 1 to 63 lowercase letters, digits, and hyphens, and starts with a letter. No other profile of the same provider can have it.

## Options

`--secret SECRET`
: Use the saved secret with this name or ID. Without it, a new `agy` profile [asks you to sign in](#sign-in-to-agy). For the other providers, the command fails and lists the secrets that work with the provider. If there's none for `claude-code`, it [asks you to sign in](#sign-in-to-claude).

## Exit status

`0`
: The profile is ready.

`1`
: The command failed. If the message says that the profile exists now, don't create it again.

`2`
: You pressed Ctrl+C, or you pressed Ctrl+D before you pasted anything. Ctrl+C ends a check of a token, but the server finishes a save that has started. The message says if the server has already saved something, or may have.

## Failures

These happen before the command creates a profile:

`usage`
: The provider or the name is wrong.

`no-terminal`
: Signing in needs a person [at a terminal](#sign-in-to-claude). Use `--secret` with a saved secret.

`tool-missing`, `tool-untested`
: The server needs `claude` to check a token. Install the version in the message on the server's computer.

`secret-exists`, `invalid-name`
: The new secret can't have the name `claude-code-NAME` or `agy-NAME`, because another one has it or it's too long. No command replaces the value of a secret yet. Choose another name for the profile, with at most 51 characters for `claude-code` and 59 for `agy`.

`value-invalid`
: What you pasted isn't one whole Claude token. The message says whether it looks like an API key, a damaged token, or something else. Run the command again, and copy the whole token and nothing else. For `agy`, it means that you didn't paste the whole line that [the sign-in command](#sign-in-to-agy) prints. Sign in again with that command. The command also refuses a paste that isn't UTF-8 text.

`value-refused`
: Claude refuses the token. Either it no longer works, or a part is missing, such as the second of two lines. Copy the whole token again, or make a new one with `claude setup-token`. If Claude refuses your organization or your account, a new token doesn't help.

`secret-too-large`
: What you pasted is much longer than a token. Run the command again, and copy only the token.

`check-failed`, `timeout`
: The server couldn't check the token. Run the command again later. The same token still works.

`secret-store-locked`, `secret-store-unanswered`, `secret-store-denied`
: The server can't use your keychain, so it didn't create the secret. Log in at the Mac, or run `security unlock-keychain`. If macOS asks a question on the Mac's screen, choose **Always Allow**. Then run the command again. The same token still works.

`secret-store-unavailable`
: This server can't create secrets. There's no store on this system, the database is PostgreSQL, or the server's `sign-ins` folder is unusable. The message says what to change or where to look, and you don't have to sign in before that.

`server-unreachable`
: Start the server with `afakt server start`.

`profile-exists`
: A profile has this name already. The message has a command with another name, unless yours has 62 or 63 characters.

`secret-required`, `secret-not-found`, `secret-type-mismatch`
: Choose one of the secrets in the message. It never repeats an unknown `SECRET`, in case you pasted a token there.

`server-stopped`, `server-timeout`, and `interrupted` can happen at any time. If the message says that the server may have saved something, run the same command again. When it fails with `profile-exists`, the first one worked. After a sign-in, the message has a command with `--secret` if the server saved the token, or may have saved it. Run that one, and you don't have to sign in again. It fails with `secret-not-found` if the server doesn't have the secret after all.

This can happen at any time too:

`version-mismatch`
: The server and `afakt` have different versions, and `afakt` can't read the server's answer. If the server is older, stop the process in the message, and start the server again with `afakt server start`. Stopping it also breaks off open model requests. If the server has no folder for data, it ends the jobs in the built-in Temporal too. If `afakt` is older, update it. Then run the command again, or the one in the message. When it fails with `profile-exists`, the first one worked.

In these cases, the profile exists, but the server can't use its secret:

`secret-store-locked`
: macOS has locked the keychain. You don't have to save the secret again. Log in at the Mac, or run `security unlock-keychain`. The profile then works by itself.

`secret-store-unanswered`
: The keychain didn't answer within 30 seconds. You don't have to save the secret again. If the Mac shows a window about `afakt`, choose **Always Allow** there, or when it asks again. The profile then works by itself.

`secret-store-denied`
: You or macOS refused access to the secret. Restart the server. The next time something uses the profile, choose **Always Allow**.

`secret-needs-rotation`
: The secret needs replacement. Save a new secret and create another profile, or [point this profile to the new secret](afakt-server-start.1.md#description).

`secret-missing`, `secret-deleted`
: The keychain no longer has the value, or a version of afakt before secrets had `data` saved it. Sign in again for a new secret, and create a profile with another name.

`secret-store-unavailable`, `audit-unavailable`
: The server can't use the keychain or its audit log. The server's log can say why.

## Examples

Sign in to Claude:

```console
$ afakt llm profile create claude-code primary
There's no Claude sign-in yet. To sign in, run this in another terminal, or on a computer with a browser: claude setup-token
Paste the token (it stays hidden; press Enter after pasting, or Ctrl+D when done):
Got the token, so don't paste it again. Checking it with one very short request to Claude, which can take 2 minutes.
✓ Claude accepts the token.
✓ Saved in your keychain as "claude-code-primary".
Profile claude-code:primary is ready.
A copied token is still in your clipboard, and in the window where claude showed it. Copy something else, and close that window, when you're done.
```

Use the same sign-in for a second profile:

```console
$ afakt llm profile create claude-code second --secret claude-code-primary
Profile claude-code:second is ready.
```

Sign in to `agy`, where `...` stands for the lines that the steps above explain:

```console
$ afakt llm profile create agy primary
...
Got the sign-in, so don't paste it again.
✓ Saved in your keychain as "agy-primary".
Nothing has checked the sign-in yet.
Profile agy:primary is ready.
A copied sign-in is still in your clipboard, and in the window where the command showed it. Copy something else, and close that window, when you're done.
```

Use a saved Codex sign-in.

```console
$ afakt llm profile create codex primary --secret chat
Profile codex:primary is ready.
```

## See also

[afakt-llm-profile(1)](afakt-llm-profile.1.md), [afakt-server-start(1)](afakt-server-start.1.md), [afakt.toml(5)](afakt.toml.5.md), [When something fails](../../../guides/when-something-fails.md)
