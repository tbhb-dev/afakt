import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Toolbar } from './Toolbar'

test('names the toolbar for keyboard navigation', () => {
  const { getByRole } = render(<Toolbar label="Tools" />)
  expect(getByRole('toolbar', { name: 'Tools' })).toBeTruthy()
})
