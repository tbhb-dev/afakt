import React from 'react'
import { act, fireEvent, render } from '@testing-library/react'
import { expect, test, vi } from 'vitest'
import { WithheldAlarms } from './WithheldAlarms'

test('shows shelf details, sorts and expires once without operator input', () => {
  vi.useFakeTimers()
  try {
    const onExpire = vi.fn()
    const shelf = { tag: 'RX-7', priority: 2 as const, actor: 'Mira', reason: 'Repair', handling: 'Shelved' as const,
      since: new Date().toISOString(), until: new Date(Date.now() + 2000).toISOString() }
    const { getAllByRole, getByRole, queryByText } = render(
      <WithheldAlarms onExpire={onExpire} alarms={[
        { ...shelf, tag: 'RX-8', priority: 1, until: new Date(Date.now() + 60000).toISOString() }, shelf,
      ]} />,
    )
    const first = () => getAllByRole('listitem')[0].textContent
    expect(first()).toMatch(/RX-7.*Mira.*Repair.*2 s left/)
    fireEvent.change(getByRole('combobox'), { target: { value: 'Priority' } })
    expect(first()).toContain('RX-8')
    act(() => vi.advanceTimersByTime(3000))
    expect(queryByText('RX-7')).toBeNull()
    expect(onExpire).toHaveBeenCalledWith('RX-7')
    expect(onExpire).toHaveBeenCalledTimes(1)
  } finally {
    vi.useRealTimers()
  }
})
