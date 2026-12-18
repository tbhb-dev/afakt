import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { RecordView } from './RecordView'

test('renders the record title in the card', () => {
  const record = {
      id: 'R1', kind: 'Run', title: 'Release', state: 'Ready', mark: 'Routine' as const,
      values: {}, relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
    }
    const { getByRole, getByText } = render(<RecordView record={record} layout="card" label="Name" fields={['owner']} className="run-card" />)
  expect(getByText('Not recorded')).toBeTruthy()
  expect(getByRole('link', { name: /Release/ })).toBeTruthy()
})
