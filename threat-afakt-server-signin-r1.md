<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Threat model, part 1: from the terminal to Anthropic

This covers main at `10cb8ed35`. "Plan" marks what isn't built. "Ran" means I tested the real packages on loopback with made-up tokens. "Read" means I only read the code.

## 1. Short answer

**Not yet. On main, nobody can do the first agent run at all.** Three pieces are missing:

- `afakt secret create` doesn't exist.
- The server has no route to create an LLM profile.
- No supervisor calls the model proxy.

Open pull requests #1368 and #1367 have titles that match the first two. I didn't read them.

**The core design holds.** I found no way for a guest to read the token, pick another profile, or reach another Anthropic route.

**Once the pieces are connected, a person can use this for a first run that they watch, after three changes:**

1. Connect the missing pieces (F1).
2. Turn off compressed answers in the guest. Otherwise the gateway can refuse answers that the subscription already paid for, and the agent tries again (F2).
3. Write down the emergency stop and one account setting (F3).

If a run is meant to have *restricted* network access, F4 also comes first. A model request can carry data past every network rule.

## 2. Phases 1 to 5

### Business context

| Field | Value |
| --- | --- |
| Purpose | One operator runs a coding agent in a local virtual machine, with their Claude subscription |
| Data | Restricted: the Claude token. Internal: source code and prompts |
| Worst realistic outcomes | A stolen token that works for up to a year, a used-up subscription, or source code sent out |
| Accepted already | Other programs of the operator's account have the operator's rights |

### Components

| Layer | Components |
| --- | --- |
| L1 Models | Anthropic's API |
| L3 Frameworks | The agent's program in the guest |
| L4 Infrastructure | `afakt`, `afakt server`, the supervisor's model proxy, SQLite, embedded Temporal and NATS |
| L5 Observability | JSON log on standard error, audit table |
| L6 Security | Keychain, secrets service, gateway, socket checks |
| L7 Ecosystem | The operator, Anthropic, the `claude` program |

### Actors

| ID | Actor | Priority |
| --- | --- | --- |
| TA1 | Hostile code in a guest | High |
| TA3 | Runaway agent | High |
| TA4 | Another account on the Mac | Low |
| TA5 | Another program of the operator's account (ID from the design's register) | Medium |
| TA7 | Anthropic's side, hostile or broken (new here) | Low |

### Trust boundaries

| ID | Crossing | Protected by |
| --- | --- | --- |
| B1 | Terminal → `afakt` | Raw mode, marked paste |
| B2 | `afakt` → `server.sock` | User ID checked at both ends, folder mode 0700 |
| B3 | Supervisor → `link.sock` | The same. The server believes the workload ID and the profile |
| B4 | Server → keychain | macOS access list for the program that wrote the item |
| B5 | Server → Anthropic | TLS, fixed host name, public addresses only |
| B6 | Any local account → loopback ports | Nothing, except on the secret routes |

### Where the token is (question 1)

| Moment | Form | Who can read it |
| --- | --- | --- |
| `claude setup-token`, then the paste | Plain text on the screen, in the scrollback and clipboard | Any program of the account. afakt doesn't clear these |
| Canceled paste | The prompt discards input for up to 1 second | Later input reaches the shell. A line that ends in a line break then runs and can enter the history (`reader.go:103`) |
| Shell history | Not there with the hidden prompt, or with the manual's `pbpaste` example | It is there if someone types the token into a command |
| Request to the server | Base64 over the Unix socket | The two processes |
| Check with `claude`, up to 2 minutes | Plain text in a mode 0600 file under `run/sign-ins/` | Programs of the account. After a crash, it stays until the next start |
| Storage | Login keychain item | The program that wrote it. macOS should ask the person about others |
| Use | Plain text in server memory until the server stops. Each request makes more copies | Administrator. Hardened runtime protects a signed release from other programs |
| Swap, crash reports | Possible in swap. Core dumps are off only if the shell's limit says so | Administrator |
| Database, its backups, logs | Not there (ran) | – |

## 3. Threats

Ratings include the controls on main, and assume that the missing pieces are connected as planned.

