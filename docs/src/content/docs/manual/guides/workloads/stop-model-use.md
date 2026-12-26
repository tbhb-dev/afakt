---
type: Guide
title: Stop all model use at once
description: What to do first when an agent does something it shouldn't, or when its token may have leaked.
tags: [afakt, security, workloads]
x-afakt-id: 01manmzpvffembjqv3ca75px8s
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:47:47Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Stop all model use at once

## 1. Stop everything now

End the server, in any terminal on its Mac:

```sh
pkill -x afakt-server
```

`Ctrl+C` in the server's own terminal does the same. Leave that window open, because the server's log may be nowhere else.

The server has stopped once this has no output:

```sh
pgrep -x afakt-server
```

If you still see a number after 10 seconds, run `pkill -9 -x afakt-server`. If there's one even then, it's the server of another user.

Every model request of a workload that uses your token goes through the server, so none gets out now. Answers that were still arriving have broken off. Nothing on a Mac starts the server again by itself. Ending [a Docker server](#end-the-docker-server) can wait: it doesn't take model requests yet.

**If a token leaked,** go on to [step 2](#2-make-the-token-worthless) right away, because whoever has it doesn't need your server.

### What still runs

**Workloads go on without a model.** An agent in one [tries again for two or three minutes](../../../knowledge/engineering/faults/server-away-during-request.md) and then gives up, but commands that it started keep running.

**Workloads keep their access to the internet.** A program in one can still [send out what it can read](../../../knowledge/engineering/security/threats/data-sent-out-by-a-guest.md), and can use a model with a token of its own. Only deleting the workload stops that.

List the workloads, and delete each one that you don't trust:

```sh
afakt workload list --local
afakt workload delete --local ID
```

`delete` stops everything in the workload at once. It also deletes the files, and you can't undo that. To keep the work, [take it out](take-work-out.md) first.

**Programs outside a workload go on with their model,** such as a Claude Code that you started yourself. They don't use the server.

## 2. Make the token worthless

afakt can't do this for you. You revoke the token or sign-in at the provider of the LLM profile.

### Claude

- **Claude token, from `claude setup-token`:** open [Settings > Account](https://claude.ai/settings/account) in a browser. Click **Log out of all devices** and confirm. This also ends every other sign-in to your account, such as in browsers and Claude Code. [Anthropic's page](https://support.claude.com/en/articles/10310342-how-do-i-log-out-of-all-active-sessions) also says how to end one token alone.
- **Anthropic API key:** the server can't use one yet, and logging out doesn't end it. If one leaked, delete it on the [API keys page](https://platform.claude.com/settings/keys), as [Anthropic describes](https://support.claude.com/en/articles/8384961-what-should-i-do-if-i-suspect-my-api-key-has-been-compromised).

Everything else with the same Claude token stops too, such as scripts and CI jobs that have it in `CLAUDE_CODE_OAUTH_TOKEN`, and an afakt server on another computer.

Anthropic doesn't document how soon a token stops working, so check it:

1. In [Settings > Account](https://claude.ai/settings/account), the list under **Where you're logged in** no longer has the token. Some accounts list tokens in **Settings > Claude Code** instead.
2. In [Settings > Usage](https://claude.ai/settings/usage), the usage no longer goes up while nothing of yours uses Claude. If it does, the token still works: revoke it again, and [tell Anthropic's support](https://support.claude.com/en/articles/9015913-how-to-get-support).

### Codex

Run `codex logout` with the Codex home that you made [for afakt](../../reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server). Put its path in place of `CODEX_FOLDER`:

```sh
CODEX_HOME=CODEX_FOLDER codex logout
```

The command asks OpenAI to revoke the sign-in and then deletes the local copy. **It says `Successfully logged out` even if OpenAI never answered,** so be online for this. OpenAI doesn't document whether an access token that somebody already copied stops working at once.

Without that folder, or if you want to be surer, use ChatGPT's settings too. There, open **Settings > Security and login > Active sessions** and click **Log out all**. This can take [up to 30 minutes](https://help.openai.com/en/articles/9243857-how-do-i-log-out-of-all-of-my-devices), and it ends your other ChatGPT sign-ins too. It may not be enough. According to OpenAI, this list [doesn't manage the sessions of the `codex` command](https://help.openai.com/en/articles/20001257-managing-active-sessions-in-chatgpt), so also ask [OpenAI's support](https://help.openai.com) to end the sign-in.

### agy

Open [your Google Account's connections](https://myaccount.google.com/connections) and select Antigravity. Click **See details**, then **Remove access**, and [confirm](https://support.google.com/accounts/answer/13533235).

This also signs out your own `agy` and Antigravity. The refresh token stops working at once. A leaked access token [works until it expires](https://discuss.ai.google.dev/t/unable-to-remotely-sign-out-all-antigravity-sessions/173063), which can take about an hour from the moment when you remove the access.

Do step 3 before you [give afakt a new token](#start-again).

## 3. Keep it from costing money

The steps here are for Claude. With Codex or `agy`, check the billing settings at ChatGPT or in your Google Account.

- **Subscription:** turn off **Usage credits** in [Settings > Usage](https://claude.ai/settings/usage). You then have only [what your plan includes](https://support.claude.com/en/articles/12429409-manage-usage-credits-for-paid-claude-plans). On a Team plan, or an Enterprise plan with seats, [an owner](https://support.claude.com/en/articles/12005970-manage-usage-credits-for-team-and-seat-based-enterprise-plans) manages them for everyone.
- **API key:** open the [Billing page](https://platform.claude.com/spending/billing) and click **Manage auto-reload**. Then click **Turn off** and [confirm](https://support.claude.com/en/articles/8977456-how-do-i-pay-for-my-claude-api-usage). Credits that you've already bought can still be spent, so delete the key too. Anthropic may still charge you for a request that broke off. With monthly invoicing, there's no auto-reload to turn off.

## Check the usage

The server's log has a line for each model request. This shows them if the log is in a file, as [below](#start-again):

```sh
grep '"msg":"model request"' afakt-server.log
```

Each line has the time, the workload, the LLM profile, the status, and the size of the request and the answer in bytes. afakt doesn't record the model, the tokens used, the cost, or any text. For a Claude subscription, look at [Settings > Usage](https://claude.ai/settings/usage), and for an API key at the [Usage page](https://platform.claude.com/usage). What a thief did with the token shows up only there.

## Start again

1. Before you restart the server, run `afakt workload list --local --plain`. Use the `LLM PROFILE` column to find workloads that selected the profile whose token you changed. A deleted profile can still appear here because the name comes from the workload's boot record. Delete workloads you don't trust. Workloads still running can make model requests again when the server can resolve their saved profile and use its token.

2. Start the server, with its log in a file. If the command ends at once, the file says why:

   ```sh
   afakt server start 2>>afakt-server.log
   ```

3. Save a new token or sign-in under a name that no secret has yet. afakt-secret-create(1) has the steps for [Codex](../../reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server) and [`agy`](../../reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server). Leave out their last command, which creates a profile. The answer has the new secret's `id`. For Claude, run `claude setup-token` in another terminal, copy the new token, and run this with your own name in place of `claude-2`:

   ```sh
   api() {
     curl -sS --fail-with-body --unix-socket \
       ~/Library/Application\ Support/dev.afakt/run/server.sock "$@"
   }
   id=$(pbpaste | tr -d '[:space:]' |
     jq -Rs '{name: "claude-2", value: @base64,
       type: "claude-code-oauth-token"}' |
     api --json @- http://localhost/api/v1/secrets | jq -r .id)
   ```

4. [Point the old profile to the new secret](../../reference/commands/afakt/afakt-server-start.1.md#description), because your workloads keep that profile. Put its name in place of `claude-code:primary`. After saving a Codex or `agy` sign-in, set `id` to the new secret's ID first, and define `api` as in step 3:

   ```sh
   profile=http://localhost/api/v1/llm-profiles/claude-code:primary
   tag=$(api -o /dev/null -w '%header{etag}' "$profile")
   api -X PATCH -H "If-Match: $tag" \
     --json '[{"op":"replace","path":"/secret_id","value":"'"$id"'"}]' \
     "$profile"
   ```

   The answer has the new name as its `secret_name`. The next model request uses the new secret. The old one stays in your keychain, where it's worthless.

## End the Docker server

Stop the updater of the [Docker server](../../../../../../../deploy/compose/server/README.md) first, because it could start a newer version. The last command shows whether the server still runs:

```sh
sudo systemctl disable --now afakt-update.timer
sudo systemctl stop afakt-update.service
sudo docker compose -f /etc/afakt/server/compose.yaml stop server
sudo docker compose -f /etc/afakt/server/compose.yaml ps
```

To start both again:

```sh
sudo docker compose -f /etc/afakt/server/compose.yaml start server
sudo systemctl enable --now afakt-update.timer
```
