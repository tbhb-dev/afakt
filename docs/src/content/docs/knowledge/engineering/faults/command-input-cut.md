---
type: Fault
title: A command's input stops halfway
description: The program that writes a command's input fails, and the command takes a part for the whole.
x-afakt-id: 01mamxm26defy9f0xm7d8app7q
x-afakt-fault-status: approved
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
  - test: "internal/app/workload/exec_internal_test.go#TestInputEnd"
    shows: stand-in
  - test: "internal/guest/runtime/input_linux_test.go#TestEndOfInput"
    shows: stand-in
  - test: "internal/guest/runtime/input_linux_test.go#TestInputCleanup"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/app/workload/exec.go
    names: [follow, passInput, interrupt]
  - file: internal/guest/runtime/process_linux.go
    names: [takeInput]
  - file: internal/guest/runtime/container_linux.go
    names: [endInput]
  - file: internal/adapter/control/client.go
    names: [CloseWrite]
  - file: internal/modules/workloads/internal/app/workload_exec.go
    names: [follow, passInput, interrupt]
  - file: internal/modules/workloads/internal/guest/runtime/process_linux.go
    names: [takeInput]
  - file: internal/modules/workloads/internal/adapters/control/client.go
    names: [CloseWrite]
---

# A command's input stops halfway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | None | 4 | 2 | 8, critical | Reproduced | Stand in |

`exec -i` sends data to a command, such as a file to save. The program that writes the data stops halfway. The command sees a normal end of its input, so it finishes as if it had everything.

## Effect

A good file can end up replaced by a part of the new one. In a real workload, `cat > new && mv new save` did that, and `mv` ended with status 0, so nothing in the workload showed that most of the data was missing. A database import can stop halfway in the same way. Severity is 4: someone loses the old file.

## Cause

- **The program before `exec` fails by itself,** as `make-data` could in `make-data | afakt workload exec -i --local ID -- …`. The end of its output looks like any other, so `exec` passes it on. At `85c54be88`, with a process on the host in the workload's place, `(printf part; exit 1) | exec …` replaced a good file, and `exec` returned 0.
- **Ctrl-C while a program in the background reads the input,** if a script started it with `&` or `setsid`, and it writes its whole output to a file. It goes on after the interrupt. Once the command itself has ended, the guest closes the input, and the program can take that for a normal end. Nobody has triggered this cause: it comes from reading the code.

Probability is 2, a guess, because the program has to fail halfway.

Ctrl-C on a pipeline also ends the first program, and that end can reach `exec` before the signal does. In real workloads at `00763aa28`, before `exec` waited for the signal, a cut file replaced the good one in 15 of 36 tries.

While the command runs, only a message from `afakt` ends its input. A closed terminal, a killed `afakt`, or a pause of the guest doesn't end it. A long time without input doesn't matter either. At `2d340b6f4`, a real workload got all 200 MB in spite of a pause of 15 seconds.

## Prevention

`exec` holds back the end of its input for 0.1 seconds. If an interrupt or a `SIGTERM` arrives by then, the command gets neither the end nor more input.

The guest passes on the end of the input only after it has received that end from `afakt`, copied all the data and waited for the container to open the pipe.

## Detection

Look at the status of `exec`, and not at what the command did in the workload:

- After Ctrl-C, it's 2. If the command didn't get the end of its input, the error says that it `got only a part of its input`.
- After the program before `exec` failed, the status of `exec` is the command's own, which can be 0. Only `set -o pipefail` shows the failure.
- After something killed `afakt`, nothing reports it. The command then waits for more input, and doesn't take the part for the whole.

## Handling

### What afakt does

When the program before it fails, `exec` can't tell, and does nothing. After Ctrl-C, a lost connection, or a failure to read the input, `exec` reports an error, and the command doesn't see an end. `run -i` has the same gap when the program before it fails.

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

The plan is that the guest also ends the programs that an interrupted command left running, before it closes their input.
