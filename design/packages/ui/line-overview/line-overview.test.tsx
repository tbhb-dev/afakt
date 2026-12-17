import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { LineOverview } from './line-overview'

test('the snapshot names the workflow', () => {
  const { getByRole } = render(<LineOverview workflow="issue" snapshot={{ title: "Triage", path: ["Backlog"], queues: {} }} />)
  expect(getByRole('heading', { name: 'Triage' })).toBeTruthy()
})
