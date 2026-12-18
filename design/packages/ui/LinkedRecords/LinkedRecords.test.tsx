import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { LinkedRecords } from './LinkedRecords'

test('stale evidence changes status to unknown', () => {
  const record = {
      id: 'R1', kind: 'Run', title: 'Release', state: 'Ready', mark: 'Routine' as const,
      values: {}, relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
    }
    const { getByRole } = render(<LinkedRecords items={[record]} alarm={false} stale inspect={() => {}} />)
  expect(getByRole('button').textContent).toContain('Unknown')
})

test('keeps Watch and Decision distinct and announces the incident priority once', () => {
  const record = {
    kind: 'Incident', title: 'Release', state: 'Open', values: {},
    relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
  }
  const { getByRole } = render(<LinkedRecords items={[
    { ...record, id: 'I1', mark: 'Alarm' },
    { ...record, id: 'R1', kind: 'Run', mark: 'Watch' },
    { ...record, id: 'P1', kind: 'Plan', mark: 'Decision' },
  ]} alarm stale={false} inspect={() => {}} />)
  for (const [kind, id, status] of [['Incident', 'I1', 'P1 High'], ['Run', 'R1', 'Watch'], ['Plan', 'P1', 'Decision']]) {
    const name = [kind, id, 'Release', 'Open', status].join(', ')
    expect(getByRole('button', { name }).textContent).toContain(status)
  }
})
