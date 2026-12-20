// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Times name their zone, and the exact UTC instant shows on hover.
import { Time, TimeZoneProvider } from './Time'

export default function RunTimes() {
  return (
    <TimeZoneProvider initial="UTC">
      <ul>
        <li>Started <Time iso="2026-12-19T09:12:00Z" /></li>
        <li>Finished <Time iso="2026-12-19T09:20:00Z" date /></li>
      </ul>
    </TimeZoneProvider>
  )
}
