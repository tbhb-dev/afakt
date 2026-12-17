import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Toggle } from './Toggle'

test('activation changes the announced state', () => {
  const { getByRole } = render(<Toggle>Notify</Toggle>)
  const control = getByRole('button', { name: 'Notify' })
  expect(control.getAttribute('aria-pressed')).toBe('false')
  fireEvent.click(control)
  expect(control.getAttribute('aria-pressed')).toBe('true')
})
