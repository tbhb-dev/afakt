// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// When updates stop, the route stays readable and says how old it is.
import { LineOverview } from './line-overview'

export default function StaleRoute() {
  return (
    <LineOverview
      workflow="build"
      snapshot={{
        title: 'Run 42',
        path: ['Launch', 'Author'],
        queues: { Launch: [1, 2, 30, 0], Author: [1, 48, 45, 0] },
      }}
      updated="2026-12-19T13:20:00Z"
      stale
    />
  )
}
