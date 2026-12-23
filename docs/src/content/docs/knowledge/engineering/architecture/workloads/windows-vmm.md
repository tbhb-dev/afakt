---
type: Architecture
title: Virtual machines on Windows
description: How afakt runs a workload's virtual machine on Windows with the Host Compute Service, which rights that takes now and later, and what the computer needs.
x-afakt-id: 01mag7azv4e8ks4pj72k41e9yk
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:22:42Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T03:22:42Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Virtual machines on Windows

On Windows, afakt runs each workload in a virtual machine of Hyper-V, through the [Host Compute Service](https://learn.microsoft.com/en-us/virtualization/api/hcs/overview) (HCS). This part of Windows also starts the virtual machines of containers. It takes a JSON document that describes the machine, and works without Hyper-V Manager.

Windows runs each virtual machine in a process with an account of its own, so one can't reach the files of another. The difficulty is on the other side. HCS doesn't distinguish between callers. Whoever may use it controls every virtual machine on the computer.

> **The first iteration accepts that.** It works for accounts in the Hyper-V Administrators group. Membership in effect gives an account every virtual machine and every file on the computer. Treat a member like an administrator. A small service replaces the group later, and the user's account then doesn't need such rights.

This page covers what's special about Windows. [Supervision](supervision.md) explains the processes, and [Virtual machine hardening](vm-hardening.md) explains what the confinement has to stop. The pages for [macOS](macos-vmm.md) and [Linux](linux-vmm.md) have the same sections.

![The worker, or the afakt command for a local workload, talks to afakt-workload through the control socket. afakt-workload exchanges bytes through pipes with afakt-workload-proxy, which runs in a sandbox and a job object. In the first iteration, afakt-workload calls the Host Compute Service itself, through membership of the group. Later, it sends a verb and a workload ID to afakt's service, and that sends the whole configuration to the Host Compute Service. The Host Compute Service starts vmwp.exe under an account for this one virtual machine. The guest in it connects to afakt-workload over a Hyper-V socket.](./windows-vmm.d2)

## Comparison

| Subject | macOS | Linux | Windows |
| --- | --- | --- | --- |
| Architecture | `arm64` | `amd64` | `amd64` |
| Hypervisor | Virtualization framework | `cloud-hypervisor` | Host Compute Service |
| Name of the driver | `vz` | `cloud-hypervisor` | `hcs` |
| Hypervisor process | Apple's, one for each virtual machine | Comes with afakt, one for each | `vmwp.exe`, one for each |
| What confines it | Apple's sandbox | `bubblewrap`, Landlock, and seccomp, set up by afakt | An account for each virtual machine |
| Isolation level | `full` | `shared user` | `Hyper-V group` at first, later `full` |
| What confines the proxy | A sandbox profile | A seccomp allow list and Landlock | A less privileged AppContainer and a job object |
| What confines the supervisor | A sandbox profile | Limits on memory and tasks | Nothing at first, later an account without rights |
| Memory limit for the hypervisor process | None | The guest's memory and 256 MiB | None |
| The guest connects to | A socket object of the framework | A Unix socket | A Hyper-V socket |
| Disk file | Raw | Raw | Raw, with the footer of a Virtual Hard Disk (VHD) |
| The guest finds a disk by | Serial number | Serial number | Number on the controller |
| Copy of a disk | Clone | Clone, or a copy without holes | Clone on ReFS, or a copy without holes |
| Adding a disk while running | 1,334 ms, over USB | 106 ms at most | 53 ms |
| Pause | 6.5 ms at most | 1.2 ms at most | 11 ms at most, and it cuts the connection |
| Destroy | 11 ms at most | 76 ms at most | 31 ms at most |
| End after a crash of the supervisor | 8 ms | 90 ms at most | 34 ms at most |
| Work for an administrator | None | One time, for `bubblewrap`, `/dev/kvm`, and lingering | One time, for Hyper-V and the group, and later the service |
| Biggest gap | Apple can change the sandbox interface at any time | The virtual machines share one user | At first, the account controls every virtual machine and file |

## Processes

| Process | Program | Started by |
| --- | --- | --- |
| Supervisor | `afakt-workload` | A short-lived program that the worker or `afakt` starts, and that exits at once |
| Proxy | `afakt-workload-proxy` | Supervisor |
| Hypervisor process | `vmwp.exe`, part of Windows | HCS |
| afakt's service, later | No name yet | Windows, at boot |

Its driver, `hcs`, fits the [interface that all three systems share](supervision.md#virtual-machine-drivers). If it can't run, the start fails with `vmm-unavailable` and a list of what's missing. There's no fallback to another hypervisor. As its version, the workload's status has the build of Windows.

- **The short-lived program is necessary** because a service manager can end all children of a service when it stops. A supervisor whose parent has already exited isn't one of them.
- **The driver calls `computecore.dll` directly.** Microsoft's Go library [`hcsshim`](https://github.com/microsoft/hcsshim) has the same calls in a package that other modules can't import. [`go-winio`](https://github.com/microsoft/go-winio) provides the Hyper-V socket and the named pipe.
- **Windows has no gentle signal** for a process. A stop always goes through the control socket.

## Confinement

### Hypervisor process

HCS starts one `vmwp.exe` for each virtual machine, under the account `NT VIRTUAL MACHINE\` and the ID of the machine. In a test with two of them, neither could open the other's disks. Nobody has tested an attack from inside.

**Each file needs a grant.** Before the start, the supervisor calls [`HcsGrantVmAccess`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsgrantvmaccess) for the kernel, the `initrd`, and every disk. This call changes the access list of the file itself.

- **The grant gives full control and stays on the file.** At the termination, the supervisor takes it back with [`HcsRevokeVmAccess`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsrevokevmaccess).
- **Workloads never share a file.** Otherwise, a compromised `vmwp.exe` could replace the kernel for the next one. Each workload gets copies of its own, even of the kernel. For the read-only disks, that's a proposal. macOS and Linux share those between workloads. A hard link isn't a copy in this sense.
- **Never grant access to the group `NT VIRTUAL MACHINE\Virtual Machines`.** It contains every one of them, whichever account started it.
- **Never share a folder of the host with the guest.** HCS can do that over the Plan 9 protocol. It then reads the folder with its own rights and not with those of the caller.

### Proxy

The proxy runs in a [less privileged AppContainer](https://learn.microsoft.com/en-us/windows/win32/secauthz/implementing-an-appcontainer), the strictest sandbox that Windows offers to programs. An ordinary AppContainer isn't enough. In a test, a program in one could still open sockets with direct calls to the network driver, although no data got through. The supervisor sets the sandbox up when it starts the proxy:

| Part | Setting |
| --- | --- |
| AppContainer | A profile for this workload alone, without capabilities, and with [`PROC_THREAD_ATTRIBUTE_ALL_APPLICATION_PACKAGES_POLICY`](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute) set to opt out. That makes it a less privileged one |
| Child processes | Not allowed |
| `win32k` system calls | Off. The graphics part of the kernel is a common target of attacks |
| Handles | An explicit list with the pipes |
| [Job object](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) | One process, 256 MiB of memory, and the end of the process when the job's handle closes |

This has consequences for the proxy's code:

- **Windows sockets don't work,** because `WSAStartup` fails in there. The proxy needs its own `net.Conn` over `ReadFile` and `WriteFile`.
- **Functions that load `ole32.dll` crash.** In Go, `windows.GUIDFromString` is one.
- **The supervisor copies bytes, and never passes a socket.** From inside the sandbox, a test program disconnected such a socket and connected it to another address.
- **Threads have no limit,** because a job object doesn't offer one. A program with 1,000 threads didn't slow others down.

**The sandbox also closes HCS to the proxy.** A test program asked HCS to list, open, and end virtual machines. HCS refused it from inside the sandbox, even though a member of the group had started it. Without the service, that refusal is all that separates a compromised proxy from every other virtual machine. CI repeats the test with the real proxy.

**The proxy tests its sandbox** (proposed), as on macOS. Before it reports that it's ready, it tries to open a file and to start a program. Then it tries to connect to the loopback address. If any of that works, it exits, and no virtual machine starts.

### Supervisor

With the service, the supervisor runs under an ordinary account that has no rights over virtual machines. In the first iteration, it has the rights of the group.

### Rights of the group

**HCS has only one right, and it covers everything.** To open a virtual machine, a program has to ask for [all rights](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsopencomputesystem), and when it creates one, it can't pass an access list. Whoever can control one machine can control them all.

Microsoft describes the members as having [complete and unrestricted access to all the features in Hyper-V](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups). Tests with an ordinary account in this group showed what that means:

| What a member can do | Tested |
| --- | --- |
| Create, start, pause, and end virtual machines, and add and remove disks, without an elevated shell | Yes |
| Pause, change, and end the machines of other accounts | Yes |
| Save the memory of another account's machine to a file, and find secrets in it | Yes |
| Read a file, and create one, in a folder that the account can't open. A virtual machine with a shared folder does it | Yes |
| Attach a file that the account can't open as a disk | Yes. Windows refused it |
| The same with any file on the computer, and through that become an administrator | Not tried, but it follows |
| Reach the virtual machine of the Windows Subsystem for Linux | Not tried, but it follows |

**This applies to every program of that person,** and not to afakt alone. For that reason, only `--local` may use the group. A worker waits for the service.

At the first start, `afakt` warns that the account controls every virtual machine, and in effect any file on the computer. It prints the isolation level `Hyper-V group` at each start.

### The service

A small Windows service takes over what needs rights. It runs as [LocalSystem](https://learn.microsoft.com/en-us/windows/win32/services/localsystem-account), creates, pauses, and destroys virtual machines, and answers to one account.

**A request is a verb and a workload ID.** The verbs are `create`, `pause`, `stop`, and `status`. The caller can't send a path or a setting, because the service chooses those and writes the whole document for HCS. It copies the kernel from a folder that only an administrator can write to.

| Rule | Reason |
| --- | --- |
| The caller's account comes first, before the service reads a byte | Silent callers blocked a prototype that read first for 6 seconds |
| A request has 256 bytes at most | There's little to parse |
| Each virtual machine belongs to the supervisor process that asked. When that process exits, the service destroys the machine | A virtual machine never runs without its supervisor |
| The list of machines is on disk, where only the service can write | After a restart, it takes the virtual machines back |

**It refuses** other accounts, programs that aren't the installed supervisor, unknown verbs and extra fields, a wrong ID or size, a second machine with the same ID, more machines than allowed, and requests about a machine of another process. The check of the program is no protection by itself, because the account can start the real one. What protects is the account and the proxy's sandbox.

**Installation** (proposed) is one step for an administrator. It checks the signature of the release and puts the program into a folder that only administrators can write to. Windows itself shows the program as unsigned, because afakt has no Windows signature for now. The administrator also chooses the account that may call the service. An update is the same step again, because the service never updates itself. While its protocol version differs from the supervisor's, running workloads continue and new ones don't start. Each request gets a line in the Windows event log, refused ones too. It has the caller's account, process, and program, the verb, the ID, and the result.

A prototype on Windows created, paused, and destroyed virtual machines, and worked on after its own restart. The refusals and the tie to the supervisor have only run in a prototype on Linux.

### Elevated shells

`afakt` refuses to start a workload from an administrator's shell, because the supervisor would inherit those rights. For throwaway machines and CI, the variable `AFAKT_ALLOW_ELEVATED=1` lifts that. Only `create` reads it. `run`, `exec`, `shell`, and `logs` show text from the guest, so they always refuse. There's no flag for it, and a worker ignores the variable. The level is then `elevated`, and `afakt` prints it at each start.

## Boot

The supervisor sends HCS this document. The [schema](https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference) describes the fields.

```json
{
  "SchemaVersion": {"Major": 2, "Minor": 1},
  "Owner": "afakt",
  "ShouldTerminateOnLastHandleClosed": true,
  "VirtualMachine": {
    "StopOnReset": true,
    "Chipset": {
      "LinuxKernelDirect": {
        "KernelFilePath": "C:\\…\\kernel",
        "InitRdPath": "C:\\…\\initrd",
        "KernelCmdLine": "console=ttyS0 afakt.luns=base,scratch,work …"
      }
    },
    "ComputeTopology": {
      "Memory": {"SizeInMB": 6144, "AllowOvercommit": true},
      "Processor": {"Count": 4}
    },
    "Devices": {
      "Scsi": {"0": {"Attachments": {
        "0": {"Type": "VirtualDisk", "Path": "C:\\…\\base.vhd", "ReadOnly": true}
      }}},
      "ComPorts": {"0": {"NamedPipe": "\\\\.\\pipe\\afakt-…"}},
      "HvSocket": {"HvSocketConfig": {
        "DefaultBindSecurityDescriptor": "D:P(A;;FA;;;ACCOUNT_SID)",
        "DefaultConnectSecurityDescriptor": "D:P(A;;FA;;;ACCOUNT_SID)"
      }}
    }
  }
}
```

| Field | Reason |
| --- | --- |
| `ShouldTerminateOnLastHandleClosed` | The virtual machine ends when the supervisor does. Only the supervisor may hold a handle. With a second one open elsewhere, the machine would run on. Without the setting, it runs on in any case |
| `StopOnReset` | A reboot in the guest ends the virtual machine |
| `ComPorts` | The console goes through a named pipe to a file with a size limit. Besides the account, the pipe admits `S-1-5-83-0`, the group of all virtual machines, because `vmwp.exe` opens it |
| `HvSocketConfig` | Only this account can listen for the guest. The document allows it, so the usual [entry in the registry](https://learn.microsoft.com/en-us/virtualization/hyper-v-on-windows/user-guide/make-integration-service) isn't necessary |

- **Leave `AllowWildcardBinds` off.** With it, any account on the computer could take the guest's connection, even though the access list names one account. The list also has to name the account itself. One with only `SYSTEM` and the administrators refused the supervisor.
- **The kernel** is afakt's own, from the target `hyperv-amd64`, as an uncompressed `vmlinux` file. It can't be the same kernel as on Linux hosts, because the guest's drivers for the two kinds of socket conflict. [Virtual machine images](vm-images.md) covers how afakt builds it.

## Disks

[Virtual machine disks](vm-disks.md) lists the disks, their sizes, and how the host makes them. On Windows:

- **Each disk is a raw file with 512 more bytes at its end.** This footer turns it into a [fixed VHD](https://learn.microsoft.com/en-us/windows/win32/vstor/about-vhd), and the file has to have the extension `.vhd`. When a workspace moves to another system, the worker cuts the footer off. In the other direction, it adds one.
- **The guest finds a disk by its number** on the virtual disk controller, the logical unit number. Hyper-V disks have no serial number that the host could choose. The argument `afakt.luns=` on the kernel's command line lists the names in the order of their numbers.
- **A copy shares its blocks** with the original on [ReFS](https://learn.microsoft.com/en-us/windows-server/storage/refs/block-cloning). On other file systems, afakt copies only the parts with data.
- **A disk can join a running virtual machine** within 53 ms, through [`HcsModifyComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsmodifycomputesystem). A machine that boots before anyone asks for it keeps a number free for each disk that comes later.

## Connection to the guest

The guest always connects to the host. It uses vsock, which Hyper-V turns into a [Hyper-V socket](https://learn.microsoft.com/en-us/virtualization/hyper-v-on-windows/user-guide/make-integration-service). The address on the host has two parts:

| Part | Value |
| --- | --- |
| Machine | The `RuntimeId` from the properties of the virtual machine. Read it after creating the machine |
| Service | The port in a fixed pattern. Port 29173 is `000071f5-facb-11e6-bd58-64006a7986d3` |

- **The supervisor listens between creating the machine and starting it.** Before, there's no address, and later, the guest could already be there.
- **A pause cuts the connection.** The supervisor remembers that it paused, and doesn't take this for a dead guest. Once the machine ran again, the guest connected within 101 ms, in 5 of 5 tries. HCS has an option to keep the connection, but it didn't work.

## Folders

| Folder | Contents |
| --- | --- |
| `%LOCALAPPDATA%\afakt\` | Disks, with `state\`, `logs\`, and `cache\` |
| `%APPDATA%\afakt\` | Configuration |
| `%ProgramData%\afakt\` | Files of services |

- **The paths come from [`SHGetKnownFolderPath`](https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shgetknownfolderpath),** and not from the variables, which a program can change. afakt ignores variables such as `XDG_DATA_HOME` on Windows.
- **Only the account and SYSTEM can open the folder.** Its access list is `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;ACCOUNT_SID)`, and inheritance from the folder above is off. The supervisor checks that at each start.
- **The control socket is a named pipe** with an access list for the same account. Set the list explicitly, because nobody has tested the default.
- **The lock file is open without sharing.** A second process can't open it until the first one exits.

## Pause and end

| Action | How | Longest time in tests |
| --- | --- | --- |
| Pause | [`HcsPauseComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcspausecomputesystem) | 11 ms |
| Destroy | [`HcsTerminateComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsterminatecomputesystem) | 31 ms |
| Power off in the guest | [`HcsWaitForComputeSystemExit`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcswaitforcomputesystemexit) returns | Not measured |
| The supervisor crashes | HCS closes the last handle. Later, the service sees the exit | 34 ms with the handle, in 10 of 10 tries |

**`HcsShutDownComputeSystem` doesn't work** for these machines. For a clean end, the guest agent gets a request to shut down, and the supervisor destroys the machine afterwards.

## Host requirements

| Need | Reason | Set up by |
| --- | --- | --- |
| Windows 10 or 11, Pro or Enterprise, on amd64 | The Home editions [don't have Hyper-V](https://learn.microsoft.com/en-us/windows-server/virtualization/hyper-v/get-started/install-hyper-v) | Owner of the computer |
| Hyper-V turned on | The tests ran with it. Whether the smaller feature Virtual Machine Platform is enough is untested | An administrator, once, with a restart |
| First iteration: membership of the group | The right to use HCS | An administrator, once |
| Later: afakt's service | The same | An administrator, at each version |

In an administrator's PowerShell:

```powershell
Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V -All
Add-LocalGroupMember -SID S-1-5-32-578 -Member "DOMAIN\name"
```

**Sign out and in again afterwards.** Windows [puts the groups into the access token](https://learn.microsoft.com/en-us/windows/win32/secauthz/access-tokens) when the user signs in. The command uses the group's [fixed ID](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-dtyp/81d92bba-d22b-4a8c-908a-554ab29148ab), because the name of the group depends on the language of Windows.

### Checks

`afakt-workload check` tests the computer:

| # | Check | Message if it fails |
| --- | --- | --- |
| 1 | Hyper-V is on | The first command |
| 2 | The account is in the group, or later, the service has the right protocol version | The second command, with the name of the account |
| 3 | The shell isn't elevated | `don't run afakt as an administrator` |
| 4 | The folder's access list is right | The entry that's wrong |

The list is a proposal. If one check fails, this computer can't run virtual machines. `afakt doctor` prints the result. Without the group, Windows itself answers with the error `0x8037011b` and a link that doesn't help, so `afakt` prints its own text.

## When something fails

[Supervision](supervision.md) has the general rules. On Windows, these come on top:

| Failure | Result |
| --- | --- |
| The proxy's sandbox doesn't start | No virtual machine starts. There's no weaker mode |
| The proxy goes over its memory limit | Its allocations fail, so it crashes. The supervisor destroys the virtual machine |
| The hypervisor process crashes | HCS reports the exit. The supervisor records the reason and exits |
| The supervisor crashes | HCS ends the virtual machine, and the job object ends the proxy |
| The proxy crashes during a pause | A lock in the supervisor puts the two in order. [Supervision](supervision.md) has the rule |
| The service crashes, later | Virtual machines run on. It takes them back when it starts again. Until then, no new one starts |

## What it doesn't stop

- **A member of the group,** in the first iteration. The access lists for sockets and files don't stop one, because a member can change the machine they belong to.
- **Reading a few files.** The proxy can read some files of Windows, such as `hosts`. It can also write to the folder for temporary files of its own AppContainer. The supervisor deletes that profile at the termination.
- **Load.** A compromised proxy can start threads, and a virtual machine can use its CPUs and fill its disks.

With the service, the isolation level is `full`, because the system confines each virtual machine by itself and no program of the user controls them.

### Not tested yet

- a guest with afakt's own kernel on Hyper-V
- the service's refusals on Windows, its tie to a supervisor, and its installation, update, and event log
- a service that's only in the group and doesn't run as LocalSystem
- a crash of the supervisor under the service. In a prototype without the tie, the virtual machine ran on
- a person who signs in at the desktop, and an administrator's shell that isn't elevated. The tests ran over SSH
- whether a program could send the guest's own connection to another address. The supervisor keeps that socket, so it doesn't matter today
- any edition other than Windows 11 Pro
- the proxy's own test, and the end of the proxy after a crash of the supervisor

## In the first iteration

The first iteration is `--local`. Windows follows macOS and Linux there, and the driver isn't on the main branch yet.

- **The account is in the Hyper-V Administrators group,** with all that [the section about it](#rights-of-the-group) lists. There's no service.
- **There's no proxy.** The supervisor reads the guest's messages itself, with the rights of the group. A guest that takes it over gets those rights too, because it has no sandbox yet.
- **The control socket is a Unix socket,** which Windows supports too, and not a named pipe.
- **Disks only attach at boot,** and there's no pause.

## Open questions

- **How does the service learn the size of a machine, and add a disk?** A verb and an ID aren't enough for either. Recommendation: `create` gets two numbers for CPUs and memory, with an upper limit in the service. `attach` gets the name of a disk from a fixed list, and the service builds the path from it.
- **What may run on Windows before the proxy exists?** Recommendation: only code that the person trusts. A guest that takes over the supervisor controls the whole computer until then.
- **Can two accounts use one service?** A worker and a person with `--local` could share a computer. Recommendation: the administrator lists both at the installation. The service stores the account with each machine and lets nobody act on another account's.
- **When does the service have to be there?** Recommendation: before the first worker on Windows, and before a release offers `--local` on Windows to everyone.
- **What's the name of the service?** Recommendation: `afakt-vm-service`. The name shows in the list of services and in the event log.
