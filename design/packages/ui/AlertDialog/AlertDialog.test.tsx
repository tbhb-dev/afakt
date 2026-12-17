import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlertDialog } from './AlertDialog'

test('disabled trigger does not expose the actions', () => {
  const { getByRole, queryByText } = render(<AlertDialog label="Run" disabled>Remove</AlertDialog>)
  const trigger = getByRole('button')
  expect(trigger.hasAttribute('disabled')).toBe(true)
  fireEvent.click(trigger)
  expect(queryByText('Remove')).toBeNull()
})
