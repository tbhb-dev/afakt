// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import Foundation
import Virtualization

func file(_ name: String) -> URL {
    URL(fileURLWithPath: FileManager.default.currentDirectoryPath).appendingPathComponent(name)
}

func disk(_ name: String, _ id: String) throws -> VZVirtioBlockDeviceConfiguration {
    // The Mac driver has the reason for this caching mode.
    let attachment = try VZDiskImageStorageDeviceAttachment(url: file(name), readOnly: id == "base",
                                                            cachingMode: .cached, synchronizationMode: .full)
    let device = VZVirtioBlockDeviceConfiguration(attachment: attachment)
    device.blockDeviceIdentifier = "afakt-" + id
    return device
}

func bytes(_ name: String) throws -> Int {
    try file(name).resourceValues(forKeys: [.fileSizeKey]).fileSize!
}

// The guest itself ends the boot. Its console says how it went.
final class GuestEnd: NSObject, VZVirtualMachineDelegate {
    func guestDidStop(_ virtualMachine: VZVirtualMachine) { exit(0) }

    func virtualMachine(_ virtualMachine: VZVirtualMachine, didStopWithError error: Error) {
        print("VM stopped:", error)
        exit(1)
    }
}

let config = VZVirtualMachineConfiguration()
let loader = VZLinuxBootLoader(kernelURL: file("kernel"))
loader.initialRamdiskURL = file("initrd")
loader.commandLine = try "console=hvc0 panic=1 afakt.packs=none afakt.base=\(bytes("base")) afakt.scratch=\(bytes("scratch")) afakt.work=\(bytes("workspace.ext4"))"
config.bootLoader = loader
config.cpuCount = 4
config.memorySize = 6 << 30
let console = VZVirtioConsoleDeviceSerialPortConfiguration()
console.attachment = VZFileHandleSerialPortAttachment(fileHandleForReading: nil,
                                                      fileHandleForWriting: FileHandle.standardError)
config.serialPorts = [console]
config.entropyDevices = [VZVirtioEntropyDeviceConfiguration()]
config.storageDevices = try [disk("workspace.ext4", "work"), disk("base", "base"), disk("scratch", "scratch")]
try config.validate()
let vm = VZVirtualMachine(configuration: config)
let guestEnd = GuestEnd()
vm.delegate = guestEnd
vm.start { result in
    if case let .failure(error) = result { fatalError("boot failed: \(error)") }
}
DispatchQueue.main.asyncAfter(deadline: .now() + 90) { vm.stop { _ in exit(1) } }
dispatchMain()
