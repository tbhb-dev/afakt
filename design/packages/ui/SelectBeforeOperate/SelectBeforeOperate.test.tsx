import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { SelectBeforeOperate } from './SelectBeforeOperate'

test('Escape disarms the action without confirming', () => {
  const confirm = vi.fn()
  const { getByRole } = render(<SelectBeforeOperate action="Delete" onConfirm={confirm} />)
  const arm = getByRole('switch')
  fireEvent.click(arm)
  fireEvent.keyDown(arm, { key: 'Escape' })
  expect(getByRole('button').hasAttribute('disabled')).toBe(true)
  expect(confirm).not.toHaveBeenCalled()
})
