import React from 'react'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, test, vi } from 'vitest'
import { DateAndTimeRange } from './DateAndTimeRange'

afterEach(cleanup)

test('reversed endpoints are invalid and editing the end preserves the start', () => {
  const onChange = vi.fn()
  const start = '2026-12-17T12:00'
  const { getByLabelText } = render(<DateAndTimeRange start={start} end="2026-12-17T11:00" onChange={onChange} />)
  const end = getByLabelText('End') as HTMLInputElement
  expect(end.checkValidity()).toBe(false)
  fireEvent.change(end, { target: { value: '2026-12-17T13:00' } })
  expect(onChange).toHaveBeenCalledWith({ start, end: '2026-12-17T13:00' })
})
