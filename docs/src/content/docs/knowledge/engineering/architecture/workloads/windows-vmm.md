---
type: Architecture
title: Virtual machines on Windows
description: How afakt runs a workload's virtual machine on Windows with the Host Compute Service, which rights that takes now and later, and what the computer needs.
x-afakt-id: 01mag7azv4e8ks4pj72k41e9yk
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T08:13:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code:2.1.346
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-24T08:13:19Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 25}
x-afakt-paths:
  - internal/driver/windows/hcs/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/command-line-tool/workload-commands/create-command/weaker-isolation-stated.yaml
    - ../../../../../../requirements/worker/windows-vm-group.yaml
    - ../../../../../../requirements/private-files.yaml
    - ../../../../../../requirements/standard-folders.yaml
    - ../../../../../../requirements/supervisor/confined-reader.yaml
    - ../../../../../../requirements/supervisor/no-machine-left-behind.yaml
    - ../../../../../../requirements/worker/restart-keeps-workloads.yaml
    - ../../../../../../constraints/linux-one-vsock-driver.yaml
    - ../../../../../../constraints/windows-home.yaml
    - ../../../../../../constraints/windows-shared-copies.yaml
    - ../../../../../../constraints/windows-vm-file-access.yaml
    - ../../../../../../constraints/windows-vm-group-reach.yaml
    - ../../../../../../constraints/windows-vm-pause-disconnects.yaml
    - ../../../../../../constraints/windows-vm-permission.yaml
    - ../../security/controls/one-machine-per-workload.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Virtual machines on Windows

