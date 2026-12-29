---
type: RFC Page
title: Commands
description: How exec, shell and run start a command and wait for it, and what moves to domain/workload and the driver.
x-afakt-id: 01mawqpb01fmct7qpk12m4s1e2
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-27T21:49:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      at: "2026-12-27T21:49:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T06:50:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, signals]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Commands

## `exec`

```go
func begin(
	signals <-chan workload.Signal, cancel func(), start func() (Process, error),
) (Process, error) {
	started := async(start)

	select {
	case found := <-started:
		return found.value, found.err
	case <-signals:
	}

	cancel()

	select {
	case found := <-started:
		if found.err == nil {
			killWithin(found.value, killGrace, signals)
		}
	case <-time.After(startGrace):
	case <-signals:
	}

	return nil, interruption(maybeStarted)
}

// killWithin kills proc, and reports whether the workload took the kill before
// limit or a signal ended the wait.
func killWithin(proc Process, limit time.Duration, signals <-chan workload.Signal) bool {
	sent := async(func() (struct{}, error) { return struct{}{}, proc.Signal(workload.Kill) })

	select {
	case got := <-sent:
		return got.err == nil
	case <-time.After(limit):
	case <-signals:
	}

	return false
}
```

- **`begin` runs the start and nothing else.** It returns the process before anyone waits for its end, so a command that ends at once still gives its status. `TestBeginEndsAtOnce` checks that.
- **The first signal cancels the start.** If the command started all the same, `killWithin` sends `KILL` and waits at most `killGrace`, 1 s. A second signal ends either wait.
- **A canceled start gets `startGrace`, 2 s.** Without that limit, a `Start` that goes on after its cancel would keep the person waiting. If the command started after all, `Start` itself sends the `KILL` and gives it 1 s. afakt has to stay until then, so `startGrace` is longer. `TestBeginStuckStart` checks the limit.
- **The message is the same after every signal:** `the command may have run in the workload`. It doesn't say whether the `KILL` arrived.
- **`execute` starts the copy of the input** with `passInput`, and then `follow` starts `Wait`.
- **`follow` and `interrupt` don't change.** `interrupt` waits for the command's end, where `killWithin` waits for the answer to `KILL` alone. It gives 3 s of grace and then up to 1 s more, and a second signal skips the second wait.

`exec` doesn't hand a panic on to its caller. `follow` has a goroutine of its own, which closes `done`, and both `interrupt` and the loop watch that channel.

## `shell`

```go
func converse(
	proc Process, input <-chan error, signals <-chan workload.Signal, cancel func(),
) (int, error) {
	done, waiting := waitAsync(proc), signals

	var (
		cut  error // Why the stream ended before the shell did. The first cause counts.
		late <-chan time.Time
	)

	for {
		select {
		case got := <-done:
			exit, err := got.get()
			if err != nil && cut != nil {
				return 0, afterCut(proc, err, cut, signals)
			}

			return exit.Code, errors.Join(err)
		case <-late:
			return 0, afterCut(proc, nil, cut, signals)
		case cut = <-input:
		case <-waiting:
			cut = errLeft // afakt leaves the shell, as the leave keys do.

			select { // An end of the input that's already there counts first.
			case cut = <-input:
			default:
			}
		}

		input, waiting, late = nil, nil, time.After(exitWait)

		cancel()
	}
}

func afterCut(proc Process, waitErr, cut error, signals <-chan workload.Signal) error {
	// The shell goes on then, as it does if the hangup ends afakt first. A closed
	// terminal can fail a read as well as end it, so every failed read counts.
	if errors.Is(cut, errTerminalRead) {
		return interruption(stillRunning)
	}

	if errors.Is(cut, errLeft) {
		cut = nil
	}

	switch {
	case !killWithin(proc, killWait, signals):
		return errors.Join(interruption(stillRunning), cut)
	case cut == nil:
		return interruption(commandKill)
	default:
		return errors.Join(waitErr, cut)
	}
}
```

| What arrives | What the loop does | Test |
| --- | --- | --- |
| The shell's end | Its status comes back. An input error explains a failed `Wait`, but never replaces a known status. | `TestShellKeepsStatusAfterInputError`, `TestShellRestoresTerminal/exit` |
| A failed write to the shell | The loop keeps the cause and ends the stream, because a `Wait` can wait for its client until then. A known status still comes back. Otherwise afakt sends `KILL` and waits up to 0.5 s, and the error says that the write failed. | `TestShellKeepsStatusAfterInputError` |
| The leave keys, or a signal to afakt | The stream ends. An exit that the workload has already sent counts first. Otherwise afakt sends `KILL`, waits up to 0.5 s, and says `killed` or `may still be running`. | `TestShellLeaveAfterEnd`, `TestShellSignaled` (step 4), `TestShellLeave` |
| A failed read, or the end, of the terminal | The stream ends, and afakt doesn't send `KILL`. The answer is `may still be running`. | `TestShellTerminalReadFails` (step 4), `TestShellLosesTerminal` |
| No exit within `exitWait`, 0.25 s, after the stream ended | The loop stops waiting for `Wait`, and goes on as the cause says. | `TestShellStalledOutput` (step 4) |

- **The first cause counts.** After it, the loop takes no other input error and no signal. If a `SIGTERM` could still replace the cause, a shell whose terminal closed a moment before would get a `KILL`. If the end of the input and a signal are both ready, `select` picks one at random, and a closed terminal could get a `KILL`. After a signal, the loop takes an end of the input that's already waiting, which counts instead. `TestShellStalledOutput` tries both orders, and both ready 1,000 times.
- **`exitWait` limits the wait for `Wait`,** which returns only after afakt has written the shell's output. A pipe that nobody reads can block that write, and the leave keys would then never end `shell`. With the 0.5 s for the `KILL`, `shell` stops waiting after 0.75 s, and the manual promises a second. The limit covers afakt's own wait. A message to a terminal that takes no output can still block.

