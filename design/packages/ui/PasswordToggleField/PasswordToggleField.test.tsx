import React from 'react'
import { render, fireEvent } from '@testing-library/react'
import { expect, test } from 'vitest'
import { PasswordToggleField } from './PasswordToggleField'

test('the reveal control changes masking', () => {
  const { getByLabelText, getByRole } = render(<PasswordToggleField aria-label="Password" />)
  const field = getByLabelText('Password') as HTMLInputElement
  expect(field.type).toBe('password')
  fireEvent.click(getByRole('button'))
  expect(field.type).toBe('text')
})
