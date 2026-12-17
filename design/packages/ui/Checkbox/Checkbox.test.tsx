import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Checkbox } from './Checkbox'

test('activation changes the announced state', () => {
  const { getByRole } = render(<Checkbox>Notify</Checkbox>)
  const control = getByRole('checkbox', { name: 'Notify' })
  expect(control.getAttribute('aria-checked')).toBe('false')
  fireEvent.click(control)
  expect(control.getAttribute('aria-checked')).toBe('true')
})
