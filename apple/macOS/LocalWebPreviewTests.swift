// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import WebKit
import XCTest
@testable import AfaktMacPreview

final class LocalWebPreviewTests: XCTestCase {
    @MainActor
    func testWebViewKeepsItsInitialDocument() throws {
        let preview = LocalWebPreview()
        let coordinator = preview.makeCoordinator()
        let view = preview.makeWebView(coordinator: coordinator)

        let ready = keyValueObservingExpectation(for: view, keyPath: "title", expectedValue: "afakt")
        wait(for: [ready], timeout: 15)
        if view.isLoading { waitForLoad(view) }

        let destination = try XCTUnwrap(URL(string: "data:text/html,<title>Other</title>"))
        let navigation = view.load(URLRequest(url: destination))
        XCTAssertNotNil(navigation)
        waitForLoad(view)
        XCTAssertTrue(view.navigationDelegate === coordinator)
        XCTAssertEqual(view.url?.absoluteString, "about:blank")
        XCTAssertEqual(view.title, "afakt")
    }

    @MainActor
    private func waitForLoad(_ view: WKWebView) {
        XCTAssertTrue(view.isLoading)
        let stopped = keyValueObservingExpectation(for: view, keyPath: "loading", expectedValue: false)
        wait(for: [stopped], timeout: 15)
    }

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
