// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import AfaktMacPreview
import SwiftUI

@main
struct AfaktMacApp: App {
    var body: some Scene {
        WindowGroup("afakt") {
            LocalWebPreview()
        }
        .defaultSize(width: 1080, height: 710)
    }
}
