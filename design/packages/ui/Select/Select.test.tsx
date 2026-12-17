import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Select } from './Select'

test('the closed selector exposes its field name', () => {
  const { getByRole } = render(<Select options={["A", "B"]} label="Owner" />)
  expect(getByRole('combobox', { name: 'Owner' }).getAttribute('aria-expanded')).toBe('false')
})
