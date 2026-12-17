import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Popover } from './Popover'

test('disabled trigger does not expose the actions', () => {
  const { getByRole, queryByText } = render(<Popover label="Run" disabled>Remove</Popover>)
  const trigger = getByRole('button')
  expect(trigger.hasAttribute('disabled')).toBe(true)
  fireEvent.click(trigger)
  expect(queryByText('Remove')).toBeNull()
})
