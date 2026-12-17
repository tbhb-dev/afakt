import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { SidePanel } from './SidePanel'

test('supplied content occupies the complementary region', () => {
  const { getByRole } = render(<SidePanel>Evidence</SidePanel>)
  expect(getByRole('complementary').textContent).toBe('Evidence')
})
