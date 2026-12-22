---
base: main
draft: false
---

# fix(workload): close the macOS guest boot listener

## Why

The macOS supervisor must keep ownership of its host sockets while a guest runs. See [tbhb-dev/afakt#476](https://github.com/tbhb-dev/afakt/issues/476).

## Behavior change

The supervisor uses `github.com/Code-Hex/vz/v4` v4.0.0. The binding now duplicates descriptors for its Go connection and tracks listener cleanup, including pending connections. The supervisor closes the listening port when it accepts the first connection or the boot deadline expires. The accepted connection remains available to the RPC session. A failed session setup closes the connection.

## Deviations from the task

The new listener lifecycle tests exercise normal acceptance and timeout locally. The requested repeated guest connection test is outstanding.

## Verification

`TestAcceptGuest` and `TestAcceptGuestTimeout` passed.

The existing vz suite ran on a real VM using the published arm64 base, Alpine image and a workspace disk initialized through the guest preparation RPC. The earlier runs used an obsolete base or uninitialized workspace permissions.

```text
--- PASS: TestTrial (14.94s)
--- PASS: TestContract (11.10s)
--- PASS: TestCrash (4.72s)
PASS
--- PASS: TestRestart (8.59s)
--- PASS: TestReleaseFence (10.89s)
--- PASS: TestOpenEgressUnsupported (0.00s)
--- PASS: TestStaleDisks (0.00s)
PASS
ok  	go.tbhb.dev/afakt/internal/bootstrap/worker	50.579s
```
