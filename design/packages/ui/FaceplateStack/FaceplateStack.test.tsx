import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { FaceplateStack } from './FaceplateStack'

test('stale evidence changes status to unknown', () => {
  const record = {
      id: 'R1', kind: 'Run', title: 'Release', state: 'Ready', mark: 'Routine' as const,
      values: {}, relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
    }
    const { getByRole } = render(<FaceplateStack items={[record]} alarm={false} stale inspect={() => {}} />)
  expect(getByRole('button').textContent).toContain('Unknown')
})
