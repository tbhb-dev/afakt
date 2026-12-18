import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { StateChip } from './StateChip'

test('renders state text alongside its symbol', () => {
  const { container } = render(<StateChip state="Unknown" />)
  expect(container.textContent).toContain('Unknown')
})
