import React from 'react'
import { render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { DiffViewer } from './DiffViewer'

test('a failed patch request is announced', () => {
  vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    const { getByRole } = render(<DiffViewer error="Patch unavailable" />)
  expect(getByRole('alert').textContent).toBe('Patch unavailable')
})
