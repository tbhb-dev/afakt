---
base: main
---

# feat(server): serve /api/v1/llm-profiles

## Why

The handlers for LLM profiles were on main, but `afakt server` didn't register them, and there was no list. Without a profile, the LLM gateway has no secret for a model request. This is one step of [tbhb-dev/afakt#732](https://github.com/tbhb-dev/afakt/issues/732).

## Behavior change

- `afakt server` serves `POST /api/v1/llm-profiles` and `GET /api/v1/llm-profiles/{ref}` on its Unix socket, only to its own user. Others get `403 not-allowed`.
- `GET /api/v1/llm-profiles` is new. It lists the profiles, newest first, and never loads a secret. `?secret_id=` keeps only those with that secret. A malformed or repeated ID gets `400 invalid-request`.
- The API and the LLM gateway share what's in memory. After a view, a model request doesn't load the secret again. After a model request, the list says `ready`.
- With PostgreSQL behind PgBouncer alone, creating and listing work. A view says `unavailable` with `secret-store-unavailable`.

## Decisions

- Chose one `llmprofiles.Service` for the API and the gateway over one for each, because a changed or deleted profile would otherwise leave its secret in the gateway's memory.
- Chose to move the opening of the database into `connectStore`, over an exception for the linter, because `run` was one line over the limit for a function's length.
- The list ignores query parameters that it doesn't know, as the list of secrets does.

## Risk

The schema allows 1000 profiles in a list, but the server doesn't enforce that number.

## Verification

At `f867b7cc0`, with main at `7f7f1b0ab` merged:

```text
$ bazelisk test --config=cover --build_tests_only $TARGETS
Executed 4 out of 4 tests: 4 tests pass.
$ af pr coverage "$base" "$cover"
covered_lines 35, runnable_lines 38
$ af pr size "$base" HEAD
code_lines 258 (limit 400), raw_lines 335 (limit 1500)
```

`TestGatewaySharesProfiles` sends a model request through a whole server, and then the list says `ready`. With a second service in `run`, it failed, because the list still said `not-loaded`.

By hand on Linux at `ed6eb4a79`, before the last merges, with the real program and secret records written into its database, shortened:

```text
$ curl --unix-socket s --json '{"provider":"claude-code","name":"primary","secret_id":"secret_…1"}' http://localhost/api/v1/llm-profiles
{…"ref":"claude-code:primary",…"state":"not-loaded",…} [201]
$ curl --unix-socket s http://localhost/api/v1/llm-profiles
{"profiles":[{…"name":"secondary",…},{…"name":"primary",…}]} [200]
$ curl --unix-socket s http://localhost/api/v1/llm-profiles/claude-code:primary
{…"state":"unavailable","state_reason":"secret-store-unavailable",…} [200]
$ curl http://127.0.0.1:18473/api/v1/llm-profiles
{"code":"not-allowed",…} [403]
```

Linux has no secret store. Untested: a Mac with its keychain, and a real PgBouncer.

Issue: tbhb-dev/afakt#732