| # | Threat | Who and how | ASI, layer | Severity | Likelihood | Risk | Controls today |
| --- | --- | --- | --- | --- | --- | --- | --- |
| S1 | Token stolen from the operator's account | TA5 reads the clipboard, scrollback or check file | T22, L4+L6 | High | Possible | **High** | Keychain, private folder |
| S2 | One workload uses up the subscription | TA1 or TA3 sends requests without end | T32, T39, T4; L1+L4 | Medium | Likely | **High** | 16 requests at a time |
| S3 | A model request carries data past the network rules (cross-layer) | TA1 asks Anthropic's servers to contact a site | T2, T24; L1+L4+L6 | High | Possible | **High** | None |
| S4 | Nobody can tell afterward what a workload used (cross-layer) | TA3. The log goes to the terminal, without token counts | T8, T44; L5+L6 | Medium | Likely | **High** | One log line per request |
| S5 | A bad token can't be replaced or removed through afakt | Token expires, or TA5 stole it | T22, L6 | Medium | Possible | Medium | Stop the server, revoke at Anthropic |
| S6 | Another program uses the token without reading it | TA5 opens `link.sock` with any workload ID | T9, T3; L4+L6 | Medium | Possible | Medium | Same user only |
| S7 | Guest takes over the server (cross-layer: guest → supervisor → server) | TA1 exploits the request parser | T11, L4 | High | Unlikely | Medium | Strict parser, memory-safe Go |
| S8 | Anthropic's answer returns the token in another encoding | TA7, or TA1 provokes it | T22, L4 | High | Unlikely | Medium | Search for the exact token |
| S9 | Another account uses the server's open loopback ports | TA4 | T43, L4 | Low | Possible | Low | None on Temporal's ports |
| S10 | Hostile or huge answer slows the server | TA7 | T4, L1+L4 | Low | Unlikely | Low | Streaming, 8 MiB limit on compressed answers |
| S11 | Repeated keychain prompts wear the person down (cross-layer) | TA1 repeats a request after a refusal | T10, L6+L7 | Low | Possible | Low | One attempt a minute |

**S1.** The keychain is the strongest place that the token ever has. The weak moments are before it. A thief uses the token from anywhere, and afakt's log can't show that.

- Goal: use the subscription elsewhere
  - Read the clipboard or terminal scrollback after `setup-token`
  - Read `sign-ins/*/config/settings.json` during a check, after a crash, or in a backup
  - Get the person to approve a keychain prompt

**S2.** The gateway limits memory and connections, but no requests, tokens, models or time. In my test, one workload got 4,000 of 4,000 requests to a stand-in provider in half a second. In practice, Anthropic's own limits decide.

- Goal: use up the allowance
  - Loop with 16 requests at a time
  - Choose the most expensive model, `max_tokens: 128000` and `speed: fast`
  - Pass 16 at a time with more workloads, up to 512 MiB of request bodies

**S3.** The gateway sends the request body on unread. Anthropic's API has fields that make *its* servers contact other sites. The supervisor's rules never see that connection.

- Goal: send source code to a site that the rules forbid
  - An MCP server address in `mcp_servers`
  - The web fetch tool, with data in the address
  - An image or document given by address

The planned default permits the whole public internet, so this adds nothing there. It matters once an operator restricts a workload.

**S4.** The log is the only record of single requests, and it's gone when the terminal closes. The audit table has one entry for each load of a secret, without a workload.

- Goal, or accident: use without a trace
  - Close the terminal, or lose its scrollback
  - Use a made-up workload ID through `link.sock`

### The other questions

- **Who can use the token without reading it (2)?**
  - Other programs of the account: yes, with any workload ID and any profile (ran).
  - Other accounts: no.
  - A guest: only the profile that its supervisor sends. Forged headers inside its request had no effect (ran).
- **How to stop it at once (3)?** Press Ctrl+C in the server's terminal. Open answers break off, and a test covers that. This stops every workload. To stop one, delete it. Don't rely on deleting the keychain item: the server went on using its copy (ran).
- **Hostile answers (4)?**
  - A redirect or a wrong certificate gets a fixed text.
  - A 2 GiB answer streamed through without filling memory.
  - An answer with the plain token is cut off.
  - Other error text from Anthropic goes to the guest unchanged, and so does the account's organization ID, if Anthropic sends that header.
- **Expired, revoked or stolen token (5)?** The agent sees `secret-refused` after a 401. The operator gets only a log line. Their steps are: revoke at Anthropic, stop the server, make a new token, and store it under a *new* name. afakt tells them none of this.
- **What else do the sockets do (6)?**
  - `server.sock` lists and creates secrets (each creation runs `claude`) and shows the server's status. It never returns a value.
  - TCP port 8080 has health checks and the GitHub webhook, which refuses everything without a signing secret.
  - Embedded Temporal opens more ports (F8).

