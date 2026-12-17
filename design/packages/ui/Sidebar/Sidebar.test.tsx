import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Sidebar } from './Sidebar'

test('factory areas are grouped under navigation', () => {
  const { getByRole } = render(<Sidebar />)
  expect(getByRole('navigation', { name: 'Factory areas' })).toBeTruthy()
})
