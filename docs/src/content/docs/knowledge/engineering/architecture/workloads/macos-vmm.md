---
type: Architecture
title: Virtual machines on macOS
description: How afakt runs a workload's virtual machine on a Mac with Apple's Virtualization framework, how it confines its own processes, and what the Mac needs.
x-afakt-id: 01mag7aztxff6t5jjq2whjt8ve
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:16:24Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 23}
x-afakt-paths:
  - internal/driver/macos/vz/
  - internal/modules/workloads/internal/osdrivers/macos/vz/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/standard-folders.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/control-socket-path.yaml
    - ../../../../../../requirements/supervisor/create-keeps-running.yaml
    - ../../../../../../requirements/supervisor/no-machine-left-behind.yaml
    - ../../../../../../requirements/supervisor/repeated-connections.yaml
    - ../../../../../../constraints/macos-disk-name.yaml
    - ../../../../../../constraints/macos-disk-while-running.yaml
    - ../../../../../../constraints/macos-unix-socket-path.yaml
    - ../../../../../../constraints/macos-vm-entitlement.yaml
    - ../../../../../../constraints/macos-vm-in-vm.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Virtual machines on macOS

On a Mac, afakt runs each workload in a virtual machine of Apple's [Virtualization framework](https://developer.apple.com/documentation/virtualization). It's part of macOS, and an ordinary account can use it.

Apple runs each virtual machine in a process of its own and confines that process, so afakt only has to confine its own two. A hostile guest attacks the proxy first, because that reads everything the guest sends. To keep it from files and programs, macOS has one mechanism that works: a sandbox profile that denies by default.

This page covers what's special about macOS. [Supervision](supervision.md) explains the processes, and [VM hardening](vm-hardening.md) explains what the confinement has to stop. The pages for [Linux](linux-vmm.md) and [Windows](windows-vmm.md) have the same sections.

![The worker talks to afakt-workload through the control socket. afakt-workload runs under a sandbox profile of its own, and passes sockets and messages through a pipe to afakt-workload-proxy, which has a stricter profile and connects to the Internet and to the server. Through the Virtualization framework, afakt-workload starts the hypervisor process, which runs in Apple's sandbox. The guest in it connects over a socket of afakt-workload, which passes it on to the proxy. The hypervisor process reads and writes the disks in the workload's folder, and only afakt-workload writes the state files.](./macos-vmm.d2)

## Comparison