### The design's register against main

- R2 and R3 cover API keys only. The first run uses a subscription token, which needs its own entry.
- C5 (spending cap) and C18 (request and token limits) aren't built.
- S3 and S9 are missing from the register.
- R1 is partly better than it says: the log names the workload, though anyone with the operator's account can invent that name.

## 4. Findings

### Before the first agent run

**F1. The path isn't connected (read, and ran the missing route).**

- `run.go:187-189` registers the secret routes, but not `RegisterLLMProfiles`. The profile route answered 404.
- Nothing calls `newModelProxy` (`internal/bootstrap/workload/models.go:35`).
- Fix: finish the open work, then repeat the tests of section 5 on the connected path.

**F2. A compressed stream is refused after Anthropic did the work (ran).**

- If the agent's program accepts gzip and the provider uses it for a stream, the guest gets a 502 `compressed-stream` (`internal/app/llmgateway/echo.go:70`).
- The answer doesn't say "don't retry", so a client may repeat it, and each try costs allowance.
- The setting that prevents this appears only in the error text. It isn't in the planned guest settings (`network-credentials.md:117`).
- I didn't check whether Anthropic compresses streams for Claude Code.
- Fix: set `CLAUDE_CODE_DISABLE_RESPONSE_COMPRESSION=1` in the guest, and use `finalRefusal` there.

**F3. No instructions for an emergency (read).**

- No manual page says how to stop model use at once, where to revoke the token, or that usage beyond the subscription can cost money.
- Fix: one short manual section. It should tell the operator to turn off paid extra usage in their Claude account first. That setting is from my general knowledge, so check it.

### Later

**F4. Model requests get around the network rules (ran up to a stand-in provider).**

- A body with `mcp_servers`, web fetch, an image address and `speed: fast` arrived unchanged (`request.go:88`).
- I didn't test which of these Anthropic accepts with a subscription token.
- **This moves to "before" for any run with restricted network rules.** The "No network" guarantee (G1) also needs a new text once the model path works.
- Fix: for a restricted workload, refuse `mcp_servers`, address sources, and the web and code execution tools. Say in the network policy page that model requests are an exit.

**F5. No limit on use (ran).**

- `stream.go` has no counter.
- Fix: a limit on requests per hour for each workload, with a final refusal. Later, count the tokens in the answers.

**F6. No way to delete, replace or drop a token (ran).**

- `DELETE` on a secret answered 405. `EvictSecret` (`llmprofiles/view.go:57`) has no caller in the server.
- The cached value outlives the keychain item (`llmprofiles/cache.go:76`).
- Fix: a delete route that marks the record deleted and calls `EvictSecret`. With the record marked deleted, the next request got a 403.

**F7. Use leaves no lasting record (read, and saw the log line).**

- The log goes only to standard error (`internal/cmdutil/service/service.go:100`), without token counts.
- Fix: write the log to a private file, and add the usage numbers from each answer.

**F8. Embedded Temporal opens ports without a sign-in (ran).**

- `temporalserver/server.go:21` starts Temporal's *test* server.
- I listed its namespaces and started a workflow without credentials. A debug port shows the server's command line and call stacks. Any account on the Mac can do that.
- No program uses afakt's workflows yet, so little follows today. **It becomes serious when workflows start workloads.**
- Fix: don't start Temporal until something needs it. After that, require a credential and turn off the debug port.

**F9. The check leaves a plain-text token after a crash (read, and a test covers the cleanup).**

- The file stays until the next start (`claudecode/check.go:68`, `bootstrap/server/secrets.go:156`). Nothing excludes the folder from Time Machine.
- Fix: exclude `sign-ins` from backups.

**F10. The design page describes a protection that doesn't exist (ran on Linux).**

- `secrets/exposure.md:43` says that the server turns core dumps off at start. No code does. The limit came from my shell, and the process stayed readable.
- Fix: set the limit to 0 at start.

**F11. The expiry date can be too late (read).**

- It's one year from the *paste*, not from the token's creation (`claudecode.go:94`). Nothing warns before it.
- Fix: warn 30 days ahead, as planned, and let the person give the date.

**F12. Only a 401 counts as a refused token (ran).**

