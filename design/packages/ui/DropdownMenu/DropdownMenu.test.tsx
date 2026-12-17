import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { DropdownMenu } from './DropdownMenu'

test('disabled trigger does not expose the actions', () => {
  const { getByRole, queryByText } = render(<DropdownMenu label="Run" disabled>Remove</DropdownMenu>)
  const trigger = getByRole('button')
  expect(trigger.hasAttribute('disabled')).toBe(true)
  fireEvent.click(trigger)
  expect(queryByText('Remove')).toBeNull()
})
