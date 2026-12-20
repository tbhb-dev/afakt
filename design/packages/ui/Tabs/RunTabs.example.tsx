// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each tab names one view of the same run.
import { Tabs } from './Tabs'

export default function RunTabs() {
  return (
    <Tabs
      label="Run 42"
      items={{
        Summary: <p>Failed after 2 attempts on the release feed.</p>,
        Log: <p>GET /feed/releases timed out after 2s.</p>,
        Evidence: <p>HTTP 200 expected, timeout observed.</p>,
      }}
    />
  )
}