The [shell manual](../../../manual/reference/commands/afakt/afakt-workload-shell.1.md) says that the shell stays in the workload when the person closes the terminal. Every failed read of the terminal leaves the shell running, because a closed terminal can end the read with `io.EOF` or fail it with another error. On Linux, it's `EIO`. That came in 1 of 2,000 reads after a wait with `poll`, as [a closed terminal on Linux](steps.md#a-closed-terminal-on-linux) shows. Both drivers return `io.EOF` only for a read of 0 bytes. `TestShellTerminalReadFails` checks `io.EOF` and one other error, and `TestPollClosed` in step 4 checks the Linux driver.

- **`interact`** gets the size and starts the shell through `begin`. Then it opens the console. If the console fails, `interact` sends the shell `KILL`, and otherwise it calls `converse`. Its deferred call ends the stream first and restores the terminal after that.
- **`console`** reports the end of the input through a channel with room for one, and its restore runs once. The restore cancels the reading and waits for the reader before it restores the mode. Then it waits up to 500 ms for a resize that's still going. In `run -it` the stream is open until the `Service` closes it, and that limit is what ends the wait for a blocked resize. `TestRunRestoresTerminal/second_signal` depends on it.
- **`waitAsync`** starts after the console is ready. It recovers a panic in `Wait`, and `get` panics again in the caller, whose deferred restore still runs.

## Effect of the time limits

Both limits end only afakt's own wait. The status is 2, as after every interrupt.

| Limit | What the person sees | What can go on in the workload |
| --- | --- | --- |
| `startGrace`: 2 s after Ctrl-C, the start of an `exec` or a `shell` still hasn't ended | `stopped waiting: the command may have run in the workload`, the same message as after any signal during a start | The command, because afakt doesn't know whether it started. Once afakt has ended, the supervisor cancels the request if its answer hasn't arrived. The guest then skips the start or kills the command. A start whose answer arrived goes on. A guest that hangs does that only when it answers again |
| `exitWait`: 0.25 s after the leave keys or a `SIGTERM`, `shell` still has no exit status | After at most 0.5 s more, `killed the command in the workload`, or `the command may still be running in the workload` if the workload doesn't answer or refuses the `KILL` | After `killed`, only programs in the background, and a program in the foreground that ignores `HUP`. The shell may also have ended by itself first. As long as the guest has a record of it, a `KILL` to the ended process returns success. After that, the guest refuses with `no_such_task`, and the message says that the shell may still run, although it's gone. Without an answer, the shell too |
| `exitWait`: 0.25 s after the terminal has closed, `shell` still has no exit status | Nothing, because the terminal is gone. With standard error in a file, that gets `the command may still be running in the workload` | The shell and all that runs in it, on purpose |

The `KILL` goes to the process group of the shell. The program in the foreground gets `HUP` when the shell ends, and ends unless it ignores `HUP`. A program that ignores it goes on, and so does a program that somebody started with `&`, which has a group of its own. A trial with `bash` and `sh` on Linux, outside a workload, showed this six times out of six. It's the same on main today.

## `run`

`wait` keeps its own goroutine for the start and the wait, and its own loop. Its start can wait for a guest that never answers, and the loop still has to pass a signal on to the process during that wait. The rest of it stays the same.

Step 5 sets the `KILL` after the first signal, whether that's a Ctrl-C or a `SIGTERM`, and makes it a case of the loop. Without `-t`, a command can ignore both, because it's the first process in its container (constraint `linux-first-process`). Once a command with `-t` has started, Ctrl-C stays a key. `killDue` is a channel from `time.After`, and `killed` is a plain `bool`. The loop alone reads and sets them, so no timer needs a stop, and no flag needs an atomic.

## `create --repo`

The copy is plain code in sequence: `io.Copy`, then `Close`, then `Wait`, under a limit of 5 minutes.

- **A failed read of the bundle** sends `KILL` and cancels the stream. After that, the copy calls `Wait`. The input never gets its end, so Git can't take a part of the bundle for the whole.
- **The `KILL` matters** because deleting the workload can fail. The unpacking script mustn't then wait for input without end.
- **The `Wait` reaps the child** of the Git stand-in in the copy test of `gitbundle`.

## Values in `domain/workload`

- **`CheckCommand`** moves to `domain/workload`, with the same message: `the command must be UTF-8 and at most 32 KiB: invalid argument`. It wraps `fs.ErrInvalid`, the same value as `os.ErrInvalid`, because the domain's `depguard` list denies `os`. `TestCheckCommand` compares the whole text.
- **`workload.KilledStatus`** is `128 + 9`, and replaces the value that `killed.go` builds from `syscall.SIGKILL`.
- **`workload.Signal`:** every channel of signals in `app/workload` is a `<-chan workload.Signal`, and `guestSignal` goes. `.go-arch-lint.yml` lets `driver/signals` depend on `domain/workload`.

## The terminal and the lint rule

- **The terminal takes the reader.** `Terminal.Size` and `Raw` take `stdin io.Reader`. In the terminal adapter, `descriptor` checks for an `*os.File` that's a terminal, and anything else gets `errNotTerminal`. `Shell`, `Service.Shell` and the command factory take an `io.Reader`, and `keyboard` wraps one.
- **A `depguard` list keeps the host out.** `.golangci.yml` gets the list `workload use cases`, which denies `os` and `syscall` in `internal/app/workload`, outside tests. A test keeps `os` where its fake runs host processes. `test/lint/golangci_config_test.sh` gets a `host.go` that the rule refuses and a `host_test.go` that it accepts. Without the rule, the test fails on the two findings in `host.go`.
