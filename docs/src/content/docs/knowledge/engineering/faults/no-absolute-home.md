---
type: Fault
title: afakt doesn't get an absolute home folder
description: Commands for local workloads stop because the home folder's variable is missing or relative, such as in a service.
x-afakt-id: 01maytcj36ennvx9g6wafcg440
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T17:20:00Z"
x-afakt-fault-step: resolve-folders
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/driver/folders/folders_linux_test.go#TestFolderMatrix"
    shows: stand-in
  - test: "internal/driver/folders/folders_darwin_test.go#TestFolderMatrix"
    shows: stand-in
  - test: "internal/driver/folders/folders_windows_test.go#TestFolderMatrix"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/workload-commands.yaml]
x-afakt-code:
  - file: internal/driver/folders/folders_linux.go
    names: [local, xdg]
  - file: internal/driver/folders/folders_darwin.go
    names: [local]
  - file: internal/driver/folders/config_darwin.go
    names: [hostConfigFiles]
  - file: internal/adapter/outbound/vmprovider/local/host.go
    names: [open]
---

# afakt doesn't get an absolute home folder

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload commands](../../../../../systems/workload-commands.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

By default, afakt keeps the disks, records, and downloads of local workloads below your home folder on macOS and Linux. If `HOME` isn't set, or isn't an absolute path, afakt can't find that folder, and it stops.

## Effect

No command for local workloads works: `create`, `run`, `exec`, `shell`, `view`, `list`, or `delete`. Your workloads and their files stay. Severity is 2, because work stops until someone sets the variable.

## Cause

Something starts afakt without `HOME`, or with a relative one, such as a service, a scheduled job, or a script with an empty environment. Nobody has seen it, so probability is a guess.

What counts depends on the system:

- **macOS:** only an absolute `HOME`. No other variable replaces it, not even `AFAKT_STORAGE_ASSETS`.
- **Linux:** an absolute `HOME`, or other variables with absolute paths in its place. afakt needs `XDG_DATA_HOME`, `AFAKT_STORAGE_ASSETS`, or the key `storage.assets` for the workloads, and `XDG_CACHE_HOME` for the downloads. It also needs one of `XDG_RUNTIME_DIR`, `XDG_STATE_HOME`, `RUNTIME_DIRECTORY`, or `STATE_DIRECTORY` for the sockets. The variables that systemd sets for a service aren't enough by themselves.
- **Windows:** `HOME` doesn't count. afakt asks Windows for its `ProgramData`, `RoamingAppData`, and `LocalAppData` folders. afakt doesn't run local workloads on Windows yet. Each command for them stops with `local workloads require macOS or Linux` before it looks for a folder.

Reproduced at `0b39c537c` on Linux with the built `afakt`. Without `HOME`, each of the commands above stopped. `delete` with a relative `HOME` stopped too, as did `list` with only `AFAKT_STORAGE_ASSETS` or only the variables of systemd. `list` worked with `XDG_DATA_HOME`, `XDG_CACHE_HOME`, and one of `XDG_STATE_HOME`, `XDG_RUNTIME_DIR`, or `STATE_DIRECTORY`. Everything else about Linux, macOS, and Windows comes from reading the code.

## Prevention

None. A service or a script has to give afakt the variable.

## Detection

The command fails with ``no absolute HOME: invalid argument``. `run` exits with status 125, and the others with status 1. `list` and `view` print the error as JSON if you ask for JSON, or if an agent runs them.

On a Mac, a command that calls the server looks for a configuration file below `HOME` too, and can stop with the same message. This comes from reading the code.

## Handling

### What afakt does

It stops before it makes a folder or a file. It doesn't use the working folder instead.

### What to do

1. Set `HOME` to the absolute path of your home folder where the command runs, such as in the settings of the service or in the script.
2. Use the same value as before. afakt looks for your workloads below it, so with another one, `list` doesn't show them.
3. On Linux, you can set the variables under [Cause](#cause) instead.

### Not built yet

Nobody has decided whether the message should list the variables that count on Linux besides `HOME`.
