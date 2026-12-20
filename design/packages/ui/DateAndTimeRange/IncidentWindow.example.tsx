// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An end before the start marks the end field invalid, and both read in local time.
import React from 'react'
import { DateAndTimeRange } from './DateAndTimeRange'

export default function IncidentWindow() {
  const [range, setRange] = React.useState({ start: '2026-12-19T09:00', end: '2026-12-19T10:30' })
  return <DateAndTimeRange {...range} onChange={setRange} />
}
