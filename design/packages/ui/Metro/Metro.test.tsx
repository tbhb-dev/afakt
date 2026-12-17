import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Metro } from './Metro'

test('the snapshot names the workflow', () => {
  const { getByRole } = render(<Metro workflow="issue" snapshot={{ title: "Triage", path: ["Backlog"], queues: {} }} />)
  expect(getByRole('heading', { name: 'Triage' })).toBeTruthy()
})
