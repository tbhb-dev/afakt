---
type: Fault
title: A command's input stops halfway
description: Ctrl-C, a lost connection, or a pause cuts the input of exec -i, and the command takes a part for the whole.
x-afakt-id: 01mamxm26defy9f0xm7d8app7q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:10:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/exec.go
    names: [execute, feed, interrupt]
  - file: internal/guest/rpc/ports.go
    names: [Input]
  - file: internal/guest/runtime/container_linux.go
    names: [feed]
  - file: internal/guest/rpc/session.go
    names: [New, hostLimit, operationTimeout]
---

# A command's input stops halfway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 2 | 8, critical | Reproduced | No |

`exec -i` sends data to a command, such as a file to save. Something stops it halfway. The command sees a normal end of its input, so it finishes as if it had everything.

## Effect

A command that replaces a file replaces a good one with a part of the new one. In a real workload, `cat > new && mv new save` did that, and `mv` ended with status 0. The same can happen to a database import or an unpacked archive. Severity is 4 because someone loses the old file, and may not notice that the new one is incomplete.

## Cause

- **Ctrl-C on a pipeline,** as in `make-data | afakt workload exec -i ID -- …`. The shell sends the signal to both programs. The first one ends at once, and `afakt` passes on the end of the input before the command gets the signal. It depends on the timing: in a real workload, the cut file replaced the good one in 15 of 36 tries.
- **The terminal closes, or something kills `afakt`.** The guest ends the command's input when the connection ends.
- **The guest pauses,** for example because the Mac is under heavy load. When the guest takes no data for 5 seconds, the supervisor closes the connection. After a pause of 12 seconds, a real workload had saved 13 MB of 200 MB. A pause of 3 seconds did no harm.
- **The command runs for over an hour.** The guest then closes the connection of each `exec`.

Tests with a real workload at `00763aa28` caused the first three. For the pause, the test stopped the process of the virtual machine. Probability is 2, a guess, because nobody has seen it in use.

## Prevention

None.

## Detection

Look at the status of `exec`, and not at what the command did in the workload:

- After Ctrl-C, it's 2, with `interrupted: the command in the workload ended`. That doesn't say that the command may have saved a part.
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

After Ctrl-C in a real workload, this kept the good file in 20 of 20 tries. If an `exec -i` has already stopped halfway, compare the size of the file in the workload with the original.

### Not built yet

The plan is that only a message from the client ends the input, and never the end of the connection. The code for the new connection to the guest does that already, but no command uses it yet. That comes from reading the code. Nobody has decided what Ctrl-C on a pipeline should do.
