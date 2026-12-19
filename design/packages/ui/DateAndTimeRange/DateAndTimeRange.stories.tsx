import React from 'react'
import { DateAndTimeRange } from './DateAndTimeRange'

export default { tags: ['experimental'], title: 'Components/Date and time range', component: DateAndTimeRange }

export const Default = () => {
  const [range, setRange] = React.useState({ start: '2026-12-17T08:00', end: '2026-12-17T12:00' })
  return <DateAndTimeRange {...range} onChange={setRange} />
}
