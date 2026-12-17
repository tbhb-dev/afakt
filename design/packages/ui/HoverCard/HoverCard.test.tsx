import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { HoverCard } from './HoverCard'

test('trigger links to the named record', () => {
  const { getByRole } = render(<HoverCard label="Run">More</HoverCard>)
  expect(getByRole('link').getAttribute('href')).toBe('#Run')
})
