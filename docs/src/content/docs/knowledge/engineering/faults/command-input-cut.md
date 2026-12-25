---
type: Fault
title: A command's input stops halfway
description: After Ctrl-C on a pipeline, the input of a command ends, and the command takes a part for the whole.
x-afakt-id: 01mamxm26defy9f0xm7d8app7q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:45:00Z"
x-afakt-fault-step: exec
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: none
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/supervisor/guesttest/commands_test.go#TestQuietCommand"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/bootstrap/localworkload/exec.go
    names: [execute, feed, interrupt]
  - file: internal/guest/runtime/process_linux.go
    names: [takeInput]
  - file: internal/adapter/control/client.go
    names: [CloseWrite]
---

# A command's input stops halfway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 2 | 8, critical | Reproduced | Stand in |

`exec -i` sends data to a command, such as a file to save. Something stops it halfway. The command sees a normal end of its input, so it finishes as if it had everything.

## Effect

A good file can end up replaced by a part of the new one. In a real workload, `cat > new && mv new save` did that, and `mv` ended with status 0, so nothing in the workload showed that most of the data was missing. A database import can stop halfway in the same way. Severity is 4: someone loses the old file.

## Cause

- **Ctrl-C on a pipeline,** as in `make-data | afakt workload exec -i ID -- …`. The shell sends the signal to both programs. The first one ends at once, and `afakt` passes on the end of the input before the command gets the signal. It depends on the timing: in a real workload, the cut file replaced the good one in 15 of 36 tries.

A test with real workloads at `00763aa28` caused this. Probability is 2, a guess, because it needs an interrupt at the right moment.

Only a message from `afakt` ends the input. A closed terminal, a killed `afakt`, or a pause of the guest doesn't end it. A long time without input doesn't matter either. At `2d340b6f4`, a real workload got all 200 MB in spite of a pause of 15 seconds.

## Prevention

None.

## Detection

Look at the status of `exec`, and not at what the command did in the workload:

- After Ctrl-C, it's 2, with `interrupted: the command in the workload ended`. That error doesn't say that the command may have saved a part.
- After something killed `afakt`, nothing reports it. The command then waits for more input, and doesn't take the part for the whole.

## Handling

### What afakt does

If the connection ends, the guest leaves the input open, so the command doesn't see an end.

### What to do

Send a file in two commands, so that the second one runs only if the first one got everything:

```sh
set -o pipefail
make-data | afakt workload exec -i --local "$id" -- sh -c 'cat > /workspace/data.new' &&
  afakt workload exec --local "$id" -- mv /workspace/data.new /workspace/data
```

Run this in `bash` or `zsh`, because a plain `sh` may refuse `set -o pipefail`. After Ctrl-C in a real workload, this kept the good file in 20 of 20 tries. If you aren't sure that everything arrived, compare the size of the file in the workload with the original.

Before a second try, look for the old `cat` with `afakt workload exec --local "$id" -- ps`. If something killed `afakt`, it's still there and keeps `data.new` open. End it with `kill`, or use another name.

### Not built yet

After Ctrl-C or a `SIGTERM`, the command should get the signal, and no end of the input. A bug can still [send that end](https://github.com/tbhb-dev/afakt/issues/1548) within 3 seconds of the signal.
