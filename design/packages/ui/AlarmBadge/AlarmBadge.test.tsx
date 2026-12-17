import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AlarmBadge } from './AlarmBadge'

test('priority is readable without color', () => {
  const { container } = render(<AlarmBadge priority={1} count="2" cause="Offline" />)
  expect(container.textContent).toContain('P1')
  expect(container.textContent).toContain('Offline')
})
