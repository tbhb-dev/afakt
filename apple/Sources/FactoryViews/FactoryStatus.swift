// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import Foundation
import SwiftUI

public struct FactoryStatus: View {
    private let name: String
    private let lastReport: Date?

    /// Displays an absolute report timestamp.
    public init(name: String, lastReport: Date?) {
        self.name = name
        self.lastReport = lastReport
    }

    public var body: some View {
        VStack(alignment: .leading) {
            Text(name)
            Text(lastReportLabel)
        }
        .accessibilityElement(children: .combine)
    }

    var lastReportLabel: String {
        guard let lastReport else { return "No report" }
        return "Last report: \(lastReport.formatted(date: .abbreviated, time: .shortened))"
    }
}
