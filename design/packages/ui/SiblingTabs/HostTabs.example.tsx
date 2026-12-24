// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each tab is a sibling record. Arrow keys move focus, and Enter or Space opens the focused one.
import { SiblingTabs } from './SiblingTabs'

export default function HostTabs() {
  return (
    <SiblingTabs
      label="Build hosts"
      items={{
        'build-1': <p>4 runs active, 2 slots free.</p>,
        'build-2': <p>6 runs active, no slots free.</p>,
        'build-3': <p>Offline since 09:12 UTC.</p>,
      }}
    />
  )
}
