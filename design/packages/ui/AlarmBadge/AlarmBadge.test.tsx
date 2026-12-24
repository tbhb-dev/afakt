import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlarmBadge } from './AlarmBadge'

const levels = [
  ['now', 'Now', 'M8 1.5 15.5 14.5H.5Z'],
  ['today', 'Today', 'M8 .5 15.5 8 8 15.5.5 8Z'],
] as const
const states = [
  ['open', 'Open'],
  ['acknowledged', 'Acknowledged'],
  ['shelved', 'Shelved'],
  ['ended', 'Ended'],
  ['closed', 'Closed'],
] as const

for (const [level, word, path] of levels) {
  test(level + ' keeps its word and symbol in every state', () => {
    const { container, rerender } = render(<AlarmBadge level={level} state="open" />)
    for (const [state, label] of states) {
      rerender(<AlarmBadge level={level} state={state} />)
      expect(container.textContent).toBe(word + ' · ' + label)
      expect(container.querySelector('svg[aria-hidden="true"] path')?.getAttribute('d')).toBe(path)
    }
  })
}

// The compiler checks these. Nothing renders them.
export const accepted = [<AlarmBadge level="now" state="open" />, <AlarmBadge level="today" state="closed" />]
export const rejected = [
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