- A 403 about a revoked token passes through as Anthropic's own text, with an empty reason in the log (`stream.go:173`). The token check treats both codes as refusals.
- Fix: recognize the same error categories here.

**F13. The search for the token finds only its exact bytes (ran).**

- The same value in base64 or JSON escapes reached the guest (`echo.go:173`).
- Fix: also search for those two forms, or write the limit down.

## 5. What holds

CI runs each test named here, except where I say so.

| Control | Code | Test |
| --- | --- | --- |
| Token never reaches the guest in plain form | `echo.go:85` on | `TestRelayCutsTokenSplitAtEveryOffset` |
| Guest can't add a second credential | `claudecode.go`, `swapCredential` | `TestRebuildRefuses` |
| Only one Anthropic route | `routes.go:15` | `TestRebuildRefuses` |
| Afakt fields from inside the guest's request are dropped | `request.go:72` | `TestBytesOnTheWire` |
| Requests can't be split or smuggled | `httphead` | `TestRefuses` |
| Token goes only to the certified provider, with no redirect | `llmupstream/client.go` | `TestHostileProvider` |
| Private addresses refused | `models.go`, `dialPublic` | `TestRefusedAddress`, `TestDialPublic` |
| Secret routes refuse TCP and other users | `httpapi/secrets.go` | `TestSecretRoutes`, `TestNewSecretRefusesCallerFirst` |
| Command checks the server before it sends a token | `serverapi/client.go` | `TestPeer`, `TestSocketPath` |
| Supervisor checks the server | `workload/models.go`, `connect` | `TestRefusedSockets` |
| Token in no log, answer or database file | `port/secretprovider.go` | `TestSignInSurvivesRestart` |
| Audit entry comes before the token | `secrets/service.go:202` | `TestGrantNeedsAuditAndState` |
| Server stop cuts open answers | `models.go`, `startModels` | `TestModelRequests` |
| Memory limits: 128 MiB per workload, 512 MiB in total | `memory.go` | `TestForwardLimitsMemory` |
| 16 connections for each workload | `llmproxy/proxy.go:21` | `TestSixteenAtOnce` |
| Keychain stores, reads and locks | `keychain_darwin.go` | `TestKeychain`, on a Mac |

**Gaps:**

- No test shows that macOS keeps *another program* away from the keychain item.
- The check of who's behind `link.sock` is tested only with a stand-in for the other user (`TestOwn`).
- The check against the real `claude` runs only by hand.

## 6. Risk that stays

The operator has to decide on each of these:

1. **Any program that you run on this account can use your subscription through afakt.** It can't read the stored token without a prompt. If you don't accept that, run afakt under its own account.
2. **An agent can use up your Claude allowance, for you as well.** Until F5 is fixed, only Anthropic's limits stop it. Stay nearby during a run.
3. **Everything that you put in a workload can leave it.** Give the first run only code that you could publish.
4. **A stolen token works until you revoke it, for up to a year.** afakt can't notice this. Look at your usage at Anthropic now and then.
5. **A flaw in the server exposes every token that it holds.** It runs as you, without a sandbox.

## 7. Not checked

- **Anything on a Mac.** This machine runs Linux. The keychain, prompts, signing, swap and crash reports come from code and general knowledge.
- **Anthropic's real behavior,** by instruction. That covers F2, F4 and the codes for a revoked token. The API's fields come from reference material dated November 2026.
- **Open pull requests #1365, #1367 and #1368.** I saw only their titles, because a local rule blocks bulk reads from GitHub. The hidden prompt and the profile route need a review of their own.
- **The guest's connection and tunnels,** which are the other run's part.
- **PostgreSQL mode,** because the first run doesn't use it.

**About my tests:** the existing suites of the 19 packages in scope pass, with two exceptions.

- `TestPooledStart` was skipped.
- `TestSocketKept` failed in the sandbox, because of this account's file mask and the owner of the sandbox's root folder. It passed with the usual mask in a sandbox without that owner problem.

My own tests ran in a sandbox with its own processes and only a loopback network. I stopped everything I started and deleted the scratch copies.

**Conflicting instructions:** the general instructions asked for commits, a push and a draft pull request. The task said to change nothing in the repository, open no pull request and post nothing on GitHub. The run's stop hook then asked for a commit. So this file is the only change, in a local commit on the run's branch. Nothing was pushed, and there's no pull request.

THREAT MODEL PART: DONE
