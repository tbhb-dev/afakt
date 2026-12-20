// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Error lines carry their own label, and each line number copies a link to that line.
import { LogViewer } from './LogViewer'

export default function FeedCheckLog() {
  return (
    <LogViewer lines={[
      { iso: '2026-12-19T09:12:00Z', message: 'GET /feed/releases' },
      { iso: '2026-12-19T09:12:02Z', message: 'retrying after 2s timeout' },
      { iso: '2026-12-19T09:12:05Z', message: 'GET /feed/releases timed out after 2s', error: true },
    ]} />
  )
}
