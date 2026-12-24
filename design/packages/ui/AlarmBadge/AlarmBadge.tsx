import React from 'react'
import './AlarmBadge.css'

export type AlarmLevel = 'now' | 'today'
export type AlarmState = 'open' | 'acknowledged' | 'shelved' | 'ended' | 'closed'

// Drawn, because the bundled fonts have no triangle or diamond.
const levels = {
  now: { word: 'Now', path: 'M8 1.5 15.5 14.5H.5Z' },
  today: { word: 'Today', path: 'M8 .5 15.5 8 8 15.5.5 8Z' },
}
const states = {
  open: 'Open',
  acknowledged: 'Acknowledged',
  shelved: 'Shelved',
  ended: 'Ended',
  closed: 'Closed',
}

export function LevelMark({ level }: {
  /** How soon somebody has to act. */
  level: AlarmLevel
}) {
  const { word, path } = levels[level]
  return (
    <span className="alarm-level" data-level={level}>
      <svg aria-hidden="true" viewBox="0 0 16 16" width="12" height="12" fill="currentColor"><path d={path} /></svg>
      {word}
    </span>
  )
}

export function AlarmBadge({ level, state }: {
  /** How soon somebody has to act. It sets the symbol, the first word, and the hue. */
  level: AlarmLevel
  /** What has happened to the alarm so far. It sets the fill, the outline, and the second word. */
  state: AlarmState
}) {
  return (
    <span className="alarm-badge" data-level={level} data-state={state}>
      <LevelMark level={level} /> · {states[state]}
    </span>
  )
}
