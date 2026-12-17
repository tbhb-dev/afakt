import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { WorkTableList } from './WorkTableList'

test('empty queue displays a clear explanation', () => {
  const { container } = render(<WorkTableList records={[]} deadlines={[]} snapshot="2026-02-01T00:00:00Z" />)
  expect(container.textContent).toContain('No matching issues')
})
