import React from 'react'
import { render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { DataTable } from './DataTable'

afterEach(() => {
  vi.unstubAllGlobals()
})

test('empty queue displays a clear explanation', () => {
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    disconnect() {}
  })
  const { container } = render(
    <DataTable records={[]} label="issues" snapshot="2026-02-01T00:00:00Z"
      columns={[{ id: 'id', label: 'Item', width: 120, value: row => row.id }]} />,
  )
  expect(container.textContent).toContain('No matching issues')
})
