import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { ToggleGroup } from './ToggleGroup'

test('selecting an option announces the pressed state', () => {
  const { getByRole } = render(<ToggleGroup type="multiple" options={["Open", "Closed"]} />)
  const open = getByRole('button', { name: 'Open' })
  fireEvent.click(open)
  expect(open.getAttribute('aria-pressed')).toBe('true')
})
