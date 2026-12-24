import React from 'react'
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, test } from 'vitest'
import { AppShell } from './AppShell'

afterEach(cleanup)

test('includes workspace navigation alongside the page', () => {
  const { container, getByRole } = render(<AppShell>Review</AppShell>)
  expect(getByRole('navigation', { name: 'Workspaces' })).toBeTruthy()
  expect(container.textContent).toContain('Review')
})

test('the strip shows each level and its count, and says when the alarms are unknown', () => {
  const { getByRole, rerender } = render(<AppShell>Review</AppShell>)
  const strip = getByRole('region', { name: 'Alarm counts' })
  expect(strip.textContent).toContain('Alarms unknown')
  rerender(<AppShell counts={{ now: 1, today: 2 }}>Review</AppShell>)
  expect(strip.textContent).toBe('FactoryNow 1Today 2')
})
