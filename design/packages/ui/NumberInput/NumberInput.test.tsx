import React from 'react'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { NumberInput } from './NumberInput'

afterEach(cleanup)

test('the accessible label includes the enforced bounds and unit', () => {
  const { getByRole } = render(<NumberInput label="Timeout" min={1} max={60} unit="minutes" />)
  const input = getByRole('spinbutton', { name: 'Timeout (1–60 minutes)' }) as HTMLInputElement
  for (const value of [0, 1, 60, 61]) {
    fireEvent.change(input, { target: { value: String(value) } })
    expect(input.checkValidity()).toBe(value === 1 || value === 60)
  }
})
