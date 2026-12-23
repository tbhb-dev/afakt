# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""What the deadcode check excepts, and why.

Each entry is a function no binary calls. An entry that matches no finding
fails the check, so delete it with the code it names or when a binary starts
to call the function.
"""

_CREATE = "tbhb-dev/afakt#518 added the create workflow, and no API route calls its client yet. No open issue adds the route. tbhb-dev/afakt#511, the specification a create takes, is the closest one and removes this."
_SPEC = "tbhb-dev/afakt#511 defined workload specifications. No API or command takes one yet."
_LIFECYCLE = "tbhb-dev/afakt#456 defined the workload lifecycle and IDs. Nothing creates a record yet."
_MESSAGES = "tbhb-dev/afakt#472 defined the guest's container messages. No side sends one yet."
_SPLIT = "These build on Linux, where only the macOS supervisor calls them. tbhb-dev/afakt#558 replaces the image fetch in images.go."
_CGO = "Only the macOS supervisor's cgo files call it, and the check builds macOS without cgo."
_GUEST = "Only PID 1 calls it, and the guest binary is checked as a Linux build alone."
_MACOS = "Only the macOS local commands call it, since local workloads run on macOS alone."
_LEASE = "tbhb-dev/afakt#595 deleted the agent launch path, whose activities were the lease's one caller. internal/app/workload still uses it, but no binary links that package. tbhb-dev/afakt#550 tracks unused code."

_SOCKET = "tbhb-dev/afakt#621, part of tbhb-dev/afakt#584, added the socket path helper for Linux. No binary opens such a socket yet."

_EVERYWHERE = {
    _CREATE: ["internal/bootstrap/server/agents.go AgentClient.Create"],
    _SPEC: [
        "internal/domain/workload/spec_decode.go DecodeSpecDocument",
        "internal/domain/workload/spec_decode.go checkListLimits",
        "internal/domain/workload/spec_decode.go specProblems.require",
        "internal/domain/workload/spec_document.go ContainerSpec.IsSidecar",
        "internal/domain/workload/spec_document.go SpecDocument.holding",
        "internal/domain/workload/spec_document.go SpecDocument.resolve",
        "internal/domain/workload/spec_resolve.go ResolveSpecDocument",
        "internal/domain/workload/spec_resolve.go ResolvedSpec.Document",
        "internal/domain/workload/spec_resolve.go ResolvedSpec.MarshalJSON",
        "internal/domain/workload/spec_resolve.go SpecDocument.check",
        "internal/domain/workload/spec_resolve.go specProblems.container",
        "internal/domain/workload/spec_resolve.go specProblems.containers",
        "internal/domain/workload/spec_resolve.go specProblems.duration",
        "internal/domain/workload/spec_resolve.go specProblems.limits",
        "internal/domain/workload/spec_resolve.go specProblems.mounts",
        "internal/domain/workload/spec_resolve.go specProblems.name",
        "internal/domain/workload/spec_resolve.go specProblems.policy",
        "internal/domain/workload/spec_resolve.go specProblems.probe",
        "internal/domain/workload/spec_resolve.go specProblems.volumes",
        "internal/domain/workload/spec_resolve.go validMemory",
        "internal/domain/workload/spec_resolve.go validPort",
        "internal/domain/workload/spec_resolve.go validSpecPath",
    ],
    _LIFECYCLE: [
        "internal/domain/typeid/id.go New",
        "internal/domain/workload/id.go NewID",
        "internal/domain/workload/id.go NewWorkspaceID",
        "internal/domain/workload/id.go ParseID",
        "internal/domain/workload/id.go ParseWorkspaceID",
        "internal/domain/workload/state.go States",
        "internal/domain/workload/workload.go NewWorkload",
    ],
    _LEASE: [
        "internal/domain/workload/lease.go " + name
        for name in [
            "InvalidTransitionError.Error",
            "Lease.Transition",
            "Lease.ends",
            "LeaseState.active",
        ]
    ],
}

# Linux and macOS build the guest protocol. Windows doesn't.
_UNIX = {
    _MESSAGES: [
        "internal/guest/rpc/container.go " + name
        for name in [
            "ContainerCreate.MarshalBinary",
            "ContainerCreate.UnmarshalBinary",
            "ContainerCreate.decodeField",
            "ContainerSecurity.decode",
            "appendTexts",
            "decodeContainer",
            "readBool",
            "readText",
            "readTextList",
        ]
    ],
}

_LINUX = {
    _SPLIT: [
        "internal/adapter/outbound/vmprovider/images.go " + name
        for name in [
            "boot.fetchImages",
            "boot.finished",
            "boot.offline",
            "boot.stageImages",
            "boot.workTemplate",
            "prepareAssets",
            "scriptReason",
        ]
    ],
    _CGO: ["internal/guest/rpc/session.go Session.Shutdown"],
    _SOCKET: ["internal/config/folders_linux.go Folders.SocketPath"],
}

_DARWIN = {
    _CGO: [
        "internal/adapter/control/control.go Accept",
        "internal/adapter/control/control.go Authenticate",
        "internal/adapter/outbound/vmprovider/disks_darwin.go boot.firstBoot",
        "internal/adapter/outbound/vmprovider/guest_darwin.go boot.ownWorkspace",
        "internal/adapter/outbound/vmprovider/images.go boot.stageImages",
        "internal/adapter/outbound/vmprovider/stop_darwin.go recordProcess",
        "internal/guest/rpc/session.go New",
    ],
    _GUEST: [
        "internal/guest/rpc/ports.go Dial",
        "internal/guest/rpc/ports.go Input",
        "internal/guest/rpc/ports.go Watch",
        "internal/guest/rpc/ports.go listeners.changes",
        "internal/guest/rpc/ports.go listeners.scan",
        "internal/guest/rpc/session.go Answer",
        "internal/guest/rpc/session.go Bridge",
    ],
}

_NOT_DARWIN = {
    _MACOS: [
        "internal/bootstrap/localworkload/exec.go " + name
        for name in [
            "await",
            "execute",
            "feed",
            "inputReader.Read",
            "interrupt",
            "interruption.Error",
            "interruption.Is",
        ]
    ],
}

def _merge(*groups):
    merged = {}
    for group in groups:
        for reason, entries in group.items():
            merged[reason] = merged.get(reason, []) + entries
    return merged

KNOWN_LINUX = _merge(_EVERYWHERE, _UNIX, _NOT_DARWIN, _LINUX)
KNOWN_DARWIN = _merge(_EVERYWHERE, _UNIX, _DARWIN)
KNOWN_WINDOWS = _merge(_EVERYWHERE, _NOT_DARWIN)
