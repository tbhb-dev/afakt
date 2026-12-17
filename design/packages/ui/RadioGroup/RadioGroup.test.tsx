import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { RadioGroup } from './RadioGroup'

test('selects only the requested option', () => {
  const { getByRole } = render(<RadioGroup options={["Yes", "No"]} defaultValue="No" />)
  expect(getByRole('radio', { name: 'Yes' }).getAttribute('aria-checked')).toBe('false')
  expect(getByRole('radio', { name: 'No' }).getAttribute('aria-checked')).toBe('true')
})
