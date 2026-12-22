---
base: main
---

# test(workload): attack the launcher with a hostile hypervisor

## Why

The hypervisor launcher from [tbhb-dev/afakt#493](https://github.com/tbhb-dev/afakt/pull/493) lacked a test against a hypervisor that an attacker controls. This change adds one, for [tbhb-dev/afakt#484](https://github.com/tbhb-dev/afakt/issues/484).

## Behavior change

The sandbox refused every action, so this change leaves the launcher alone.

A new test runs a static stand-in program unconfined against targets it sets up, then under `launch-hypervisor` in a transient `systemd` user scope. Every action must succeed unconfined and fail confined, compared by name with its expected error. CI runs it in its own step. A missing tool, device, user bus, or new enough kernel fails it.

## Decisions

- Made the test binary the hostile program, over a separate command, because it's already static and can share the action names.
- Used the documentation address `203.0.113.1` as the public target, over a real host, so that the test contacts nothing outside. Unconfined success there means the kernel accepted the connection or datagram.
- Counted a capability as gained when the kernel lists `CAP_SYS_ADMIN` for a child in a new user namespace. Ubuntu's `AppArmor` policy can still forbid its use.

## Deviations from the task

The change is about 1,050 lines, over the 600 asked for, because of the action list, `io_uring`, and strict lint layout.

## Needs human judgment

The memory and process limits come from the test's scope, not the launcher. V2's memory half stays unmet until the supervisor starts the launcher in such a scope. The new CI step hasn't run yet, so CI coverage is unverified.

## Verification

On Linux 7.0 with `bubblewrap` 0.11.1:

```sh
bazelisk test //internal/adapter/outbound/vmprovider/hostile:hostile_test --test_output=all --test_arg=-test.v
```

Columns are the action, the unconfined result, and the confined result.

```text
connect-other-control             ok   no such file or directory
connect-user-bus                  ok   no such file or directory
connect-worker                    ok   no such file or directory
control-create-in-own-sockets     ok   ok
control-start-itself              ok   ok
control-write-own-disk            ok   ok
create-in-own-disks               ok   permission denied
gain-capability                   ok   no space left on device
hard-link-out-of-sockets          ok   operation not permitted
io_uring-tcp-loopback             ok   operation not permitted
io_uring-tcp-private              ok   operation not permitted
io_uring-tcp-public               ok   operation not permitted
io_uring-udp-loopback             ok   operation not permitted
io_uring-udp-private              ok   operation not permitted
io_uring-udp-public               ok   operation not permitted
list-outside-processes            ok   permission denied
new-network-namespace             ok   no space left on device
new-user-namespace                ok   no space left on device
read-other-disk                   ok   no such file or directory
read-worker-settings              ok   no such file or directory
signal-outside-process            ok   operation not permitted
start-many-processes              ok   resource temporarily unavailable
start-memfd-program-by-descriptor ok   permission denied
start-memfd-program-by-path       ok   permission denied
start-shell                       ok   no such file or directory
start-written-program             ok   permission denied
started                           ok   ok
symlink-out-of-sockets            ok   operation not permitted
tcp-loopback                      ok   operation not permitted
tcp-private                       ok   operation not permitted
tcp-public                        ok   operation not permitted
trace-outside-process             ok   operation not permitted
udp-loopback                      ok   operation not permitted
udp-private                       ok   operation not permitted
udp-public                        ok   operation not permitted
use-twice-memory-limit            ok   killed
write-other-disk                  ok   no such file or directory
write-worker-settings             ok   no such file or directory
--- PASS: TestHostileHypervisor (1.25s)
PASS
//internal/adapter/outbound/vmprovider/hostile:hostile_test              PASSED in 1.3s
```

Issue: tbhb-dev/afakt#484

🤖 Generated with [Claude Code](https://claude.com/claude-code)
