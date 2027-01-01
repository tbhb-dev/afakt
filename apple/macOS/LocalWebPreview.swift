// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import SwiftUI
import WebKit

/// A memory-only preview with no server session or local file URL.
public struct LocalWebPreview: NSViewRepresentable {
    public init() {}

    public func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    public func makeNSView(context: Context) -> WKWebView {
        makeWebView(coordinator: context.coordinator)
    }

    func makeWebView(coordinator: Coordinator) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        configuration.defaultWebpagePreferences.allowsContentJavaScript = false

        let webView = WKWebView(frame: .zero, configuration: configuration)
        webView.navigationDelegate = coordinator
        webView.loadHTMLString("""
            <!doctype html>
            <html lang="en">
            <meta charset="utf-8">
            <meta http-equiv="Content-Security-Policy" content="default-src 'none'; base-uri 'none'">
            <title>afakt</title>
            <body>afakt</body>
            </html>
            """, baseURL: nil)
        return webView
    }

    public func updateNSView(_ webView: WKWebView, context: Context) {}

    public final class Coordinator: NSObject, WKNavigationDelegate {
        private var didAllowInitialLoad = false

        func allowsNavigation(to url: URL?, isMainFrame: Bool, isInitialLoadType: Bool) -> Bool {
            guard !didAllowInitialLoad, isMainFrame, isInitialLoadType,
                  url?.absoluteString == "about:blank" else {
                return false
            }
            didAllowInitialLoad = true
            return true
        }

        public func webView(
            _ webView: WKWebView,
            decidePolicyFor action: WKNavigationAction,
            decisionHandler: @escaping @MainActor (WKNavigationActionPolicy) -> Void
        ) {
            let allowed = allowsNavigation(
                to: action.request.url,
                isMainFrame: action.targetFrame?.isMainFrame == true,
                isInitialLoadType: action.navigationType == .other
            )
            decisionHandler(allowed ? .allow : .cancel)
        }
    }
}
