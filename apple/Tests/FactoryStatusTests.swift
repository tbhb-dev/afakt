// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import Foundation
import XCTest

@testable import FactoryViews

final class FactoryStatusTests: XCTestCase {
    @MainActor
    func testMissingReport() {
        let status = FactoryStatus(name: "Factory", lastReport: nil)
        XCTAssertEqual(status.lastReportLabel, "No report")
    }

    @MainActor
    func testReportUsesAbsoluteTimestamp() {
        let report = Date(timeIntervalSince1970: 0)
        let status = FactoryStatus(name: "Factory", lastReport: report)
        XCTAssertEqual(
            status.lastReportLabel,
            "Last report: \(report.formatted(date: .abbreviated, time: .shortened))"
        )
    }
}
