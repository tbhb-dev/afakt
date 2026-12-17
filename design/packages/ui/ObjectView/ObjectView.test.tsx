import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { ObjectView } from './ObjectView'

test('renders the record title in the card', () => {
  const record = {
      id: 'R1', kind: 'Run', title: 'Release', state: 'Ready', mark: 'Routine' as const,
      values: {}, relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
    }
    const { getByRole } = render(<ObjectView record={record} layout="card" label="Name" fields={[]} className="run-card" />)
  expect(getByRole('link', { name: /Release/ })).toBeTruthy()
})
