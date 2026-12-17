import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Separator } from './Separator'

test('vertical separators expose their orientation', () => {
  const { getByRole } = render(<Separator orientation="vertical" />)
  expect(getByRole('separator').getAttribute('aria-orientation')).toBe('vertical')
})
