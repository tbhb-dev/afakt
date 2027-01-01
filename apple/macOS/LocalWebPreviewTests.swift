// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import XCTest
@testable import AfaktMacPreview

final class LocalWebPreviewTests: XCTestCase {
    @MainActor
    func testNavigationAllowsOnlyTheInitialMainFrameDocument() {
        let delegate = LocalWebPreview.Coordinator()
        let blank = URL(string: "about:blank")
        for destination in [
            "https://example.invalid/",
            "file:///tmp/inbox.html",
            "data:text/html,sample",
            "about:blank#other",
        ] {
            XCTAssertFalse(delegate.allowsNavigation(
                to: URL(string: destination), isMainFrame: true, isInitialLoadType: true
            ))
        }
        XCTAssertFalse(delegate.allowsNavigation(to: blank, isMainFrame: false, isInitialLoadType: true))
        XCTAssertFalse(delegate.allowsNavigation(to: blank, isMainFrame: true, isInitialLoadType: false))
        XCTAssertTrue(delegate.allowsNavigation(to: blank, isMainFrame: true, isInitialLoadType: true))
        XCTAssertFalse(delegate.allowsNavigation(to: blank, isMainFrame: true, isInitialLoadType: true))
    }
}
