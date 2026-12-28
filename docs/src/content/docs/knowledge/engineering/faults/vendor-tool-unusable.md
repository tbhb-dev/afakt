---
type: Fault
title: A vendor's tool is missing, too old, or too new
description: afakt can't check a new secret or renew a sign-in, because it doesn't find a version of the vendor's program that it knows.
x-afakt-id: 01mam1k3zcfg6byqf7zh9nak8v
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/vendortool/tool_test.go#TestFind"
    shows: stand-in
  - test: "internal/adapter/outbound/vendortool/tool_test.go#TestFindWaits"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/claudecode/check_test.go#TestPrepare"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/agylogin/refresh_test.go#TestRefreshRefuses"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [sign-in-not-renewed.md]
x-afakt-code:
  - file: internal/adapter/outbound/vendortool/vendor.go
    names: [Find, check, accepts, InstallFolders]
  - file: internal/adapter/outbound/vendortool/tool.go
    names: [Output, start]
  - file: internal/adapter/outbound/secretprovider/claudecode/claudecode.go
    names: [Claude, Prepare]
  - file: internal/adapter/outbound/secretprovider/agylogin/agylogin.go
    names: [Agy, Refresh]
  - file: internal/adapter/outbound/secretprovider/codexlogin/codexlogin.go
    names: [Codex, Refresh]
---

# A vendor's tool is missing, too old, or too new

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Stand in |

Before afakt keeps a Claude Code token, it runs the program `claude` on the server's computer to check it. To renew an `agy` or Codex sign-in, it runs `agy` or `codex` there. For each program, it accepts only a range of versions.

## Effect

Nobody can add a secret of that type with a check, so agents that need it don't start. The secrets that are there still work. An `agy` or Codex sign-in isn't renewed, so it works only until its access token ends. Severity is 2, because a person has to install another version.

## Cause

Nobody installed the program, nobody updated it, or it updated itself. afakt accepts `claude` from 2.1.346 up to, but not including, 2.2.0. New versions come out often, so probability is 3, a guess. An update can also come between a dry run and the request that creates the secret. At `00763aa28`, `afakt server start` on Linux refused a real `claude` 2.1.330 as too old, and a script that called itself 2.2.0 as too new. The keychain was a stand-in. On a Mac, [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude) creates such a secret. It asks the server about the program before the person signs in.

A program that the system can't start counts too, such as a script whose interpreter is gone.

Reproduced at `f4a7102c8` on Linux. The trial had a real server and a stand-in for the keychain. In place of `claude`, it had a script with a missing interpreter. From reading the code, a Mac refuses such a file earlier, with `tool-untested`, because it lacks the vendor's signature.

afakt accepts `agy` from 1.6.4 up to, but not including, 2.0.0. In a test with a stand-in, it refused versions 1.6.3 and 2.0.0. It accepts `codex` from 0.171.0 up to, but not including, 1.0.0, and on a Mac only with OpenAI's signature.

## Prevention

None.

## Detection

For a Claude Code token, the error is `tool-missing: claude not found in`, followed by the folders, or `tool-untested: claude requires >= v2.1.346 and < v2.2.0`. The second one also appears for a program with a wrong signature, one that other users can change, or one whose answer afakt doesn't recognize. In that case the version may be right, and the error doesn't say so.

For a renewal, only the server's log has the error. The warning `sign-in-not-renewed` contains `tool-missing: agy not found in` or `tool-untested: agy requires >= v1.6.4 and < v2.0.0`, and for Codex `tool-missing: codex not found in` or `tool-untested: codex requires >= v0.171.0 and < v1.0.0`. A workload notices nothing until the access token ends. Then its model requests get status 403, as [The server can't renew a sign-in](sign-in-not-renewed.md#detection) explains.

A tool that prints nothing on its standard output, or ends with an exit status other than 0, gives `tool-failed` instead, with `claude didn't say its version`, `agy didn't say its version`, or `codex didn't say its version`. If one of its child processes holds the output open and nothing arrives within 10 seconds, the text is `the tool didn't answer in time`. Should the system fail to start the program at all, the message is `could not start tool`, in a dry run too. Only when `claude` runs a second time, for the check itself, does the request get [`check-failed`](vendor-tool-home-unusable.md#detection) instead.

## Handling

### What afakt does

It looks for `claude`, `agy`, or `codex` in `~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin`, and `/usr/bin`, in this order, and the first one that it finds there counts, even if another folder has a version that fits. Without a version that fits, afakt doesn't store the secret. The token still works, so you can use it for the next try. A request that skips the check doesn't need the tool.

After a failed renewal, the server uses the old access token until it ends. It tries again at a later model request, a minute after the failure at the earliest.

### What to do

Install a version that the error allows, in the first of these folders that has a program of that name. If the version is right already, check who can write to the file, and install the program again. After `tool-failed` with `could not start tool`, install the program again. For the other messages of `tool-failed`, first try again when the computer is less busy, and reinstall only if that fails too. [The server's folder](vendor-tool-home-unusable.md) can cause `tool-failed` too.

### Not built yet

Nobody has decided how afakt keeps up with new versions of the tool.
