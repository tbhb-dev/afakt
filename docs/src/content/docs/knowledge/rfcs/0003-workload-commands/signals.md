---
type: RFC Page
title: Signals
description: How exec, shell and run take Ctrl-C and SIGTERM, from one subscription for each call.
x-afakt-id: 01mawqpayvetn9rd300cw854yn
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T21:49:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T21:49:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Signals

## One subscription for each call

The `Service` of `app/workload` subscribes before anything waits: before `Enter` for `exec` and `shell`, and before the launch for `run`. Each call has two phases.

- **Until `Enter` returns, the context counts.** A Ctrl-C ends it through `signal.NotifyContext` in `cmd/afakt`. `enter` reads `ctx.Err()` once, after `Enter` returns.
- **After that, afakt reads only the channel.** `exec` and `shell` start the command under a context that signals don't end, and a signal goes to the guest instead of dropping the stream. `begin`, `follow`, `interrupt` and the shell's loop read the channel alone.
- **`run` does the same around its launch.** It launches under the hangup context, reads the cause once, and then hands the channel to `Attend`.

A signal that ended the context also waits in the channel, because the subscription came first. Once `enter` returns `ErrInterrupted`, nothing reads that channel again, so afakt never counts that signal twice.

No code makes up a signal from a canceled context, and no bridge copies one channel into another.

## Giving up on `Enter`

`enter` calls `Enter` with the caller's context in a goroutine. When the context ends, `enter` returns `ErrInterrupted` without waiting for a call that hangs. `Enter` can block on a configured file that's a pipe before it looks at the context. `TestInterruptedBeforeStart` covers a workload that answered, one that failed, and one that hangs.

## The relay in the driver

`driver/signals` turns each host signal into a `workload.Signal`. Everything above it sees only those.

```go
func (Driver) Interrupts() (<-chan workload.Signal, func()) {
	const firstAndSecond = 2

	caught := make(chan os.Signal, firstAndSecond)
	named, relayed := make(chan workload.Signal, firstAndSecond), make(chan struct{})

	signal.Notify(caught, os.Interrupt, syscall.SIGTERM)

	go func() {
		defer close(relayed)

		for sig := range caught {
			select {
			case named <- name(sig):
			default:
			}
		}
	}()

	return named, func() {
		signal.Stop(caught) // It also waits until nothing more can arrive.
		close(caught)
		<-relayed
	}
}
```

- **The public channel never closes.** A closed channel would look like an endless supply of signals.
- **The stop function ends delivery and closes the private channel once.** Then it waits for the goroutine.
- **The end of the input doesn't wait for the relay.** Go's `os/signal` already hands each signal on through a goroutine of its own. The 100 ms before afakt closes the command's input covers that gap with or without the relay.

`TestSignals` delivers `SIGINT` and `SIGTERM` before anyone reads. `TestInterruptsStop` (step 2) stops with nothing caught, and again with a full channel. Equal signals that wait together can arrive as one. The test spaces them for that reason: `SIGINT`, `SIGTERM`, `SIGINT`.

## A signal before the subscription

A signal that comes before the subscription counts through the context alone. `signal.NotifyContext` cancels the context in a goroutine of its own. If `Enter` returned before that goroutine ran, afakt would lose the first Ctrl-C, and the next one would reach `begin` or `follow`. `Enter` does file and socket I/O, which should take longer than that goroutine. No test covers this order.
