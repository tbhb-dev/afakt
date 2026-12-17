import React from 'react'
import { render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { Slider } from './Slider'

test('the thumb announces the initial value', () => {
  vi.stubGlobal('ResizeObserver', class {
      observe() {}
      unobserve() {}
      disconnect() {}
    })
    const { getByRole } = render(<Slider defaultValue={[42]} />)
  expect(getByRole('slider').getAttribute('aria-valuenow')).toBe('42')
})
