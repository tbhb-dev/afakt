---
base: main
draft: false
---

# Add local workload lifecycle commands

## Why

Developers need to create, run commands in, and delete workloads on macOS without starting afakt services. [Issue #454](https://github.com/tbhb-dev/afakt/issues/454).

## Behavior change

The `afakt workload create --local`, `exec --local ID -- COMMAND`, and `delete --local ID` commands use the existing provider and signed supervisor. Create prints the workload ID. Subsequent commands discover the live workload, stream command output and preserve the guest exit status, or stop the supervisor and release its private state. Local state lives under `AFAKT_VM_ASSETS/local`. Commands require macOS and an installed sibling `afakt-workload` executable.

## Verification

- V1: Built the signed supervisor and CLI, used verified VM assets, ran `afakt workload create --local`, and confirmed that its supervisor remained alive after the CLI exited.
- V2: `afakt workload exec --local ID -- uname -a` printed the Linux 6.12.117+deb13-arm64 kernel line and exited zero. A command that exits 7 returned 7.
- V3: `afakt workload delete --local ID` stopped that supervisor and left the local state directory empty.
- Root command and linked binary tests cover flags, argument handling, streams, and exit status.
- Preflight: 24 of 25 affected tests passed on the prior head. Test-only lint findings were corrected in a follow-up commit; the final head is awaiting all required preflight results.

Issue: tbhb-dev/afakt#454