[VM hardening](vm-hardening.md#operating-systems) compares macOS, Linux, and Windows.

## Processes

| Process | Program | Started by |
| --- | --- | --- |
| Supervisor | `afakt-workload` | The worker |
| Proxy | `afakt-workload-proxy` | Supervisor |
| Hypervisor process | `com.apple.Virtualization.VirtualMachine`, part of macOS | macOS, when the supervisor creates the virtual machine |

Its driver, `vz`, fits the [interface that all three systems share](supervision.md#virtual-machine-drivers). If it can't run, the start fails with `vmm-unavailable` and a list of what's missing. There's no fallback to another hypervisor. As its version, the instance's status has the version of macOS.

- **The supervisor gets a session of its own** (proposed). It then stays when the command or the terminal that started it ends, and [when `launchd` stops the worker](supervision.md#start).
- **The proxy starts first, and then the supervisor confines itself.** In tests, a child of a supervisor that was already in its sandbox crashed at once. Nobody has found the cause. [Supervision](supervision.md) has the full order.
- **It works without a login at the screen.** In tests, virtual machines booted over SSH.

### Build and signature

- **The supervisor needs the entitlement** [`com.apple.security.virtualization`](https://developer.apple.com/documentation/bundleresources/entitlements/com.apple.security.virtualization). Without it, the framework refuses to create a virtual machine.
- **Both programs build with cgo on macOS.** The supervisor calls Apple's framework, and each of them calls `sandbox_init`. For the proxy, that's a proposal. `afakt` itself needs cgo too, for the keychain.
- **A release has a Developer ID signature and Apple's [notarization](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).** It signs `afakt` as `dev.tbhb.afakt`, `afakt-server` as `dev.tbhb.afakt-server`, `afakt-worker` as `dev.tbhb.afakt-worker`, `afakt-workload` as `dev.tbhb.afakt-workload`, and `afaktup` as `dev.tbhb.afaktup`, each with the [hardened runtime](https://developer.apple.com/documentation/security/hardened-runtime). `afakt` and `afakt-workload` get the entitlement. `afakt-server`, `afakt-worker`, and `afaktup` don't. Until [the new programs](../../../rfcs/0018-module-layout/index.md) replace these, a release also has `af-next`, `afakt-next`, `afakt-server-next`, `afakt-worker-next`, `afakt-workload-next`, `afakt-workload-proxy-next`, and `afaktup-next`, each signed the same way as `dev.tbhb.` and its name. Of them, only `afakt-workload-next` gets the entitlement. A local build has an ad hoc signature. Nobody has combined the profiles with the hardened runtime yet, so test that with the profiles.

## Confinement

### Hypervisor process

Apple starts one for each virtual machine, in a sandbox that denies by default. Apple doesn't document its rules, and can change them. afakt can't change them, and relies only on the process being separate. In a test with two virtual machines, each process was in such a sandbox. Nobody has attacked it from inside for afakt, so its strength is [an assumption](../../security/assumptions/virtual-machine-process-sandbox.md).

The virtual machine gets a short list of devices, so there's little to attack. [Boot](#boot) has that list. A network interface and shared folders aren't among them.

### Proxy

The sandbox around the proxy comes in a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) than the two processes. The proxy applies this profile to itself with `sandbox_init`. It does so once it has its pipe and sockets, and before it reads the first byte from the guest.

```scheme
(version 1)
(deny default)
(deny process-info*)
(allow process-info* (target self))
(deny sysctl-read)
(allow signal (target self))
(allow network-outbound
  (require-all (remote tcp) (socket-protocol IPPROTO_TCP))
  (require-all (remote udp) (socket-protocol IPPROTO_UDP)))
(deny network-outbound (remote ip "localhost:*"))
```

- **The proxy may connect over TCP and UDP only.** Files, programs, other processes, Unix sockets, Mach services, and listeners stay refused. A [trial on macOS](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design) ran this profile, line for line, with a program that had an ad hoc signature. Nobody has tried it with a Developer ID or notarized. In the trial, the profile refused every try of a hostile program at files, programs, other processes, Unix sockets, and Mach services.
- **A rule for IP as a whole, `(remote ip)`, also allowed a ping** in the trial. Naming TCP and UDP isn't enough either. `(remote ip)` and `(remote udp)` each also allowed outgoing Internet Control Messages (ICMP), and ICMPv6. With `(remote ip)`, 20 tries raised the host's count of answered pings by 20. With this profile, they raised it by 0.
- **The last rule refuses the Mac's loopback and its own addresses,** which afakt refuses to a guest anyway. In the trial, over TCP and UDP, it refused `127.0.0.1`, `::1`, and the Mac's own addresses. The proxy then can't dial a server on the same Mac, and the [supervisor opens that connection](../../../rfcs/0019-workload-trust-boundary/processes.md#the-socket-of-the-proxy-server-connection). It has to follow the rules that allow. After `(allow network-outbound (remote ip))`, the same rule had no effect in the trial and gave no error, and nobody knows why. Whoever changes the rules above it has to try the loopback again.
- **A name server on the Mac is the one exception.** The proxy has to reach each name server that the supervisor names, or a Mac with a local resolver can't look up a name. For one on loopback or at an address of the Mac, a rule after the last one allows its port over TCP and over UDP. A profile takes only `*` or `localhost` as a host, so the rule allows that port at every address of the Mac. A test on macOS 27.2 reaches such a server, and no other port of loopback.
- **The build has to set [`x509usefallbackroots=1`](../../../rfcs/0019-workload-trust-boundary/processes.md#before-the-proxy-locks-itself-in).** Otherwise, Go asks a service of the system for the authorities, and the profile refuses that.
- **`(deny default)` isn't enough.** It still lets a process list the others and look up their paths. The lines on `process-info*` close that.
- **`sysctl-read` has to be off.** It returns the arguments and the environment of every process of the same user. Go needs it only while it starts, before the profile applies.
- **Secrets never go into arguments or the environment.** Other programs of the user can read those, whatever this profile says.

The supervisor starts the proxy with a **memory limit** of 256 MiB, through `taskpolicy -m`. macOS then ends the proxy if it uses more. Nobody has checked yet whether Apple documents the interface behind that tool. Threads have no limit, because `ulimit -u` counts all processes of the account. That's an accepted gap. In a test with 1,000 threads, timers in other programs were 1 ms late at most.

**The proxy tests its sandbox.** Before it reports that it's ready, it tries to open a file and to read the process list. Then it tries to start a program. If any of that works, it exits, and no virtual machine starts.

### Supervisor

This profile has parameters:

| Parameter | Folder or file |
| --- | --- |
| `@WL@` | The workload's folder, with its disks, configuration, and logs |
| `@SOCK@` | The folder of its control socket (proposed) |
| `@SERVER@` | The Unix socket of an afakt server on the same Mac (proposed) |
| `@ASSETS@` | Kernel and images |
| `@CACHE@` | The user's cache folder |

```scheme
(version 1)
(deny default)
(allow sysctl-read)
(allow signal (target same-sandbox))
(allow signal (target children))
(deny process-info*)
(allow process-info* (target self))
(allow file-read-metadata)
(allow file-read* (subpath "/System") (subpath "/usr/lib") (subpath "/usr/share")
  (literal "/private/etc/hosts") (literal "/private/etc/resolv.conf") (literal "/private/var/run/resolv.conf")
  (literal "/dev/urandom") (literal "/dev/random") (literal "/dev/null"))
(allow file-read* file-write* (subpath "@WL@"))
(allow file-read* (subpath "@ASSETS@"))
(allow file-issue-extension (subpath "@WL@") (subpath "@ASSETS@"))
(allow mach-lookup (global-name "com.apple.Virtualization.VirtualMachine")
  (xpc-service-name "com.apple.Virtualization.VirtualMachine")
  (global-name "com.apple.dnssd.service") (global-name "com.apple.bsd.dirhelper"))
(allow file-read* file-write* (subpath "@CACHE@/com.apple.Virtualization"))
(allow network-outbound (remote ip) (literal "/private/var/run/mDNSResponder"))
(allow file-read* file-write* (subpath "@SOCK@"))
(allow network-bind network-inbound (subpath "@SOCK@"))
(allow network-outbound (literal "@SERVER@"))
```

- **`file-issue-extension`** lets the framework pass the files on to the hypervisor process.
- **`(target children)`** lets the supervisor end the proxy. Without it, the proxy ran on in 6 of 6 tries.
- **The last three rules are untested as written.** The tests had the control socket in `@WL@`, and no server.
- **The supervisor only needs the server** by its socket or its address. The line with `remote ip` still allows every address, and nobody has written a narrower one yet. The proxy makes all other connections, and checks the network rules and addresses itself.

### The interface behind it

**Apple has deprecated `sandbox_init`,** and has never documented the language of the profiles. Chromium [relies on the same language](https://chromium.googlesource.com/chromium/src/+/HEAD/sandbox/mac/seatbelt_sandbox_design.md) for its own processes.

Apple's documented alternative is the [App Sandbox](https://developer.apple.com/documentation/security/app-sandbox). It's too weak for the proxy. In tests, a hostile program inside it started a shell, read the supervisor's arguments and environment, reached the system's security service, and read files of another workload. All programs with one App Sandbox identity share one folder there. A profile also can't combine with the App Sandbox because `sandbox_init` fails within the App Sandbox.

| If Apple | Then | What notices |
| --- | --- | --- |
| Removes the call | The proxy can't lock itself in, and no virtual machine starts | The start |
| Changes what a rule means | A gap can open | The proxy's own test, and a test in CI |
| Makes a rule stricter | The proxy or the virtual machine doesn't start | A boot test in CI |

**afakt has no fallback for this.** When the profile stops working, workloads stop on that Mac. For that reason, a hostile program tries to break out in CI on each supported version of macOS. A worker accepts a new version only after that test has passed. The test should also run on Apple's test versions, so that a change doesn't come as a surprise.

## Boot

The driver configures the framework with these parts:

| Part | Class | Setting |
| --- | --- | --- |
| Boot loader | [`VZLinuxBootLoader`](https://developer.apple.com/documentation/virtualization/vzlinuxbootloader) | Kernel, `initrd`, and command line with `console=hvc0` |
| Boot disks | [`VZVirtioBlockDeviceConfiguration`](https://developer.apple.com/documentation/virtualization/vzvirtioblockdeviceconfiguration) | One for each disk, with its identifier. The [synchronization mode](https://developer.apple.com/documentation/virtualization/vzdiskimagesynchronizationmode) is `full`, so that a flush in the guest gets to the drive. The [caching mode](https://developer.apple.com/documentation/virtualization/vzdiskimagecachingmode) is `cached`, because other modes damaged the guest's memory on an M1 Mac with macOS 27.2 |
| Connection | [`VZVirtioSocketDevice`](https://developer.apple.com/documentation/virtualization/vzvirtiosocketdevice) | One |
| Console (proposed) | `VZVirtioConsoleDeviceSerialPortConfiguration` | Output to a file with a size limit |
| Random numbers | `VZVirtioEntropyDeviceConfiguration` | One |

- **The kernel** is afakt's own, from the target `vz-arm64`. [VM images](vm-images.md) covers how afakt builds it.
- **A reboot in the guest restarts the virtual machine in place.** The framework has no option against that. The connection to the guest breaks, though. When the guest comes back, it has another boot ID, and the supervisor destroys the virtual machine (proposed). [Supervision](supervision.md#unresponsive-guest) has the rule. Nobody has checked whether the framework reports such a restart itself.
- **Virtual machines in the guest don't work.** Apple supports them [from the M3 chip on](https://developer.apple.com/documentation/virtualization/vzgenericplatformconfiguration/isnestedvirtualizationsupported), but afakt's kernel for macOS doesn't contain a hypervisor.

## Disks

[VM disks](vm-disks.md) lists the disks, their sizes, and how the host makes them. On macOS:

- **Each disk is a raw file.** The guest finds it by its [identifier](https://developer.apple.com/documentation/virtualization/vzvirtioblockdeviceconfiguration/blockdeviceidentifier), `afakt-` and the name of the disk. Apple allows 20 bytes for that, so a name has up to 14 characters.
- **A copy is a [clone](https://developer.apple.com/documentation/foundation/about-apple-file-system),** which shares its blocks with the original until one of them changes. Cloning 1 GB took 0.2 ms. Apple File System (APFS) can do this, and only within one volume. afakt needs it, and refuses other file systems.
- **A disk that joins a running virtual machine is a USB device,** through [`VZUSBMassStorageDevice`](https://developer.apple.com/documentation/virtualization/vzusbmassstoragedevice). That needs macOS 15. It took 1,334 ms for each disk, compared to 13 ms for a disk at boot. The guest gets a USB location for it and not a serial number.
- **afakt attaches all disks at boot** (proposed). Over USB, four disks would add over 5 seconds to each boot. The toolbox for `debug` is among them. The one exception is another image for [`debug --image`](command-execution.md#debug-containers), which nobody knows in advance. It arrives over USB, so it needs macOS 15.
- **Deleted files don't give their space back** in tests so far. Nobody knows yet whether the framework passes on the guest's discards. Deleting the workload frees everything.
- **The framework's network disks aren't an option.** In a test, 4 of 6 attempts worked.

## Connection to the guest

The guest always connects to the host. The supervisor listens on vsock port 29173 of the virtual machine's [socket device](https://developer.apple.com/documentation/virtualization/vzvirtiosocketdevice), and gets each connection from the framework as an object. Other processes of the host can't reach that port.

- **The supervisor sends the proxy a copy of the connection's file descriptor,** and reads nothing from it. The object owns the socket. Until the instance ends, the supervisor keeps the object.
- **At most 4 connections wait to authenticate at a time** (proposed). The supervisor accepts every connection at once and closes any above that limit. This way, the library never keeps a connection that nobody takes. afakt uses the Go library [`Code-Hex/vz`](https://github.com/Code-Hex/vz). It leaks a socket for each connection that it accepts and nobody takes. A guest that dials in a loop could use up the supervisor's descriptors.
- **Use version 4 of that library,** never version 3. The old one closed a descriptor twice. The second close could hit the control socket, and the supervisor then stopped answering. In a test, 6 of 240 rounds hung that way, and none of 240 with version 4.

## Folders

| Folder | Contents |
| --- | --- |
| `~/Library/Application Support/dev.afakt/` | Configuration, and the templates of the disks |
| `state/ID/` in that folder | Disks and configuration for one workload, along with the logs of its main processes |
| `~/Library/Caches/dev.afakt/` | Downloaded images and kernels |
| `~/Library/Logs/dev.afakt/` | One log for each supervisor, and the last 5 of failed starts |
| `/Library/Application Support/dev.afakt/config.toml` | Configuration for all users |
| `afakt/ID/` in the user's folder for temporary files | The control socket of a workload |

- **These follow [Apple's rules for folders](https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemOverview/FileSystemOverview.html).** afakt ignores variables such as `XDG_DATA_HOME` on macOS.
- **The folder for sockets** comes from `confstr` with `_CS_DARWIN_USER_TEMP_DIR`, and not from `TMPDIR`, which a shell can change. Go refuses a socket's path of more than 103 bytes, and a long user name would make it too long in `Application Support`. If macOS cleans up the socket, the supervisor creates it again. Both folders, `afakt/` and `ID/`, have to belong to the user and have mode `0700`. Otherwise, the supervisor doesn't open the socket.

## Pause and end

| Action | How | Longest time in tests |
| --- | --- | --- |
| Pause | A call to the framework | 6.5 ms |
| Destroy | A call to the framework | 11 ms |
| Power off in the guest | The framework reports the new state | Not measured |
| The supervisor crashes | macOS ends the hypervisor process | 8 ms |

**The proxy can run on.** macOS sends a process no signal when its parent ends. A normal proxy exits when its pipe closes. A compromised one could stay, use the CPU and the network, and keep the workload's credentials. One that hangs can run on too. The worker looks for such processes and kills them, so it has to know the proxy's process ID.

## Host requirements

| Need | Reason | Set up by |
| --- | --- | --- |
| A Mac with Apple silicon | afakt's kernel for macOS is `arm64` only | Owner of the Mac |
| macOS 27.0 or later | It's the oldest version that afakt supports, and afakt builds its programs for it | Owner of the Mac |
| APFS | Clones | macOS, by default |

An administrator has nothing to do. For CI, though, that Mac has to be a real one, because the framework doesn't work in virtual machines such as GitHub's own [macOS runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners).

### Checks

`afakt-workload check` tests the Mac:

| # | Check | Message if it fails |
| --- | --- | --- |
| 1 | The framework says that virtual machines are possible | `this Mac can't run virtual machines` |
| 2 | The version of macOS is on the list of tested ones | `macOS VERSION isn't supported` |
| 3 | `sandbox_init` accepts both profiles, and the proxy's own test passes | The step that failed |
| 4 | The folder is on APFS | `the folder isn't on APFS` |

The list is a proposal. If one check fails, this Mac can't run virtual machines. The worker checks when it starts, and `afakt doctor` prints the result.

## When something fails

[Supervision](supervision.md) has the general rules. On macOS, these come on top:

| Failure | Result |
| --- | --- |
| A profile doesn't apply | No virtual machine starts. There's no weaker mode |
| The proxy goes over its memory limit | macOS kills it, and the supervisor destroys the virtual machine |
| The hypervisor process crashes | The framework reports it. The supervisor records the reason and exits |
| The supervisor crashes | The virtual machine ends with it. The proxy can run on |
| The supervisor doesn't answer | The worker kills it after 1 second. On macOS, that ends the virtual machine too |

## What it doesn't stop

- **Other programs of the same user.** They can open the workload's folder and disks, because macOS separates accounts and not programs. The threat model assumes [trusted computers and accounts](../../security/assumptions/trusted-computers.md).
- **A flaw in Apple's process or its sandbox.** afakt has no layer of its own around it.
- **A change in macOS that nobody notices.** The tests reduce this risk and don't remove it.
- **Load.** A compromised proxy can start threads, and a virtual machine can use its CPUs and fill its disks.
- **A compromised proxy's connections.** It has a network and the workload's credentials.

The isolation level is `full`, because the system confines each virtual machine by itself.

## Tests that have to pass

[VM hardening](vm-hardening.md#tests) has the tests for all systems. On macOS, these come before anyone relies on a destroy or a quarantine:

- **The guest connects and disconnects without a pause,** in 1,500 rounds, and each destroy and quarantine arrives. An earlier fault showed up in about 3 of 480 rounds. It also disappeared once without a fix, so this test only counts together with the known cause.
- **The worker ends a supervisor that hangs** within its 1 second, in 20 of 20 tries. That destroys the virtual machine and doesn't leave anything paused.
- **A new worker takes over the supervisor** after `launchd` has stopped the old one, in 10 of 10 tries.

The hostile program's first run without a sandbox can't use `/usr/bin/open` and `launchctl submit`, because they fail unless somebody has signed in at the screen.

### Not tested yet

- a supervisor with a virtual machine, when `launchd` stops the worker
- the profiles with a Developer ID signature and the hardened runtime
- the proxy's own test
- a disk that joins while the supervisor is in its sandbox
- an address of Internet Protocol version 6 (IPv6) against the [built-in deny list](network-egress.md#built-in-deny-list)
- a proxy that ignores its closed pipe and keeps running after its supervisor stops
- a system service as the parent, without any login
- any version of macOS other than 27.2

## In the first iteration

On `main`, the first iteration is `--local`, and it starts on macOS. [How local workloads work](../../../../manual/explanation/workloads/index.md) describes it.

- **There's no proxy.** The supervisor reads the guest's messages itself.
- **The supervisor has no sandbox** until the code contains the profiles. A guest that takes it over has the rights of your account.
- **Each virtual machine has 4 virtual CPUs and 6 GiB of memory.** Nobody can change that yet.
- **Disks only attach at boot.** A pause and a console don't exist yet.
- **The folders are those in [Folders](#folders),** and `ID` in them is a hash of the workload's ID. The variable `AFAKT_STORAGE_ASSETS` or the setting `storage.assets` can name another folder for the disks and the downloads. The workloads and the logs of their supervisors are then in `local/` below it, and the control socket stays in its place.
- **The guest signs in once.** The supervisor closes the port right after that. If the session ends, so does the virtual machine.

## Open questions

- **Do all disks attach at boot?** Recommendation: yes. macOS then has no virtual machines that boot in advance, as [VM disks](vm-disks.md) explains.
- **How does the guest connect again without a leak?** Recommendation: accept each connection at once, and close all above the limit. A test has to show that the library then doesn't leak anything. A fix in the library would be better, and wouldn't change the design.
