import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { ContextMenu } from './ContextMenu'

test('disabled trigger does not expose the actions', () => {
  const { getByRole, queryByText } = render(<ContextMenu label="Run" disabled>Remove</ContextMenu>)
  const trigger = getByRole('button')
  expect(trigger.hasAttribute('disabled')).toBe(true)
  fireEvent.click(trigger)
  expect(queryByText('Remove')).toBeNull()
})
