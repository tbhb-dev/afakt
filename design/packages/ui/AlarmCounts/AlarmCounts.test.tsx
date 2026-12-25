import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlarmCounts } from './AlarmCounts'

const text = (counts?: { now: number; today: number | null | undefined }) =>
  render(<AlarmCounts counts={counts} />).container.querySelector('[role=status]')!.textContent

test('missing counts are unknown, never zero', () => {
  expect(text()).toContain('Alarms unknown')
  expect(text()).not.toMatch(/\d|Nobody/)
  for (const today of [undefined, null, NaN, -1, 1.5])
    expect(text({ now: 0, today })).toContain('Alarms unknown')
})

test('two zeros mean that nobody has to act', () => {
  expect(text({ now: 0, today: 0 })).toBe('Nobody has to act')
})

test('now comes before today, and an empty level stays out', () => {
  expect(text({ today: 2, now: 1 })).toBe('Now 1Today 2')
  expect(text({ now: 0, today: 3 })).toBe('Today 3')
})

// The compiler checks these. Nothing renders them.
export const rejected = [
  // @ts-expect-error The old levels are gone.
  <AlarmCounts counts={{ high: 1, medium: 0, low: 0 }} />,
  // @ts-expect-error A summary entry isn't an alarm.
  <AlarmCounts counts={{ now: 1, today: 0, summary: 2 }} />,
  // @ts-expect-error Each level needs its count.
  <AlarmCounts counts={{ now: 1 }} />,
]
