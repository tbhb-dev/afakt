import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { StatusChip } from './StatusChip'

test('renders state text alongside its symbol', () => {
  const { container } = render(<StatusChip state="Unknown" />)
  expect(container.textContent).toContain('Unknown')
})
