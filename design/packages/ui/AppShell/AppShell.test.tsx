import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { AppShell } from './AppShell'

test('includes workspace navigation alongside the page', () => {
  const { container, getByRole } = render(<AppShell>Review</AppShell>)
  expect(getByRole('navigation', { name: 'Workspaces' })).toBeTruthy()
  expect(container.textContent).toContain('Review')
})
