import React from 'react'

export function AlarmCounts({ alarms }: {
  /** The alarms to count. Each area gets its counts by priority, and how many nobody has acknowledged. */
  alarms: { area: string; priority: 1 | 2 | 3; acknowledged: boolean }[]
}) {
  const areas = new Map<string, { counts: number[]; pending: number }>()
  for (const alarm of alarms) {
    const area = areas.get(alarm.area) ?? { counts: [0, 0, 0], pending: 0 }
    area.counts[alarm.priority - 1]++
    if (!alarm.acknowledged) area.pending++
    areas.set(alarm.area, area)
  }
  return (
    <div role="status">
      {!areas.size && 'No alarms'}
      {Array.from(areas, ([name, { counts, pending }]) => (
        <span key={name}>
          <strong>{name}</strong> · P1 {counts[0]} · P2 {counts[1]} · P3 {counts[2]} ·{' '}
          {pending ? pending + ' unacknowledged' : 'All acknowledged'}{' '}
        </span>
      ))}
    </div>
  )
}
