import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Avatar } from './Avatar'

test('initials stand in for a missing image', () => {
  const { getByRole } = render(<Avatar name="Alex Smith" />)
  expect(getByRole('img', { name: 'Alex Smith' }).textContent).toBe('AS')
})
