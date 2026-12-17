import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Switch } from './Switch'

test('activation changes the announced state', () => {
  const { getByRole } = render(<Switch>Notify</Switch>)
  const control = getByRole('switch', { name: 'Notify' })
  expect(control.getAttribute('aria-checked')).toBe('false')
  fireEvent.click(control)
  expect(control.getAttribute('aria-checked')).toBe('true')
})
