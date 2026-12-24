// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import Foundation
import Virtualization

func file(_ name: String) -> URL {
    URL(fileURLWithPath: FileManager.default.currentDirectoryPath).appendingPathComponent(name)
}

func disk(_ name: String, _ id: String) throws -> VZVirtioBlockDeviceConfiguration {
    let attachment = try VZDiskImageStorageDeviceAttachment(url: file(name), readOnly: id == "base" || id == "image")
    let device = VZVirtioBlockDeviceConfiguration(attachment: attachment)
    device.blockDeviceIdentifier = "afakt-" + id
    return device
}

func bytes(_ name: String) throws -> Int {
    try file(name).resourceValues(forKeys: [.fileSizeKey]).fileSize!
}

// Pass the connected socket directly to the Go test worker as descriptor 0.
final class Worker: NSObject, VZVirtioSocketListenerDelegate {
    var started = Date()
    var socket: VZVirtioSocketConnection?
    let process = Process()

    func listener(_ listener: VZVirtioSocketListener, shouldAcceptNewConnection connection: VZVirtioSocketConnection,
                  from socketDevice: VZVirtioSocketDevice) -> Bool {
        guard socket == nil else { return false }
        socket = connection
        print("Socket", Date().timeIntervalSince(started))
        process.executableURL = file("worker")
        process.arguments = [String(Int64(started.timeIntervalSince1970 * 1000))]
        process.standardInput = FileHandle(fileDescriptor: connection.fileDescriptor, closeOnDealloc: false)
        process.terminationHandler = { child in
            DispatchQueue.main.async {
                if child.terminationStatus != 0 { exit(1) }
                DispatchQueue.main.asyncAfter(deadline: .now() + 1) {
                    if vm.state == .stopped { exit(0) }
                    vm.stop { _ in exit(1) }
                }
            }
        }
        do { try process.run() } catch { fatalError("worker launch failed: \(error)") }
        return true
    }
}

// Without a worker, the guest itself ends the boot. Its console says how it went.
final class GuestEnd: NSObject, VZVirtualMachineDelegate {
    func guestDidStop(_ virtualMachine: VZVirtualMachine) { exit(0) }

    func virtualMachine(_ virtualMachine: VZVirtualMachine, didStopWithError error: Error) {
        print("VM stopped:", error)
        exit(1)
    }
}

// The limits test needs neither a worker nor the workload's image.
let limits = ProcessInfo.processInfo.environment["LIMITS"] == "1"
let config = VZVirtualMachineConfiguration()
let loader = VZLinuxBootLoader(kernelURL: file("kernel"))
loader.initialRamdiskURL = file("initrd")
loader.commandLine = try "console=hvc0 panic=1 afakt.base=\(bytes("base")) afakt.scratch=\(bytes("scratch")) afakt.work=\(bytes("workspace.ext4"))"
config.bootLoader = loader
config.cpuCount = 4
config.memorySize = 6 << 30
// The guest console says why a boot failed. Stderr keeps it out of the timing log.
let console = VZVirtioConsoleDeviceSerialPortConfiguration()
console.attachment = VZFileHandleSerialPortAttachment(fileHandleForReading: nil,
                                                      fileHandleForWriting: FileHandle.standardError)
config.serialPorts = [console]
config.socketDevices = [VZVirtioSocketDeviceConfiguration()]
config.entropyDevices = [VZVirtioEntropyDeviceConfiguration()]
config.storageDevices = try [disk("workspace.ext4", "work"), disk("base", "base"), disk("scratch", "scratch")]
if !limits { try config.storageDevices.append(disk("image", "image")) }
try config.validate()
let vm = VZVirtualMachine(configuration: config)
let listener = VZVirtioSocketListener()
let worker = Worker()
listener.delegate = worker
let guestEnd = GuestEnd()
if limits { vm.delegate = guestEnd }
worker.started = Date()
vm.start { result in
    if case let .failure(error) = result { fatalError("boot failed: \(error)") }
    if limits { return }
    let device = vm.socketDevices[0] as! VZVirtioSocketDevice
    device.setSocketListener(listener, forPort: 29173)
}
DispatchQueue.main.asyncAfter(deadline: .now() + 90) { vm.stop { _ in exit(1) } }
dispatchMain()
