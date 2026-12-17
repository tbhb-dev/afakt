import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { RangeIndicator } from './RangeIndicator'

test('reports a missing reading explicitly', () => {
  const { container } = render(<RangeIndicator name="Age" lastGood="2026-02-01T02:00:00Z" value={null} />)
  expect(container.textContent).toContain('Unknown')
})
