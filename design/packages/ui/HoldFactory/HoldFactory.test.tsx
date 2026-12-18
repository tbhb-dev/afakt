import React from 'react'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { HoldFactory } from './HoldFactory'

afterEach(cleanup)

test('confirmation requires arming the current factory and disarms after use', () => {
  const hold = vi.fn()
  const { getByRole, rerender } = render(<HoldFactory factory="North" onConfirm={hold} />)
  fireEvent.click(getByRole('switch'))
  rerender(<HoldFactory factory="South" onConfirm={hold} />)
  const confirm = getByRole('button', { name: /Confirm Hold factory South/ })
  fireEvent.click(confirm)
  expect(hold).not.toHaveBeenCalled()
  fireEvent.click(getByRole('switch'))
  expect(hold).not.toHaveBeenCalled()
  fireEvent.click(confirm)
  expect(hold).toHaveBeenCalledTimes(1)
  expect(confirm.hasAttribute('disabled')).toBe(true)
})
