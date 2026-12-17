import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { VisuallyHidden } from './Utilities'

test('preserves assistive text in the DOM', () => {
  const { container } = render(<VisuallyHidden>More actions</VisuallyHidden>)
  expect(container.textContent).toBe('More actions')
})
