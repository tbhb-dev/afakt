import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { Sparkline } from './Sparkline'

test('missing measurements stay visible in the summary', () => {
  const { container } = render(<Sparkline values={[1, null, 3]} target={2} label="Delay" unit="ms" reported="2026-02-01T00:00:00Z" />)
  expect(container.textContent).toContain('1 missing hourly samples')
})
