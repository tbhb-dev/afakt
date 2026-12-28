import React from 'react'
import { expect } from 'storybook/test'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { AlarmBadge, type AlarmLevel } from './AlarmBadge'

export default { tags: ['experimental'], title: 'Components/Alarm badge', component: AlarmBadge }

const states = [
  ['open', 'Open'],
  ['acknowledged', 'Acknowledged'],
  ['shelved', 'Shelved'],
  ['ended', 'Ended'],
  ['closed', 'Closed'],
] as const
const allStates = (level: AlarmLevel) => (
  <div className="designed">
    {states.map(([state]) => (
      <div className="row" key={state}><AlarmBadge level={level} state={state} /> Restore standby capacity · 2 hosts</div>
    ))}
  </div>
)
const checkLevel = (level: AlarmLevel, word: string, path: string) =>
  ({ canvasElement }: { canvasElement: HTMLElement }) => {
    for (const [state, label] of states) {
      const badge = canvasElement.querySelector(`.alarm-badge[data-level="${level}"][data-state="${state}"]`)
      expect(badge).not.toBeNull()
      expect(badge?.textContent).toBe(`${word} · ${label}`)
      expect(badge?.querySelector('svg[aria-hidden="true"] path')?.getAttribute('d')).toBe(path)
    }
  }
export const Now = {
  render: () => allStates('now'),
  play: checkLevel('now', 'Now', 'M8 1.5 15.5 14.5H.5Z'),
}
export const Today = {
  render: () => allStates('today'),
  play: checkLevel('today', 'Today', 'M8 .5 15.5 8 8 15.5.5 8Z'),
}
export const LongText = () => (
  <div className="designed">
    <div><AlarmBadge level="today" state="acknowledged" /> {release} · 12 hosts</div>
  </div>
)

// The compiler checks these. Nothing renders them.
function typeChecks() {
  const accepted = [<AlarmBadge level="now" state="open" />, <AlarmBadge level="today" state="closed" />]
  const rejected = [
    // @ts-expect-error The old levels are gone.
    <AlarmBadge level="high" state="open" />,
    // @ts-expect-error
    <AlarmBadge level="medium" state="open" />,
    // @ts-expect-error
    <AlarmBadge level="low" state="open" />,
    // @ts-expect-error A summary entry isn't an alarm.
    <AlarmBadge level="summary" state="open" />,
    // @ts-expect-error An alarm has no priority.
    <AlarmBadge level="now" state="open" priority={1} />,
    // @ts-expect-error The level is required.
    <AlarmBadge state="open" />,
    // @ts-expect-error The state is required.
    <AlarmBadge level="now" />,
  ]
  return { accepted, rejected }
}
void typeChecks
