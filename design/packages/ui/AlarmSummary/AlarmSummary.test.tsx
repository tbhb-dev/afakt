import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlarmSummary } from './AlarmSummary'

test('retains every field and counts returns pending recognition', () => {
  const alarm = { tag: 'RX-7', description: 'Receiver offline', action: 'Switch', type: 'Communication',
    priority: 1 as const, active: true, acknowledged: true, activeSeconds: 60 }
  const { container } = render(<AlarmSummary alarms={[
    alarm, { ...alarm, tag: 'RX-8', activeSeconds: 121, active: false, acknowledged: false },
  ]} />)
  expect(container.querySelector('caption').textContent).toBe('2 total · 1 unacknowledged')
  expect(Array.from(container.querySelectorAll('tbody tr:first-child > *'), cell => cell.textContent))
    .toEqual(['▲ P1 High', 'RX-8', 'Receiver offline', 'Switch', '2 min 1 s', 'Communication', 'Returned to normal · ! Unacknowledged'])
  expect(container.querySelectorAll('.alarm-cue')).toHaveLength(1)
})
