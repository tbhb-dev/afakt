---
type: Architecture
title: Resilience patterns
description: How afakt uses timeouts, retries, circuit breakers, bulkheads, and fallbacks, and which of them are shared code.
x-afakt-id: 01maja49axf5psa6nhyp26fm2m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T18:53:16Z"
tags: [afakt, faults, architecture]
sidebar: {label: Resilience patterns, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Resilience patterns

<!-- cspell:words failsafe -->

These patterns keep a fault in one place from spreading to others. This page says which ones afakt uses for its own calls, such as those to the database or a registry, or to a model provider. For the traffic of a workload, see [Containment](../workloads/containment.md#circuit-breakers).

| Pattern | In afakt (proposed) | Who does it |
| --- | --- | --- |
| [Timeout](#timeouts) | On every call that leaves the process | Shared code |
| [Retry](#retries) | At one level, within limits | Shared code, or Temporal in a workflow |
| [Circuit breaker](#circuit-breakers) | One for each fault and subject | Shared code, without any setup |
| [Bulkhead](#bulkheads) | One for each dependency, and for work that must never wait | Shared code, with a size for each |
| [Fallback](#fallbacks) | None, unless a decision allows it | |

## Timeouts

**There's a deadline on every call.** It comes from the caller and shrinks on the way down, so nobody works on an answer that no one waits for anymore. In Go, that's the deadline of the `context`.

**A call that may take long also gets a limit on silence.** For bundle downloads, the [shared HTTP client](reports.md#the-faults-package) ends a call if nothing arrives for 30 seconds. The deadline for the whole call is wide, such as six hours.

The [model gateway](../workloads/network-credentials.md#limits) gives the provider 4 minutes and 45 seconds from the request's arrival to send a complete response head. This leaves time to send a refusal before Claude Code's default timeout. After the head, the gateway limits each pause in the answer and each blocked write to five minutes. An answer that keeps moving can use the rest of the launch, subject to the caller's own deadline.

**To choose a number,** [take the slowest normal answer](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter), such as the slowest of a thousand, and add some room. Until there's data, it's a guess, and the code says so.

## Retries

**One level retries, and it's the one that knows the fault.** With three tries at each of five levels, there would be 243 calls. In a workflow, [Temporal is that level](workflows.md).

**Retry only a fault that may pass.** A refused password or a missing image fails at once.

The limits, the waiting time, and its random part come from the [catalog](responses.md#the-fault-catalog).

## Circuit breakers

A circuit breaker stops calls to something that's down. Without one, each caller finds out for itself, and they all wait for the timeout.

afakt doesn't need a separate one. The [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml) already describes it, and the state of the fault is the state of the breaker:

| Breaker | Fault | What a call gets |
| --- | --- | --- |
| Closed | None, or `handling` | A try |
| Open | `unresolved` | An error at once, with the name of the fault |
| Half open | `unresolved`, and the next slow check is running | The same error, until the check says that the condition has ended |

**The check that closes it runs by itself,** at a slow interval, and only reads. It never waits for someone to start new work, because a restriction would refuse that.

**All callers share it,** because it belongs to the fault and its subject. If one finds that the registry is down, the next one doesn't have to.

Amazon [warns about breakers](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter): they add a state that's hard to test, and can make a recovery slower. That's the reason for only one kind, in shared code, with tests that use a simulated clock.

**A breaker and a [restriction](responses.md#restrictions) differ in reach.** A breaker stops calls to one dependency, inside one process. One kind of new work is what a restriction stops, in the whole of afakt. When a breaker is open, it reports its fault, and whether a restriction follows is up to the fault manager.

## Bulkheads

A bulkhead keeps one kind of work from using up what the others need. At sea, it's the wall that keeps a leak in one part.

**afakt's strongest ones exist already.** Each workload has a virtual machine and a supervisor process of its own, so one that hangs or crashes doesn't take others with it.

**Inside a process, each dependency gets a limit** on the number of calls that run at once, and on the number that wait. A slow model provider then can't use up the server. Over the limit, a caller gets a refusal at once. That isn't a fault, because the limit works as designed.

**Work that must never wait gets its own place:**

- Workers get stops in report answers even while new instances wait in the scheduler. A supervisor can also end its own virtual machine at the deadline. Alarm response has its own Temporal task queue on the server.
- `/readyz`, stopping a workload, and the fault manager don't share a limit with anything.

## Fallbacks

**A fallback is another way to do the same thing if the first one fails.** afakt has none, and a new one needs a decision. afakt has three reasons, and [Amazon found the same](https://builder.aws.com/content/3EuS9Sakq7L3VLQIF3qzfMfke1Y/avoiding-fallback-in-distributed-systems):

- It runs only when something else has failed, so nobody knows if it works.
- It hides the fault, and the first way goes on failing.
- It often does something slightly different, such as a weaker model, or a secret with other rights.

**Use one of these instead:** wait, fail with the name of the fault, or make both ways normal. If two registries each serve half of the downloads every day, losing one is no fallback, because people know that the other one works.

## The library

The shared code [`faults`](reports.md#the-faults-package) uses [failsafe-go](https://failsafe-go.dev/) for the patterns, and adds the catalog, the reports, and the [telemetry](../observability/instrumentation.md#the-wrappers). The library has all five, has listeners for every change of state, and an MIT license. Its version is still under 1.0, and because of that only `faults` may import it, which makes a replacement of the library cheap.

Today only the retries come from it, and the telemetry is afakt's own code. Each timeout is a deadline of the `context`, because the library's own timeout sets none for the calls further down. There's no breaker or bulkhead yet.

One call goes through the patterns in this order, from the outside in: retry, breaker, bulkhead, timeout.

## Not used

- **Hedging,** which sends a second request when the first is slow. It doubles the load, and each request to a model costs money.
- **Old answers from a cache** when the source is down. They look like current ones. A page can show old data only with its time.
- **Limits on requests per second,** except where a provider has one. The LLM gateway handles those.
