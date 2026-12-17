import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Label } from './Label'

test('label names the associated input', () => {
  const { getByLabelText, getByRole } = render(<><Label htmlFor="owner">Owner</Label><input id="owner" /></>)
  expect(getByLabelText('Owner')).toBe(getByRole('textbox'))
})
