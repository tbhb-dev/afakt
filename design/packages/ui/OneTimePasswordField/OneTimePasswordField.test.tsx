import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { OneTimePasswordField } from './OneTimePasswordField'

test('six digits are individually labelled', () => {
  const { getAllByLabelText, getByLabelText } = render(<OneTimePasswordField invalid />)
  expect(getAllByLabelText(/Digit/)).toHaveLength(6)
  expect(getByLabelText('Digit 6').getAttribute('aria-invalid')).toBe('true')
})
