import React from 'react'
import { LevelMark, type AlarmLevel } from '../AlarmBadge/AlarmBadge'
import { StateChip } from '../StateChip/StateChip'
import './AlarmCounts.css'

const levels = ['now', 'today'] as const

export function AlarmCounts({ counts }: {
  /** How many alarms that aren't closed each level has. Leave it out when the data is missing, so that nobody reads it as zero. */
  counts?: Record<AlarmLevel, number>
}) {
  const known = levels.every(level => Number.isInteger(counts?.[level]) && counts[level] >= 0) // null >= 0 is true.
  const shown = levels.filter(level => counts?.[level] > 0)
  return (
    <div role="status" className="alarm-counts">
      {!known ? <StateChip state="Unknown">Alarms unknown</StateChip>
        : !shown.length ? 'Nobody has to act'
          : shown.map(level => (
            <span key={level}><LevelMark level={level} /> <b>{counts[level]}</b></span>
          ))}
    </div>
  )
}
