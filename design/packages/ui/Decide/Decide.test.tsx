import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Decide } from './Decide'

test('blocked decisions report their unavailable state', () => {
  const { container } = render(<Decide blocked />)
  expect(container.textContent).toContain('Unavailable')
})
