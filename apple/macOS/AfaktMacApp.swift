// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import AfaktMacPreview
import SwiftUI

@main
struct AfaktMacApp: App {
    var body: some Scene {
        WindowGroup("Afakt") {
            LocalWebPreview(html: """
                <!doctype html>
                <html lang="en">
                <meta charset="utf-8">
                <meta http-equiv="Content-Security-Policy" content="default-src 'none'; base-uri 'none'">
                <title>Afakt</title>
                </html>
                """)
        }
        .defaultSize(width: 1080, height: 710)
    }
}
