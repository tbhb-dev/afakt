import React from 'react'
import { AlarmPriority, AlarmState } from '../AlarmBadge/AlarmBadge'
import '../Designed/Designed.css'

export type Alarm = {
  tag: string
  description: string
  action: string
  type: string
  priority: 1 | 2 | 3
  active: boolean
  acknowledged: boolean
  activeSeconds: number
}

export function AlarmSummary({ alarms }: {
  /** The alarms. The table puts the highest priority first, and then the longest active. */
  alarms: Alarm[]
}) {
  const rows = [...alarms].sort((a, b) => a.priority - b.priority || b.activeSeconds - a.activeSeconds)
  return (
    <div className="alarm-table" role="region" aria-label="Alarm summary" tabIndex={0}>
      <table>
        <caption>{rows.length} total · {rows.filter(row => !row.acknowledged).length} unacknowledged</caption>
        <thead>
          <tr>
            {['Priority', 'Tag', 'Description', 'Next action', 'Time active', 'Type', 'State'].map(label =>
              <th key={label} scope="col">{label}</th>,
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map(row => (
            <tr key={row.tag}>
              <td><span className={row.active ? 'alarm' : 'alarm quiet'} data-priority={row.priority}>
                <AlarmPriority priority={row.priority} />
              </span></td>
              <th scope="row">{row.tag}</th>
              <td>{row.description}</td>
              <td>{row.action}</td>
              <td>{Math.floor(row.activeSeconds / 60)} min {row.activeSeconds % 60} s</td>
              <td>{row.type}</td>
              <td><AlarmState active={row.active} acknowledged={row.acknowledged} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
