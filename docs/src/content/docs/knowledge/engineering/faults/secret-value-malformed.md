---
type: Fault
title: A pasted secret has the wrong form
description: The server refuses a new token or sign-in before it asks the vendor, because the value can't be of its type.
x-afakt-id: 01maykzj80fqmrv9yafxp3sbyd
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:24:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/secretprovider/claudecode/claudecode_test.go#TestComplete"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/claudecode/paste_test.go#TestPaste"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/claudecode/paste_test.go#TestAnyPaste"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/githubpackages/provider_internal_test.go#TestComplete"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/sshkey/sshkey_test.go#TestRefused"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/githubapp/githubapp_test.go#TestRefused"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorPreconditions"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/claudecode/claudecode.go
    names: [Complete, validateToken]
  - file: internal/adapter/outbound/secretprovider/agylogin/agylogin.go
    names: [Complete]
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
    names: [Complete]
  - file: internal/adapter/outbound/secretprovider/sshkey/sshkey.go
    names: [Complete]
  - file: internal/adapter/outbound/secretprovider/githubapp/githubapp.go
    names: [Complete]
  - file: internal/app/secrets/creator.go
    names: [Create, validateNew]
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [signIns, save]
---

# A pasted secret has the wrong form

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

A person pastes or sends a new value, and it can't be a secret of that type. For example, part of it's missing, or it's another kind of key. The server sees that from the form alone, without asking the vendor.

## Effect

The server doesn't store the value, and you can use the name again. An LLM profile that needs the secret doesn't exist yet, so agents that need it don't start. Severity is 2, because a person has to copy the value again.

## Cause

- **Claude:** the token stops short, or has other text in it. An Anthropic API key, which starts with `sk-ant-api`, isn't a Claude Code token.
- **`agy`:** the value isn't the whole file `antigravity-oauth-token-unified`.
- **GitHub:** the value isn't a classic token, which starts with `ghp_`. A fine-grained token starts with `github_pat_`.
- **Keys:** the file isn't a private key of the right kind, for example because it's the public half. A passphrase or an RSA key under 2,048 bits has the same effect.
- **Nothing:** the value is empty.
- **A request to the API:** its `data` doesn't fit [the schema of the type](../architecture/secrets/types.md#data), such as with another field.

[`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) takes spaces and line breaks out of a pasted Claude token, and line breaks out of an `agy` sign-in. A token with spaces in it gets past the form there, and Claude decides. Pasting a long value from a terminal goes wrong often, so probability is 3, a guess.

Reproduced at `f4a7102c8` on Linux with a real server and made-up values. A stand-in replaced the keychain, and nothing reached a vendor. The requests went to the API, and the code and client of `afakt llm profile create` sent the Claude ones, with a stand-in for the hidden prompt. Nobody has pasted into a real terminal. No test in the repository calls the check of the form for `agy`.

## Prevention

None.

## Detection

The request gets `value-invalid` with HTTP status 422. A dry run takes no `data`, so it can't find this. The server doesn't log it. The message depends on the type:

- **Claude, with a token that has a part missing:** `This Claude Code token looks incomplete or mixed with other text`.
- **Claude, with an API key:** `This looks like an Anthropic API key`.
- **Claude, with anything else:** `This isn't a whole Claude Code token`.
- **`agy`:** `afakt can't use this agy sign-in`.
- **GitHub:** `this isn't a classic GitHub token`.
- **An `ssh-key` or a `github-app`:** `privateKey` and what's wrong, such as `privateKey: the key has a passphrase, so make one without it`.
- **`data` that doesn't fit the schema:** a field and a rule, such as `token: TooShort` for an empty token. The message leaves out the name of a field that the type doesn't have.

An incomplete value can still have the right form, such as the first line of a Claude token that takes up two. Then only the vendor notices. The request gets `value-refused`, also with status 422, and one of these messages:

- **Claude:** `Claude refused this token, so check that you copied all of it and nothing else and, if you did, run claude setup-token to make a new one.` If the account or its organization is the reason, it's only `Claude refused the token`.
- **GitHub:** `GitHub refused the token`. A whole token with the wrong settings gets `the token needs the scope read:packages and no other`, `the token has to belong to the account tbhb-agent`, `the token needs an end date`, or `the token has to end within 366 days`.

## Handling

### What afakt does

The server looks at the form first. It refuses a bad one before it writes a value or a record, with a message that doesn't quote the value.

### What to do

Copy the whole value again, and send it. Get a new Claude token with `claude setup-token`. For `agy`, sign in again, and send the file unchanged. For GitHub, create a classic token, as [the manual says](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-packages-token-through-the-server). A key has to be the whole file of the private key, [without a passphrase](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-ssh-key-through-the-server).

To tell whether the value or the server is wrong after a check fails, look at the code:

| Code | What's wrong | What to do |
| --- | --- | --- |
| `value-invalid` | The value has the wrong form. A request that skips the check gets this too, even as a dry run, if the type needs one | Copy it again. For Codex, [send the whole file](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server). Don't skip the check |
| `value-refused` | The vendor refused the value, or a GitHub token has the wrong account, scope, or end date | Copy it again, and then make a new token. If the message is only `Claude refused the token`, a new one doesn't help. Claude has put the account on hold, or the organization doesn't allow it |
| `check-failed` | Nobody knows. The check didn't finish with an answer, so the value may be right. afakt can't check an `agy` sign-in or the key of a GitHub App at all yet | [Check the server's network](provider-unreachable.md), or [GitHub's side](github-token-check-unavailable.md), and [the folder of the vendor's tool](vendor-tool-home-unusable.md) |
| `timeout` | The check took over 2 minutes, such as when [the vendor's program hangs](vendor-tool-hangs.md) | Try again |
| `tool-missing`, `tool-untested`, `tool-failed` | [The vendor's program on the server's computer](vendor-tool-unusable.md) | Fix it there |
| `internal-error` | The server | Read its log. [Its folder](vendor-tool-home-unusable.md) or [a panic](secret-check-panics.md) can cause this |
| `secret-store-locked`, `secret-store-denied`, `secret-store-unanswered`, `secret-store-unavailable` | The server's store of secrets | See [the keychain](keychain-locked.md), [access to it](keychain-asks-again.md), [the database](deployment-id-unreadable.md), and [the server's folder](vendor-tool-home-unusable.md) |

### Not built yet

Nothing.
