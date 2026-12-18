import React from 'react'
import { act, cleanup, render, fireEvent } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { SelectBeforeOperate } from './SelectBeforeOperate'

afterEach(cleanup)

test('Escape disarms the action without confirming', () => {
  const confirm = vi.fn()
  const { getByRole } = render(<SelectBeforeOperate action="Delete" onConfirm={confirm} />)
  const arm = getByRole('switch')
  fireEvent.click(arm)
  fireEvent.keyDown(arm, { key: 'Escape' })
  expect(getByRole('button').hasAttribute('disabled')).toBe(true)
  expect(confirm).not.toHaveBeenCalled()
})

test('selection counts down and returns to safe after 30 seconds', () => {
  vi.useFakeTimers()
  try {
    const confirm = vi.fn()
    const { getByRole, queryByRole } = render(<SelectBeforeOperate action="Stop" onConfirm={confirm} />)
    const arm = getByRole('switch')
    fireEvent.click(arm)
    expect(getByRole('timer').textContent).toBe('30 s remaining')
    act(() => { vi.advanceTimersByTime(29000) })
    expect(getByRole('timer').textContent).toBe('1 s remaining')
    act(() => { vi.advanceTimersByTime(1000) })
    expect(queryByRole('timer')).toBeNull()
    expect(arm.getAttribute('aria-checked')).toBe('false')
    expect(getByRole('button').hasAttribute('disabled')).toBe(true)
    expect(confirm).not.toHaveBeenCalled()
  } finally {
    vi.useRealTimers()
  }
})

test('a delayed timer cannot extend the confirmation window', () => {
  vi.useFakeTimers()
  try {
    const confirm = vi.fn()
    const { getByRole } = render(
      <SelectBeforeOperate action="Stop" timeoutSeconds={5} onConfirm={confirm} />,
    )
    fireEvent.click(getByRole('switch'))
    vi.setSystemTime(Date.now() + 5000)
    fireEvent.click(getByRole('button'))
    expect(confirm).not.toHaveBeenCalled()
    expect(getByRole('switch').getAttribute('aria-checked')).toBe('false')
  } finally {
    vi.useRealTimers()
  }
})
