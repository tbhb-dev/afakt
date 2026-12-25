---
type: Fault
title: A command's input stops halfway
description: After an hour, Ctrl-C, or a pause, the input of a command ends, and the command takes a part for the whole.
x-afakt-id: 01mamxm26defy9f0xm7d8app7q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:59:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 16
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/exec.go
    names: [execute, feed, interrupt]
  - file: internal/guest/rpc/ports.go
    names: [Input]
  - file: internal/guest/runtime/process_linux.go
    names: [takeInput]
  - file: internal/guest/rpc/session.go
    names: [New, hostLimit, operationTimeout]
---

# A command's input stops halfway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 4 | 16, critical | Reproduced | No |

`exec -i` sends data to a command, such as a file to save. Something stops it halfway. The command sees a normal end of its input, so it finishes as if it had everything. An open `shell` loses its input too, and then ignores the keyboard.

## Effect

A good file can end up replaced by a part of the new one. In a real workload, `cat > new && mv new save` did that, and `mv` ended with status 0, so nothing in the workload showed that most of the data was missing. A database import can stop halfway in the same way. Severity is 4: someone loses the old file.

In a `shell`, nobody can type to the program that runs there anymore, such as an agent or an editor. It keeps running, but nobody can tell it to save its work.

## Cause

- **An hour passes.** The guest reads the input of each `exec` and `shell` for one hour, and then stops. The output goes on.
- **Ctrl-C on a pipeline,** as in `make-data | afakt workload exec -i ID -- …`. The shell sends the signal to both programs. The first one ends at once, and `afakt` passes on the end of the input before the command gets the signal. It depends on the timing: in a real workload, the cut file replaced the good one in 15 of 36 tries.
- **The terminal closes, or something kills `afakt`.** The guest ends the command's input when the connection ends.
- **The guest pauses,** for example because the Mac is under heavy load. When the guest takes no data for 5 seconds, the supervisor closes the connection. After a pause of 12 seconds, a real workload had saved 13 MB of 200 MB. A pause of 3 seconds did no harm.

Tests with real workloads at `00763aa28` caused each of these. For the pause, the test stopped the process of the virtual machine. Probability is 4 because each `exec -i` and `shell` loses its input after an hour. For the other causes, nobody knows how often they happen.

## Prevention

None.

## Detection

Look at the status of `exec`, and not at what the command did in the workload:

- After an hour, there's no sign. `exec -i` returned 0 in the test, without an error. A `shell` still shows output, but no key works.
- After Ctrl-C, it's 2, with `interrupted: the command in the workload ended`. That error doesn't say that the command may have saved a part.
- After a pause, it's 1, with `the output stream ended early`.
- After something killed `afakt`, nothing reports it.

## Handling

### What afakt does

Nothing. For the guest, the end of the connection is also the end of the input.

### What to do

Send a file in two commands, so that the second one runs only if the first one got everything:

```sh
set -o pipefail
make-data | afakt workload exec -i --local "$id" -- sh -c 'cat > /workspace/data.new' &&
  afakt workload exec --local "$id" -- mv /workspace/data.new /workspace/data
```

Run this in `bash` or `zsh`, because a plain `sh` may refuse `set -o pipefail`. After Ctrl-C in a real workload, this kept the good file in 20 of 20 tries. That doesn't help after an hour, because the first command returns 0 then. Send large data in parts that take less time. If you aren't sure that everything arrived, compare the size of the file in the workload with the original.

Before a second try, look for the old `cat` with `afakt workload exec --local "$id" -- ps`. It can still be there and write to `data.new`, and then both write to the same file. Wait until it's gone, or use another name.

If a `shell` ignores the keyboard, close its terminal window and open a new `shell`. The old program still runs, and `ps` shows it. You can avoid this for long work: use `exec` with a program that doesn't read input, because its output goes on after an hour.

### Not built yet

The plan is that only a message from the client ends the input, and never the end of the connection. The code for the new connection to the guest does that already, but no command uses it yet. That comes from reading the code. Nobody has decided what Ctrl-C on a pipeline should do.
