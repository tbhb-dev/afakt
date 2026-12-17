import React from 'react'
import { render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { ScrollArea } from './ScrollArea'

test('the scrolling viewport can receive keyboard focus', () => {
  vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    const { getByText } = render(<ScrollArea>Rows</ScrollArea>)
  expect(getByText('Rows').closest('[tabindex]')?.getAttribute('tabindex')).toBe('0')
})