On Windows, afakt runs each workload in a virtual machine of Hyper-V, through the [Host Compute Service](https://learn.microsoft.com/en-us/virtualization/api/hcs/overview) (HCS). This part of Windows also starts the virtual machines of containers. It takes a JSON document that describes the machine, and works without Hyper-V Manager.

Windows runs each virtual machine in a process with an account of its own, so one can't reach the files of another. The difficulty is on the other side. HCS doesn't distinguish between callers. Whoever may use it controls every virtual machine on the computer.

> **The first iteration accepts that.** It works for accounts in the Hyper-V Administrators group. Membership in effect gives an account every virtual machine and every file on the computer. Treat a member like an administrator. A small service replaces the group later, and the user's account then doesn't need such rights.

This page covers what's special about Windows. [Supervision](supervision.md) explains the processes, and [VM hardening](vm-hardening.md) explains what the confinement has to stop. The pages for [macOS](macos-vmm.md) and [Linux](linux-vmm.md) have the same sections.

![The worker talks to afakt-workload through the control socket. In the planned design, afakt-workload passes sockets and messages through a pipe to afakt-workload-proxy. The proxy runs in a sandbox and a job object, and connects to the Internet and to the server. In the first iteration, afakt-workload calls the Host Compute Service itself, through membership of the group. Later, it sends a verb and a workload ID to afakt's service, and that sends the whole configuration to the Host Compute Service. The Host Compute Service starts vmwp.exe under an account for this one virtual machine. The guest in it connects over a Hyper-V socket to afakt-workload, which is to pass the connection on to the proxy.](./windows-vmm.d2)

## Comparison

[VM hardening](vm-hardening.md#operating-systems) compares macOS, Linux, and Windows.

## Processes

| Process | Program | Started by |
| --- | --- | --- |
| Supervisor | `afakt-workload` | A short-lived program that the worker starts, and that exits at once |
| Proxy | `afakt-workload-proxy` | Supervisor |
| Hypervisor process | `vmwp.exe`, part of Windows | HCS |
| afakt's service, later | No name yet | Windows, at boot |

Its driver, `hcs`, fits the [interface that all three systems share](supervision.md#virtual-machine-drivers). If it can't run, the start fails with `vmm-unavailable` and a list of what's missing. There's no fallback to another hypervisor. As its version, the instance's status has the build of Windows.

- **The short-lived program is necessary** because a service manager can end all children of a service when it stops. A supervisor whose parent has already exited isn't one of them.
- **The supervisor also has to be outside the worker's job object.** The worker starts it with `CREATE_BREAKAWAY_FROM_JOB`. Otherwise, it ends with the worker, as a trial on Windows showed. A real service wasn't tried.
- **The driver calls `computecore.dll` directly.** Microsoft's Go library [`hcsshim`](https://github.com/microsoft/hcsshim) has the same calls in a package that other modules can't import. [`go-winio`](https://github.com/microsoft/go-winio) provides the Hyper-V socket and the named pipe.
- **Windows has no gentle signal** for a process. A stop always goes through the control socket.

## Confinement

### Hypervisor process

HCS starts one `vmwp.exe` for each virtual machine, under the account `NT VIRTUAL MACHINE\` and the ID of the machine. In a test with two of them, neither could open the other's disks. Nobody has tested an attack from inside.

**Each file needs a grant.** Before the start, the supervisor calls [`HcsGrantVmAccess`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsgrantvmaccess) for the kernel, the `initrd`, and every disk. This call changes the access list of the file itself.

- **The grant gives full control and stays on the file.** When the virtual machine is gone, the supervisor takes it back with [`HcsRevokeVmAccess`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsrevokevmaccess).
- **Workloads never share a file.** Otherwise, a compromised `vmwp.exe` could replace the kernel for the next one. Each workload gets copies of its own, even of the kernel. For the read-only disks, that's a proposal. macOS and Linux share those between workloads. A hard link isn't a copy in this sense.
- **Never grant access to the group `NT VIRTUAL MACHINE\Virtual Machines`.** It contains every one of them, whichever account started it.
- **Never share a folder of the host with the guest.** HCS can do that over the Plan 9 protocol. It then reads the folder with its own rights and not with those of the caller.

### Proxy

The split into supervisor and proxy comes with the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) of RFC-0019, and the proxy's sandbox with a [later step](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps). Each step is for Linux, macOS, and Windows, and can be on `main` for Linux and macOS while its Windows part is still open.

Windows now has the two processes in the new module tree, with the proxy in a sandbox. The supervisor starts the proxy in a [less privileged AppContainer](https://learn.microsoft.com/en-us/windows/win32/secauthz/implementing-an-appcontainer), the strictest sandbox that Windows offers to programs, and in a job object. It hands the proxy its keys and values, and only then boots the virtual machine. If Windows refuses the sandbox or the job, [the start fails](../../faults/windows-proxy-sandbox-fails.md), and nothing turns them off. No workload starts there yet, as [In the first iteration](#in-the-first-iteration) says.

Once the proxy runs, it gets three pipes without a name from the supervisor, so it inherits none of them. With `WSADuplicateSocket`, the guest's connections go over one, and the connected TCP sockets of the server over another. The supervisor's orders use the last.

The sandbox has these settings:

| Part | Setting |
| --- | --- |
| AppContainer | A profile for each instance, which the supervisor deletes after the proxy's end. A crash of the supervisor leaves it on the computer. It has the capabilities `internetClient`, `privateNetworkClientServer`, and `registryRead`. Setting [`PROC_THREAD_ATTRIBUTE_ALL_APPLICATION_PACKAGES_POLICY`](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute) to opt out makes it a less privileged one |
| Child processes | Not allowed |
| `win32k` system calls | Off. The graphics part of the kernel is a common target of attacks |
| Handles | Standard input and the log. The pipes and the sockets come once it runs |
| Environment | `LOCALAPPDATA`, `SystemRoot`, `TEMP`, and `TMP`, which Windows points into the profile's folder. The working folder is `System32` |
| Files | The profile gets access to none. Windows opens the program with the supervisor's rights, and the program doesn't read another file at its start. It also doesn't hold its installed version, which the supervisor does for it |
| [Job object](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) | One process, 256 MiB of memory, and the end of the process when the job's handle closes. At the memory limit, the job only refuses more |

This has consequences for the proxy's code:

- **Each instance has a profile of its own.** With a shared one, a proxy in a [trial on Windows](../../../rfcs/0019-workload-trust-boundary/processes.md#trials-of-this-design) got full access to the other workload's proxy.
- **Ordinary sockets have to work.** Without any capability, `WSAStartup` failed in a test. With `internetClient` and `privateNetworkClientServer`, Windows sockets still didn't start in the trial. They did with `registryRead` added.
- **With `registryRead`, a compromised proxy could read the person's part of the registry,** with their environment variables. Nobody found a narrower capability.
- **The person's files and programs stay refused.** Windows also [blocks loopback](https://learn.microsoft.com/en-us/windows/uwp/communication/interprocess-communication) for the proxy's own sockets.
- **Functions that load `ole32.dll` crash.** In Go, `windows.GUIDFromString` is one.
- **The supervisor passes sockets on,** with [`WSADuplicateSocket`](https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-wsaduplicatesocketw). On Windows 11, a proxy's stand-in in this sandbox got a Hyper-V socket, a Unix socket, and a connected TCP socket that way. Over the TCP socket, it made an encrypted request to another computer. In the trial, a hostile proxy also pointed the socket that the supervisor had passed on at a service on the host's loopback, and got through. The design accepts that, because the proxy may connect anyway.
- **The proxy can't dial a server on the same computer,** as [its fault](../../faults/proxy-server-on-same-computer.md) says. The supervisor can pass it a TCP socket connected on loopback, which a stand-in in this sandbox used. No program passes the server's socket yet.
- **Name servers elsewhere replied to queries from inside,** on the Internet as well as on a private network. Both UDP and TCP worked. The sandbox [refused one on the computer itself](../../faults/local-name-server-refused.md).
- **The supervisor ends the proxy at its memory limit.** In a trial, a proxy whose memory the job refused hung. The supervisor listens for the job's message on the limit, and ends the proxy. That worked in the trial.
- **Threads have no limit,** because a job object doesn't offer one. A program with 1,000 threads didn't slow others down.

**The sandbox also closes HCS to the proxy.** A test program asked HCS to list, open, and end virtual machines. HCS refused it from inside the sandbox, even though a member of the group had started it. Without the service, that refusal is all that separates a compromised proxy from every other virtual machine. CI's Windows job asks HCS for its list from a stand-in program in the proxy's sandbox. A test with the real proxy isn't built.

**A test of the sandbox by the proxy itself isn't built.** The plan has it, as on macOS. Before it reports that it's ready, it tries to open a file and to start a program. If any of that works, it exits, and no virtual machine starts.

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
| Read or create any file on the computer through a shared folder, and so become an administrator | Not tried, but it follows |
| Reach the virtual machine of the Windows Subsystem for Linux | Not tried, but it follows |

Windows refused to attach a file as a disk that the account can't open.

**This applies to every program of that account,** and not to afakt alone. In the first iteration, the worker on Windows uses the group, by the operator's decision. The service replaces the group later.

The worker reports the isolation level `Hyper-V group` to the server, which keeps it with the worker. `create` and `run` of `afakt-next` then warn on standard error:

```text
warning: weaker isolation (Hyper-V group): the worker's account controls every virtual machine on its computer, and in effect any file on the computer
```

Workers on Linux or macOS don't report a level, and the commands print nothing for them. Each workload instance keeps the level that its worker had reported when it claimed the instance. No command or route shows that record yet. Because a warning comes before any claim, it reads the levels of all workers. With more than one worker, it appears as soon as any of them reports the level, even for a workload that another one takes. Until such a worker sends its first report, the server can't warn.

### The service

A small Windows service takes over what needs rights. It runs as [LocalSystem](https://learn.microsoft.com/en-us/windows/win32/services/localsystem-account), creates, pauses, and destroys virtual machines, and answers to one account.

**A request is a verb and a workload ID.** The verbs are `create`, `attach` (proposed), `pause`, `resume` (proposed), `save` (proposed), `destroy`, and `status`. `attach` adds a disk to a running machine, and also has the name of that disk from a fixed list. `resume` continues a paused machine after a [lifted quarantine](containment.md#lift-a-quarantine), and `save` writes its memory to a file. The caller can't send a path or a setting, because the service chooses those and writes the whole document for HCS. It copies the kernel from a folder that only an administrator can write to.

| Rule | Reason |
| --- | --- |
| The caller's account comes first, before the service reads a byte | Silent callers blocked a prototype that read first for 6 seconds |
| A request has 256 bytes at most | There's little to parse |
| Each virtual machine belongs to the supervisor process that asked. When that process exits, the service destroys the machine | A virtual machine never runs without its supervisor |

**It refuses** other accounts, programs that aren't the installed supervisor, unknown verbs and extra fields, a wrong ID or size, a second machine with the same ID, more machines than allowed, and requests about a machine of another process. The check of the program is no protection by itself, because the account can start the real one. What protects is the account and the proxy's sandbox.

**Installation** (proposed) is one step for an administrator. It checks the signature of the release and puts the program into a folder that only administrators can write to. Windows itself shows the program as unsigned, because afakt has no Windows signature for now. The administrator also chooses the account that may call the service. An update is the same step again, because the service never updates itself. While its build differs from the supervisor's, running workloads continue and new ones don't start. Each request gets a line in the Windows event log, refused ones too. It has the caller's account, process, and program, the verb, the ID, and the result.

A prototype on Windows created, paused, and destroyed virtual machines, and worked on after its own restart. The refusals and the tie to the supervisor have only run in a prototype on Linux.

### Elevated shells

A worker refuses to run with an administrator's rights, because its supervisors would inherit them. It ignores `AFAKT_ALLOW_ELEVATED`. `afakt-worker-next` checks its own access token before it makes its data folder, and fails:

```text
error: afakt-worker doesn't run as an administrator, because the processes that it starts for workloads would inherit the rights. Start it from a shell that isn't elevated: this process has an administrator's rights
```

`afakt-next` doesn't start a worker of its own, and none of the new programs reads the variable.

## Boot

The supervisor sends HCS this document. The [schema](https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference) describes the fields.

```json
{
  "SchemaVersion": {"Major": 2, "Minor": 2},
  "Owner": "afakt",
  "ShouldTerminateOnLastHandleClosed": true,
  "VirtualMachine": {
    "StopOnReset": true,
    "Chipset": {
      "LinuxKernelDirect": {
        "KernelFilePath": "C:\\…\\kernel",
        "InitRdPath": "C:\\…\\initrd",
        "KernelCmdLine": "console=ttyS0 afakt.luns=base,system,scratch,workspace,home …"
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
| `ShouldTerminateOnLastHandleClosed` | The virtual machine ends when the supervisor does. At first, only the supervisor may hold a handle, and later only the service. With a second one open elsewhere, the machine would run on. Without the setting, it runs on in any case |
| `StopOnReset` | A reboot in the guest ends the virtual machine |
| `ComPorts` | The console goes through a named pipe to a file with a size limit. Windows makes the pipe when it creates the virtual machine, with its own access list, and the supervisor connects to it before the start |
| `HvSocketConfig` | Only this account can listen for the guest. The document allows it, so the usual [entry in the registry](https://learn.microsoft.com/en-us/virtualization/hyper-v-on-windows/user-guide/make-integration-service) isn't necessary |

- **Leave `AllowWildcardBinds` off.** With it, any account on the computer could take the guest's connection, even though the access list specifies one account. The list also has to name the account itself. One with only `SYSTEM` and the administrators refused the supervisor.
- **The kernel** is afakt's own, from the target `hyperv-amd64`, as an uncompressed `vmlinux` file. It can't be the same kernel as on Linux hosts, because the guest's drivers for the two kinds of socket conflict. [VM images](vm-images.md) covers how afakt builds it.

## Disks

[VM disks](vm-disks.md) lists the disks, their sizes, and how the host makes them. On Windows:

- **Each disk is a raw file with 512 more bytes at its end.** This footer turns it into a [fixed Virtual Hard Disk (VHD)](https://learn.microsoft.com/en-us/windows/win32/vstor/about-vhd), and the file has to have the extension `.vhd`. The supervisor adds the footer before each boot and removes it when the virtual machine ends, so between instances the workspace disk is raw.
- **Only the size of a file says whether it has a footer.** A raw disk's size divides by 4 KiB. Because a guest writes the last sector of its disk, it could put a footer there that Windows would read, but it can't change the size.
- **Each virtual machine gets files that no other one gets.** Copies of the kernel, the base disk, and the image disk go into the workload's `boot` folder. The supervisor writes an `initrd` for this boot and makes a new scratch disk. When the virtual machine ends, the supervisor deletes these files. The workspace disk belongs to the workload and stays for its next instance.
- **The guest finds a disk by its number** on the virtual disk controller, the logical unit number. Hyper-V disks have no serial number that the host could choose. The argument `afakt.luns=` on the kernel's command line lists the names in the order of their numbers.
- **No file is sparse, compressed, or encrypted,** because Windows attaches no such virtual disk. Every copy and every writable disk takes its full size on the host, which is 96 GiB for the workspace and scratch disks in their default sizes. The supervisor refuses to boot from a folder that Windows compresses or encrypts.
- **Block clones on [ReFS](https://learn.microsoft.com/en-us/windows-server/storage/refs/block-cloning)** (proposed) would give a copy that shares its blocks with the original. A scratch disk that grows as the guest writes to it (proposed) would save room too. Nobody has tried either with HCS.
- **The virtual machine's account can open its files** only while the machine runs. The driver grants each file at the start and removes each grant when the machine ends or the start fails. A supervisor that something kills leaves its grant on the workspace disk, for an account that no later machine has.
- **A disk can join a running virtual machine** within 53 ms, through [`HcsModifyComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsmodifycomputesystem). A machine that boots before anyone asks for it keeps a number free for each of the disks that come later. These are the workspace, home, input, and output disks. Each machine has one more, for an image of [`debug --image`](command-execution.md#debug-containers).

## Connection to the guest

The guest always connects to the host. It uses vsock, which Hyper-V turns into a [Hyper-V socket](https://learn.microsoft.com/en-us/virtualization/hyper-v-on-windows/user-guide/make-integration-service). The address on the host has two parts:

| Part | Value |
| --- | --- |
| Machine | The `RuntimeId` from the properties of the virtual machine. Read it after creating the machine |
| Service | The port in a fixed pattern. Port 29173 is `000071f5-facb-11e6-bd58-64006a7986d3` |

- **The supervisor listens between creating the machine and starting it.** Before, there's no address, and later, the guest could already be there.
- **It's to pass each connection that it accepts on to the proxy,** which worked in a trial.
- **A pause cuts the connection.** The supervisor remembers that it paused, and doesn't take this for a dead guest. Once the machine ran again, the guest connected within 101 ms, in 5 of 5 tries. HCS has an option to keep the connection, but it didn't work.

## Folders

| Folder | Contents |
| --- | --- |
| `%LOCALAPPDATA%\afakt\` | Disks, with `state\`, `logs\`, and `cache\` |
| `%APPDATA%\afakt\` | Configuration |
| `%ProgramData%\afakt\` | Files of services |

- **The paths come from [`SHGetKnownFolderPath`](https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shgetknownfolderpath),** and not from the variables, which a program can change. afakt ignores variables such as `XDG_DATA_HOME` on Windows.
- **Only the account, SYSTEM, and administrators can open the folder.** Its access list is `D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;ACCOUNT_SID)`, and inheritance from the folder above is off. The supervisor checks that at each start.
- **The control socket is a named pipe** with an access list for the same account. Set the list explicitly, because nobody has tested the default.
- **The lock file is open without sharing.** A second process can't open it until the first one exits.

## Pause and end

| Action | How | Longest time in tests |
| --- | --- | --- |
| Pause | [`HcsPauseComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcspausecomputesystem) | 11 ms |
| Destroy | [`HcsTerminateComputeSystem`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcsterminatecomputesystem) | 31 ms |
| Power off in the guest | [`HcsWaitForComputeSystemExit`](https://learn.microsoft.com/en-us/virtualization/api/hcs/reference/hcswaitforcomputesystemexit) returns, with `GracefulExit` | 239 ms from the request |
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
| 2 | The account is in the group, or later, the service has the same build as `afakt-workload` | The second command, with the name of the account |
| 3 | The worker isn't elevated | `don't run afakt as an administrator` |
| 4 | The folder's access list is right | The entry that's wrong |

The list is a proposal. If one check fails, this computer can't run virtual machines. `afakt doctor` prints the result. Without the group, Windows itself answers with the error `0x8037011b` and a link that doesn't help, so `afakt` prints its own text.

## When something fails

[Supervision](supervision.md) has the general rules. On Windows, these come on top:

| Failure | Result |
| --- | --- |
| The proxy's sandbox doesn't start | No virtual machine starts. There's no weaker mode |
| The proxy goes over its memory limit | The job object refuses more memory, and the proxy may hang. On the job's message, the supervisor ends the proxy and destroys the virtual machine |
| The hypervisor process crashes | HCS reports the exit. The supervisor records the reason and exits |
| The supervisor crashes | HCS ends the virtual machine, and the job object ends the proxy |
| The proxy crashes during a pause | A lock in the supervisor puts the two in order. [Supervision](supervision.md) has the rule |
| The service crashes, later | All its virtual machines end, because it has the only handles. Their instances are `Lost` (proposed). Until the service is back, no new virtual machine starts |

## What it doesn't stop

- **A member of the group,** in the first iteration. The access lists for sockets and files don't stop one, because a member can change the machine they belong to.
- **Reading files of Windows.** The proxy can read some of them, such as `hosts`. It can read some registry keys of the system too. With `registryRead`, a compromised one could also read [the person's part of the registry](#proxy). It can also write to the folder for temporary files of its own AppContainer. The supervisor deletes that profile when the virtual machine is gone.
- **Load.** A compromised proxy can start threads, and a virtual machine can use its CPUs and fill its disks.
- **A compromised proxy's connections.** It has a network and the workload's credentials.

With the service, the isolation level is `full`, because the system confines each virtual machine by itself and no program of the user controls them.

### Not tested yet

- the service on Windows, including what it refuses, its tie to a supervisor, and its installation, update, and event log
- a service that's only in the group and doesn't run as LocalSystem
- a crash of the supervisor under the service. In a prototype without the tie, the virtual machine ran on
- a person who signs in at the desktop, and an administrator's shell that isn't elevated. The tests ran over SSH
- a boot of a real virtual machine with the proxy in its sandbox
- a supervisor that a real service of Windows started
- any edition other than Windows 11 Pro
- the proxy's own test of its sandbox

## In the first iteration

On `main`, the first iteration is `--local`. Windows follows macOS and Linux there. Windows can't run a workload with the present `afakt`. Both new programs, `afakt-worker-next` and `afakt-workload-next`, include this driver. A worker uses it at its start to check whether the computer can run virtual machines, and a supervisor uses it to start them. Each console goes to the file `console` in the folder of its virtual machine, up to 1 MiB.

Nobody has started a whole workload on Windows. In the new programs, the supervisor gives each virtual machine files of its own, with their footer, which the package `vmfiles` makes. Nobody has booted a virtual machine from those files.

The driver's own test ran by hand on Windows 11 with the guest for Hyper-V, as an account in the group. It takes disks with their footer, which `AddFooter` in the present driver's package writes to a raw disk, and only that boot test calls it. As on macOS, the guest signs in with the certificates from its `initrd`.

- **The account is in the Hyper-V Administrators group,** with all that [the section about it](#rights-of-the-group) lists. There's no service.
- **The proxy's sandbox is in the new module tree only.** Its programs aren't the ones in use yet.
- **The control socket is a Unix socket,** which Windows supports too, and not a named pipe.
- **Disks only attach at boot,** and there's no pause.
- **The supervisor can't empty the `initrd` while the machine runs,** because Windows keeps the file open. It holds the guest's key. Deleting it at the sign-in works, and the driver accepts the missing file at the machine's end. The boot test does both.

## Open questions

- **How does the service learn the size of a machine, and add a disk?** A verb and an ID aren't enough for either. Recommendation: `create` gets two numbers for CPUs and memory, with an upper limit in the service. `attach` gets the name of a disk from a fixed list, and the service builds the path from it.
- **What happens to the virtual machines when the service crashes?** A machine keeps running after the crash only if somebody else has a handle or if the setting that ends it with its last handle is off. If the supervisor has a handle, the account still controls the machine, which the service should prevent. If nobody has one, the machine of a dead supervisor runs on until the service is back. Recommendation: only the service has a handle, and the machines end with it. A test has to show that. The alternative is a list of the machines on disk, where only the service can write, so that it takes them back after a restart.
- **What may run on Windows before the proxy has its sandbox?** Recommendation: only code that the person trusts. A guest that takes over the proxy controls the whole computer until then.
- **Can two accounts use one service?** For example, two workers or an account for administration could share a computer. Recommendation: the administrator lists both at the installation. The service stores the account with each machine and lets nobody act on another account's.
- **When does the service have to be there?** Recommendation: after the first iteration. By the operator's decision, the worker uses the group in the first iteration, and the service replaces it later.
- **What's the name of the service?** Recommendation: `afakt-vm-service`. The name shows in the list of services and in the event log.
